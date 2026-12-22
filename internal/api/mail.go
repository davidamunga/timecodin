package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"net/url"
	"strings"
	"time"

	"github.com/davidamunga/timecodin/internal/store"
)

// Message is one email. Text is always sent; HTML, when set, goes with it
// as the version mail apps show. Unsubscribe, set on reports, is the address
// a mail app posts to when someone presses its Unsubscribe button. Kind and
// Data are for a service that fills in templates of its own.
type Message struct {
	To, Subject, Text, HTML string
	Unsubscribe             string
	Kind, Data              string
}

// Mailer delivers one email.
type Mailer interface {
	Send(ctx context.Context, m Message) error
}

// BounceError is a mail server refusing an address for good, such as "550
// no such user". Nothing more is sent to the address until its owner asks.
type BounceError struct{ Reason string }

func (e *BounceError) Error() string { return "refused: " + e.Reason }

// NewMailer reads the -smtp setting: "smtp://user:pass@host:587" (STARTTLS),
// "smtps://user:pass@host:465" (TLS from the start), the "loops://" line that
// "timecodin loops" prints, or "log", which writes each email to the server
// log instead of sending it, for trying things out.
func NewMailer(raw, from string, log *slog.Logger) (Mailer, error) {
	if raw == "log" {
		return logMailer{log}, nil
	}
	u, err := url.Parse(raw)
	if err == nil && u.Scheme == "loops" {
		return newLoopsMailer(u) // the sender's address is in the templates
	}
	if err != nil || u.Host == "" || (u.Scheme != "smtp" && u.Scheme != "smtps") {
		return nil, errors.New(`-smtp must look like smtp://user:password@host:587, smtps://user:password@host:465, or "log"`)
	}
	addr, err := mail.ParseAddress(from)
	if err != nil {
		return nil, errors.New("-mail-from must be an email address, like timecodin@example.com")
	}
	if addr.Name == "" {
		addr.Name = "TimeCodin"
	}
	m := &smtpMailer{host: u.Hostname(), port: u.Port(), tls: u.Scheme == "smtps", from: addr}
	if m.port == "" {
		m.port = map[bool]string{true: "465", false: "587"}[m.tls]
	}
	if user := u.User.Username(); user != "" {
		pass, _ := u.User.Password()
		m.auth = smtp.PlainAuth("", user, pass, m.host)
	}
	return m, nil
}

type logMailer struct{ log *slog.Logger }

func (l logMailer) Send(_ context.Context, m Message) error {
	l.log.Info("email (not sent: -smtp log)", "to", m.To, "subject", m.Subject, "body", m.Text, "unsubscribe", m.Unsubscribe)
	return nil
}

type smtpMailer struct {
	host, port string
	tls        bool
	from       *mail.Address
	auth       smtp.Auth
}

