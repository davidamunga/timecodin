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
	"net/url"
	"strings"
	"time"
)

// Mailer delivers one plain-text email.
type Mailer interface {
	Send(ctx context.Context, to, subject, body string) error
}

// NewMailer reads the -smtp setting: "smtp://user:pass@host:587" (STARTTLS),
// "smtps://user:pass@host:465" (TLS from the start), or "log", which writes
// each email to the server log instead of sending it, for trying things out.
func NewMailer(raw, from string, log *slog.Logger) (Mailer, error) {
	if raw == "log" {
		return logMailer{log}, nil
	}
	u, err := url.Parse(raw)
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

func (l logMailer) Send(_ context.Context, to, subject, body string) error {
	l.log.Info("email (not sent: -smtp log)", "to", to, "subject", subject, "body", body)
	return nil
}

type smtpMailer struct {
	host, port string
	tls        bool
	from       *mail.Address
	auth       smtp.Auth
}

func (m *smtpMailer) Send(ctx context.Context, to, subject, body string) error {
	if strings.ContainsAny(to+subject, "\r\n") {
		return errors.New("line break in a header")
	}
	msg, err := m.message(to, subject, body)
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

func (m *smtpMailer) message(to, subject, body string) ([]byte, error) {
	var id [12]byte
	if _, err := rand.Read(id[:]); err != nil {
		return nil, err
	}
	domain := m.from.Address[strings.LastIndexByte(m.from.Address, '@')+1:]
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\n", m.from.String())
	fmt.Fprintf(&b, "To: %s\r\n", to)
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", subject))
	fmt.Fprintf(&b, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	fmt.Fprintf(&b, "Message-ID: <%s@%s>\r\n", hex.EncodeToString(id[:]), domain)
	b.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\nAuto-Submitted: auto-generated\r\n\r\n")
	qp := quotedprintable.NewWriter(&b)
	qp.Write([]byte(strings.ReplaceAll(body, "\n", "\r\n")))
	qp.Close()
	return b.Bytes(), nil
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

// MailOnce sends every message that is due at now.
func (s *Server) MailOnce(ctx context.Context, now time.Time) {
	due, err := s.store.DueMail(ctx, now, 50)
	if err != nil {
		s.log.Error("mail: list", "err", err)
		return
	}
	for _, m := range due {
		if err := s.cfg.Mail.Send(ctx, m.To, m.Subject, m.Body); err != nil {
			var next time.Time
			if m.Attempts+1 < mailAttempts {
				next = now.Add(mailBackoff(m.Attempts + 1))
			}
			s.log.Warn("mail: send", "id", m.ID, "attempt", m.Attempts+1, "giving_up", next.IsZero(), "err", err)
			if err := s.store.MailFailed(ctx, m.ID, next, err.Error()); err != nil {
				s.log.Error("mail: record failure", "err", err)
			}
			continue
		}
		if err := s.store.MailSent(ctx, m.ID, now); err != nil {
			s.log.Error("mail: record sent", "err", err)
		}
	}
	if now.Sub(s.mailPruned) > time.Hour {
		s.mailPruned = now
		if err := s.store.PruneMail(ctx, now.Add(-mailKeep)); err != nil {
			s.log.Error("mail: prune", "err", err)
		}
	}
}

// sendMail puts a message in the outbox and wakes the sender.
func (s *Server) sendMail(ctx context.Context, to, subject, body string) error {
	if err := s.store.QueueMail(ctx, to, subject, body); err != nil {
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