func (m *smtpMailer) Send(ctx context.Context, e Message) error {
	if strings.ContainsAny(e.To+e.Subject+e.Unsubscribe, "\r\n") {
		return errors.New("line break in a header")
	}
	to := e.To
	msg, err := m.message(e)
	if err != nil {
		return err
	}
	addr := net.JoinHostPort(m.host, m.port)
	d := net.Dialer{Timeout: 20 * time.Second}
	var conn net.Conn
	if m.tls {
		conn, err = (&tls.Dialer{NetDialer: &d, Config: &tls.Config{ServerName: m.host}}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = d.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return err
	}
	conn.SetDeadline(time.Now().Add(time.Minute))
	c, err := smtp.NewClient(conn, m.host)
	if err != nil {
		conn.Close()
		return err
	}
	defer c.Close()
	if !m.tls {
		if ok, _ := c.Extension("STARTTLS"); ok {
			if err := c.StartTLS(&tls.Config{ServerName: m.host}); err != nil {
				return err
			}
		} else if !isLocalHost(m.host) {
			// Without TLS the password and the links would cross the
			// network in the clear.
			return errors.New("the mail server does not offer STARTTLS")
		}
	}
	if m.auth != nil {
		if err := c.Auth(m.auth); err != nil {
			return err
		}
	}
	if err := c.Mail(m.from.Address); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		// A 5xx answer to the address is final: the mailbox doesn't exist
		// or won't take mail. Trying again only hurts the sender's name.
		var te *textproto.Error
		if errors.As(err, &te) && te.Code >= 500 {
			return &BounceError{Reason: fmt.Sprintf("%d %s", te.Code, te.Msg)}
		}
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

func (m *smtpMailer) message(e Message) ([]byte, error) {
	var id [12]byte
	if _, err := rand.Read(id[:]); err != nil {
		return nil, err
	}
	domain := m.from.Address[strings.LastIndexByte(m.from.Address, '@')+1:]
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\n", m.from.String())
	fmt.Fprintf(&b, "To: %s\r\n", e.To)
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", e.Subject))
	fmt.Fprintf(&b, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	fmt.Fprintf(&b, "Message-ID: <%s@%s>\r\n", hex.EncodeToString(id[:]), domain)
	b.WriteString("MIME-Version: 1.0\r\nAuto-Submitted: auto-generated\r\n")
	if e.Unsubscribe != "" {
		// RFC 8058 one-click unsubscribe, which Gmail and Yahoo ask of
		// anyone sending regular mail.
		fmt.Fprintf(&b, "List-Unsubscribe: <%s>\r\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\r\n", e.Unsubscribe)
	}
	if e.HTML == "" {
		b.WriteString("Content-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
		writeQP(&b, e.Text)
		return b.Bytes(), nil
	}
	boundary := "tc-" + hex.EncodeToString(id[:])
	fmt.Fprintf(&b, "Content-Type: multipart/alternative; boundary=%q\r\n\r\n", boundary)
	for _, part := range []struct{ typ, body string }{{"text/plain", e.Text}, {"text/html", e.HTML}} {
		fmt.Fprintf(&b, "--%s\r\nContent-Type: %s; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n", boundary, part.typ)
		writeQP(&b, part.body)
		b.WriteString("\r\n")
	}
	fmt.Fprintf(&b, "--%s--\r\n", boundary)
	return b.Bytes(), nil
}

func writeQP(b *bytes.Buffer, text string) {
	qp := quotedprintable.NewWriter(b)
	qp.Write([]byte(strings.ReplaceAll(text, "\n", "\r\n")))
	qp.Close()
}

func isLocalHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// How the outbox is worked through.
const (
	mailInterval = 15 * time.Second
	mailAttempts = 8 // over about 18 hours
	mailKeep     = 7 * 24 * time.Hour
	// reportKeep is how long a report may wait for room under the daily
	// limit before it is dropped: an old week's report isn't worth sending.
	reportKeep = 3 * 24 * time.Hour
)

// mailBackoff is the wait after a failed try: 1, 4, 16 and 64 minutes, and
// so on, at most 6 hours.
func mailBackoff(attempts int) time.Duration {
	d := time.Minute
	for i := 1; i < attempts && d < 6*time.Hour; i++ {
		d *= 4
	}
	return min(d, 6*time.Hour)
}

// StartMailer delivers the outbox until ctx ends. Without a mailer it does
// nothing, and nothing is queued.
func (s *Server) StartMailer(ctx context.Context) {
	if s.cfg.Mail == nil {
		return
	}
	go func() {
		t := time.NewTicker(mailInterval)
		defer t.Stop()
		for {
			s.MailOnce(ctx, time.Now())
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			case <-s.mailKick:
			}
		}
	}()
}

// mailerFor is the service a kind of mail goes through: reports may have
// their own, so complaints about them can't hurt password resets.
func (s *Server) mailerFor(kind string) Mailer {
	if kind == store.MailReport && s.cfg.ReportMail != nil {
		return s.cfg.ReportMail
	}
	return s.cfg.Mail
}

// room is how many more messages of a kind may go out now under
// -mail-daily-limit, counted over the last 24 hours. Reports leave a tenth
// of the limit for account mail, which never waits for them.
func (s *Server) room(ctx context.Context, now time.Time) (account, reports int, err error) {
	limit := s.cfg.MailDailyLimit
	if limit <= 0 {
		return 1 << 30, 1 << 30, nil
	}
	sent, err := s.store.SentSince(ctx, now.Add(-24*time.Hour))
	if err != nil {
		return 0, 0, err
	}
	account = max(limit-sent, 0)
	reports = max(limit-max(limit/10, 1)-sent, 0)
	return account, reports, nil
}

// MailOnce sends every message that is due at now, as far as the daily
// limit allows.
func (s *Server) MailOnce(ctx context.Context, now time.Time) {
	due, err := s.store.DueMail(ctx, now, 50)
	if err != nil {
		s.log.Error("mail: list", "err", err)
		return
	}
	account, reports, err := s.room(ctx, now)
	if err != nil {
		s.log.Error("mail: count", "err", err)
		return
	}
	held := 0
	for _, m := range due {
		report := m.Kind == store.MailReport
		if report && now.Sub(time.Unix(m.Created, 0)) > reportKeep {
			s.store.MailFailed(ctx, m.ID, time.Time{}, "waited too long under the daily limit")
			continue
		}
		if (report && reports <= 0) || (!report && account <= 0) {
			held++
			continue // stays queued until the limit has room
		}
		if r, _, err := s.store.Bounce(ctx, m.To); err == nil && r != "" {
			s.store.MailFailed(ctx, m.ID, time.Time{}, "the address bounced before: "+r)
			continue
		}
		err := s.mailerFor(m.Kind).Send(ctx, Message{To: m.To, Subject: m.Subject, Text: m.Body, HTML: m.HTML, Unsubscribe: m.Unsub, Kind: m.Kind, Data: m.Data})
		if err != nil {
			var bounce *BounceError
			var next time.Time
			if errors.As(err, &bounce) {
				if err := s.store.MarkBounced(ctx, m.To, bounce.Reason, now); err != nil {
					s.log.Error("mail: record bounce", "err", err)
				}
			} else if m.Attempts+1 < mailAttempts {
				next = now.Add(mailBackoff(m.Attempts + 1))
			}
			s.log.Warn("mail: send", "id", m.ID, "attempt", m.Attempts+1, "giving_up", next.IsZero(), "err", err)
			if err := s.store.MailFailed(ctx, m.ID, next, err.Error()); err != nil {
				s.log.Error("mail: record failure", "err", err)
			}
			continue
		}
		account--
		reports--
		if err := s.store.MailSent(ctx, m.ID, now); err != nil {
			s.log.Error("mail: record sent", "err", err)
		}
	}
	if held > 0 && now.Sub(s.mailHeldLog) > time.Hour {
		s.mailHeldLog = now
		s.log.Warn("mail: daily limit reached; messages wait for room", "waiting", held, "limit", s.cfg.MailDailyLimit)
	}
	if now.Sub(s.mailPruned) > time.Hour {
		s.mailPruned = now
		if err := s.store.PruneMail(ctx, now.Add(-mailKeep)); err != nil {
			s.log.Error("mail: prune", "err", err)
		}
	}
}

// sendMail puts an account message in the outbox and wakes the sender.
func (s *Server) sendMail(ctx context.Context, to, subject string, l letter) error {
	return s.queue(ctx, store.Mail{Kind: store.MailAccount, To: to, Subject: subject, Body: l.text(), Data: l.data()})
}

func (s *Server) queue(ctx context.Context, m store.Mail) error {
	if err := s.store.QueueMail(ctx, m); err != nil {
		return err
	}
	select {
	case s.mailKick <- struct{}{}:
	default:
	}
	return nil
}

// emailLink is an address in the dashboard carrying a one-use token. The
// token goes after "#", so it never reaches a server log or a Referer.
func (s *Server) emailLink(path, token string) string {
	return strings.TrimRight(s.cfg.PublicURL, "/") + path + "#token=" + token
}
