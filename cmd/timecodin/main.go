// Command timecodin is the single binary. On a server, `timecodin serve` runs
// TimeCodin and `timecodin user create` adds users. On a developer's
// computer, `timecodin login` connects it to a server, and editor plugins
// and coding agents send their activity through `timecodin heartbeat` and
// `timecodin hook`.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // Windows and small containers have no list of time zones

	"github.com/davidamunga/timecodin/internal/api"
	"github.com/davidamunga/timecodin/internal/client"
	"github.com/davidamunga/timecodin/internal/demo"
	"github.com/davidamunga/timecodin/internal/store"
	"github.com/davidamunga/timecodin/internal/update"
	"github.com/davidamunga/timecodin/web"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/term"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "serve":
		err = serve(os.Args[2:])
	case "user":
		err = user(os.Args[2:])
	case "backup":
		err = backup(os.Args[2:])
	case "restore":
		err = restore(os.Args[2:])
	case "health":
		err = health(os.Args[2:])
	case "update":
		err = updateCmd(os.Args[2:])
	case "hook":
		err = hook(os.Args[2:])
	case "agent":
		err = agentCmd(os.Args[2:])
	case "loops":
		err = loopsCmd(os.Args[2:])
	case "login":
		err = login(os.Args[2:])
	case "heartbeat":
		err = heartbeatCmd(os.Args[2:])
	case "private":
		err = privateCmd(os.Args[2:])
	case "today":
		err = today(os.Args[2:])
	case "version", "-version", "--version":
		fmt.Println("timecodin", version)
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  timecodin serve [-addr :8080] [-db path|postgres://...] [-signup] [-demo]
  timecodin user create <username> [-db path]
  timecodin user password <username> [-db path]
  timecodin backup [-db path] [-keep n] <file or folder>
  timecodin restore [-db path] <file>        put a backup back; stop the server first
  timecodin health                           say whether the server here answers
  timecodin update [version] [-check]        get a release and restart the server
  timecodin loops [-test you@example.com]    set up Loops (loops.so) to send the emails
  timecodin login [-server url] [-paste]     connect this computer to a server
  timecodin heartbeat -entity <file> [-write] called by editor plugins
  timecodin today [-json]                    today's coding time
  timecodin private [on|off] [folder]        keep a project's name on this computer
  timecodin agent install|uninstall|status   track Claude Code and Codex sessions
  timecodin hook <agent>                     called by an agent's hooks (JSON on stdin)`)
}

// systemBackups is where backups often are on a Linux server.
const systemBackups = "/var/backups/timecodin"

func defaultDB() string {
	if v := os.Getenv("TIMECODIN_DB"); v != "" {
		return v
	}
	return filepath.Join(client.DataDir(), "timecodin.db")
}

func serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", envOr("TIMECODIN_ADDR", "127.0.0.1:8080"), "listen address")
	dbPath := fs.String("db", defaultDB(), "SQLite file path, or a postgres:// URL")
	metricsOn := fs.Bool("metrics", os.Getenv("TIMECODIN_METRICS") == "true", "serve Prometheus metrics at /metrics")
	metricsToken := fs.String("metrics-token", os.Getenv("TIMECODIN_METRICS_TOKEN"), "bearer token required to read /metrics")
	admins := fs.String("admin", os.Getenv("TIMECODIN_ADMINS"), "comma-separated usernames that may open the server admin page (default: the first account)")
	signup := fs.Bool("signup", os.Getenv("TIMECODIN_SIGNUP") == "true", "allow anyone to create an account (for a public instance)")
	demoMode := fs.Bool("demo", os.Getenv("TIMECODIN_DEMO") == "true", "seed a read-only demo account with sample data and offer it on the login page")
	proxyHeader := fs.String("proxy-header", os.Getenv("TIMECODIN_PROXY_HEADER"), `behind a proxy or tunnel, the header with the visitor's address: "cloudflare", "x-forwarded-for" or "x-real-ip"`)
	keySignIn := fs.String("key-sign-in", envOr("TIMECODIN_KEY_SIGN_IN", "auto"), `let people sign in to the dashboard with their API key: "on", "off", or "auto" (on only for a private server on this computer)`)
	maxRequests := fs.Int("max-requests", envInt("TIMECODIN_MAX_REQUESTS", 512), "requests handled at once before answering 503 busy (0: no limit)")
	publicURL := fs.String("public-url", os.Getenv("TIMECODIN_PUBLIC_URL"), "address people reach this server at, e.g. https://timecodin.example.com (for sign-in callbacks)")
	smtpURL := fs.String("smtp", os.Getenv("TIMECODIN_SMTP"), `mail server for confirmation, password reset, invite and report emails: smtp://user:password@host:587, smtps://user:password@host:465, the loops:// line from "timecodin loops", or "log" to print emails to the log instead (prefer the env var)`)
	sourceURL := fs.String("source-url", envOr("TIMECODIN_SOURCE_URL", upstreamSource), "where people get this server's source code; set it to yours if you run a changed copy")
	mailFrom := fs.String("mail-from", os.Getenv("TIMECODIN_MAIL_FROM"), "address emails come from, e.g. timecodin@example.com")
	smtpReports := fs.String("smtp-reports", os.Getenv("TIMECODIN_SMTP_REPORTS"), "optional second mail server, like -smtp, for the weekly reports only (default: -smtp)")
	mailFromReports := fs.String("mail-from-reports", os.Getenv("TIMECODIN_MAIL_FROM_REPORTS"), "address reports come from, e.g. reports@updates.example.com (default: -mail-from)")
	mailLimit := fs.Int("mail-daily-limit", envInt("TIMECODIN_MAIL_DAILY_LIMIT", 0), "most emails to send in any 24 hours, to stay within a mail service's free plan; account emails go first and reports wait (0: no limit)")
	ghID := fs.String("github-client-id", os.Getenv("TIMECODIN_GITHUB_CLIENT_ID"), "GitHub OAuth app client ID, to offer sign-in with GitHub")
	ghSecret := fs.String("github-client-secret", os.Getenv("TIMECODIN_GITHUB_CLIENT_SECRET"), "GitHub OAuth app client secret (prefer the env var)")
	googleID := fs.String("google-client-id", os.Getenv("TIMECODIN_GOOGLE_CLIENT_ID"), "Google OAuth client ID, to offer sign-in with Google")
	googleSecret := fs.String("google-client-secret", os.Getenv("TIMECODIN_GOOGLE_CLIENT_SECRET"), "Google OAuth client secret (prefer the env var)")
	oidcIssuer := fs.String("oidc-issuer", os.Getenv("TIMECODIN_OIDC_ISSUER"), "OpenID Connect issuer URL, to offer sign-in with your identity provider")
	oidcID := fs.String("oidc-client-id", os.Getenv("TIMECODIN_OIDC_CLIENT_ID"), "OIDC client ID")
	oidcSecret := fs.String("oidc-client-secret", os.Getenv("TIMECODIN_OIDC_CLIENT_SECRET"), "OIDC client secret (prefer the env var)")
	oidcName := fs.String("oidc-name", envOr("TIMECODIN_OIDC_NAME", "SSO"), "label for the OIDC sign-in button")
	keyFile := fs.String("key-file", os.Getenv("TIMECODIN_KEY_FILE"), "file with the key that encrypts names and secrets in the database (default: next to a SQLite database, made the first time)")
	maxStored := fs.Int("max-stored", envInt("TIMECODIN_MAX_STORED", -1), "most heartbeats one account may keep (0: no limit; default: 2000000 with -signup, else no limit)")
	maxDB := fs.Int("max-db-mb", envInt("TIMECODIN_MAX_DB_MB", -1), "stop taking heartbeats when the database reaches this many MB, so it can't fill the disk (0: no limit; default: 2048 with -signup, else no limit)")
	backups := fs.String("backups", os.Getenv("TIMECODIN_BACKUPS"), "folder the Server page looks in to say when a SQLite database was last backed up (default: backups, next to the database, and "+systemBackups+")")
	updateCheck := fs.Bool("update-check", os.Getenv("TIMECODIN_UPDATE_CHECK") != "false", "ask GitHub once a day whether a newer version is out, and tell the admin (it installs nothing)")
	fs.Parse(args)
	// Anyone can fill a server with open sign-up, so it starts with limits.
	if *maxStored < 0 {
		*maxStored = 0
		if *signup {
			*maxStored = 2_000_000
		}
	}
	if *maxDB < 0 {
		*maxDB = 0
		if *signup {
			*maxDB = 2048
		}
	}

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	st, err := store.Open(context.Background(), *dbPath, store.KeySource{Value: os.Getenv("TIMECODIN_KEY"), File: *keyFile})
	if err != nil {
		return err
	}
	defer st.Close()

	var adminList []string
	for _, a := range strings.Split(*admins, ",") {
		if a = strings.TrimSpace(strings.ToLower(a)); a != "" {
			adminList = append(adminList, a)
		}
	}

	// Local-first: a fresh database gets a user, and a link that signs in to
	// it, so a single-user install works immediately.
	// A demo instance is for visitors, so it skips this.
	base := strings.TrimRight(*publicURL, "/")
	if base == "" {
		base = "http://" + publicAddr(*addr)
	}
	var first firstRun
	if !*demoMode {
		name := defaultUsername()
		if len(adminList) > 0 && store.ValidSlug(adminList[0]) {
			name = adminList[0]
		}
		if first, err = beginFirstRun(context.Background(), st, name, base); err != nil {
			return err
		}
	}
	// Someone who starts TimeCodin on their own computer means to track it.
	ownComputer := first.key != "" && loopbackAddr(*addr) && ownScreen()
	if ownComputer && *dbPath == defaultDB() {
		if err := first.connectHere(context.Background(), st, base); err != nil {
			log.Warn("could not connect this computer", "err", err)
		}
	}

	// A private instance (no open signup) may forward to its own network, such
	// as a team server on the LAN; a public one may not.
	cfg := api.Config{Metrics: *metricsOn || *metricsToken != "", MetricsToken: *metricsToken, Admins: adminList, AllowSignup: *signup, UI: web.UI(), ForwardPrivate: !*signup, PublicURL: *publicURL, SourceURL: *sourceURL, MaxInFlight: *maxRequests, MaxStored: *maxStored, MaxDatabaseBytes: int64(*maxDB) << 20}
	if !store.IsPostgres(*dbPath) {
		cfg.DataDir = filepath.Dir(*dbPath)
		cfg.BackupDirs = []string{filepath.Join(cfg.DataDir, "backups"), systemBackups}
		if *backups != "" {
			cfg.BackupDirs = []string{*backups}
		}
	}
	cfg.FirstVisit = first.visit
	cfg.Version, cfg.UpdateCommand, cfg.ReleaseRepo = version, updateCommand(), updateRepo()
	// A build of one's own has no version to compare.
	if *updateCheck && version != "dev" {
		cfg.LatestRelease = func(ctx context.Context) (update.Release, error) {
			return update.Source{API: updateAPI, Repo: updateRepo(), HTTP: &http.Client{Timeout: 20 * time.Second}}.Find(ctx, "")
		}
	}
	if cfg.ProxyHeader, err = api.ProxyHeader(*proxyHeader); err != nil {
		return err
	}
	switch *keySignIn {
	case "on":
	case "off":
		cfg.NoKeySignIn = true
	case "auto", "":
		// A server others can reach (open sign-up, behind a proxy, or
		// listening beyond this computer) takes passwords and outside
		// accounts only.
		cfg.NoKeySignIn = *signup || cfg.ProxyHeader != "" || !loopbackAddr(*addr)
	default:
		return fmt.Errorf(`-key-sign-in must be "on", "off" or "auto"`)
	}
	if cfg.Metrics && cfg.MetricsToken == "" {
		log.Info("metrics are readable only from this computer; set -metrics-token to scrape them from elsewhere")
	}
	if *smtpURL != "" {
		if cfg.PublicURL == "" {
			if !loopbackAddr(*addr) {
				return errors.New("set -public-url too, so links in emails point to this server")
			}
			cfg.PublicURL = "http://" + publicAddr(*addr)
		}
		if cfg.Mail, err = api.NewMailer(*smtpURL, *mailFrom, log); err != nil {
			return err
		}
		if *smtpReports != "" || *mailFromReports != "" {
			raw, from := *smtpReports, *mailFromReports
			if raw == "" {
				raw = *smtpURL
			}
			if from == "" {
				from = *mailFrom
			}
			if cfg.ReportMail, err = api.NewMailer(raw, from, log); err != nil {
				return fmt.Errorf("reports: %w", err)
			}
		}
		if *mailLimit < 0 {
			return errors.New("-mail-daily-limit can't be below 0")
		}
		cfg.MailDailyLimit = *mailLimit
		if *smtpURL == "log" && !loopbackAddr(*addr) {
			log.Warn("-smtp log writes password reset links to the log; use a real mail server for a server others reach")
		}
	}
	if *ghID != "" && *ghSecret != "" {
		cfg.OAuth = append(cfg.OAuth, api.GitHubProvider(*ghID, *ghSecret))
	}
	if *googleID != "" && *googleSecret != "" {
		cfg.OAuth = append(cfg.OAuth, api.GoogleProvider(*googleID, *googleSecret))
	}
	if *oidcIssuer != "" && *oidcID != "" {
		cfg.OAuth = append(cfg.OAuth, api.OIDCProvider("oidc", *oidcName, *oidcIssuer, *oidcID, *oidcSecret))
	}
	if *demoMode {
		began := time.Now()
		if err := demo.Seed(context.Background(), st, time.Now()); err != nil {
			return err
		}
		log.Info("demo ready", "username", demo.Username, "password", demo.Password, "took", time.Since(began).Round(time.Millisecond))
		cfg.Demo = &api.DemoAccount{Username: demo.Username, Password: demo.Password, Org: demo.OrgSlug}
	}

	app := api.New(st, log, cfg)
	srv := &http.Server{
		Addr:              *addr,
		Handler:           app.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		// A request has a minute to arrive and its answer a minute to go
		// out, so slow connections cannot tie the server up. Imports and
		// exports allow themselves longer.
		ReadTimeout:    time.Minute,
		WriteTimeout:   time.Minute,
		IdleTimeout:    2 * time.Minute,
		MaxHeaderBytes: 64 << 10,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := app.NoteVersion(ctx); err != nil {
		log.Error("note version", "err", err)
	}
	app.StartForwarder(ctx)
	app.StartDigests(ctx)
	app.StartMailer(ctx)
	app.StartUpdateCheck(ctx)
	go cleanUp(ctx, st, log)
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	log.Info("listening", "addr", *addr, "db", *dbPath)
	first.print(base, ownComputer && openBrowser(first.link) == nil)
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// cleanUp lets the store tidy up once the server has settled, and every day.
func cleanUp(ctx context.Context, st store.Store, log *slog.Logger) {
	for wait := time.Minute; ; wait = 24 * time.Hour {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		if err := st.CleanUp(ctx); err != nil && ctx.Err() == nil {
			log.Error("database clean-up", "err", err)
		}
		if err := st.PruneEvents(ctx, time.Now()); err != nil && ctx.Err() == nil {
			log.Error("activity log clean-up", "err", err)
		}
	}
}

// noteEvent adds a line to the server's activity log, if it can: a backup may
// run as someone who can only read the database, or before this log existed.
func noteEvent(dbPath, action, detail string) {
	_ = store.NoteEvent(context.Background(), dbPath, store.Event{Kind: store.EventServer, Action: action, Detail: detail})
}

// restore puts a backup in the database's place. What was there is kept.
func restore(args []string) error {
	fs := flag.NewFlagSet("restore", flag.ExitOnError)
	dbPath := fs.String("db", defaultDB(), "SQLite file path")
	fs.Parse(args)
	if fs.NArg() != 1 {
		usage()
		return errors.New("expected: restore <file>")
	}
	kept, err := store.Restore(context.Background(), fs.Arg(0), *dbPath)
	if err != nil {
		return err
	}
	noteEvent(*dbPath, "server.restore", "")
	fmt.Println("Restored", *dbPath)
	if kept != "" {
		fmt.Println("What was there is kept at", kept)
	}
	return nil
}

// health asks the server on this machine whether it is well. Docker runs it,
// since the image has no other program that could.
func health(args []string) error {
	fs := flag.NewFlagSet("health", flag.ExitOnError)
	addr := fs.String("addr", envOr("TIMECODIN_ADDR", "127.0.0.1:8080"), "the server's listen address")
	fs.Parse(args)
	c := &http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get("http://" + publicAddr(*addr) + "/healthz")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the server said %s", resp.Status)
	}
	fmt.Println("ok")
	return nil
}

// backup copies a SQLite database to a new file; safe while serving.
func backup(args []string) error {
	fs := flag.NewFlagSet("backup", flag.ExitOnError)
	dbPath := fs.String("db", defaultDB(), "SQLite file path")
	keep := fs.Int("keep", 0, "after copying, keep only this many of the newest copies in the folder")
	fs.Parse(args)
	if fs.NArg() != 1 {
		usage()
		return errors.New("expected: backup <file or folder>")
	}
	// In a folder, copies are named by date, apart from those made by updates.
	out, kind := fs.Arg(0), "before-update-*.db"
	if info, err := os.Stat(out); strings.HasSuffix(out, "/") || err == nil && info.IsDir() {
		out, kind = filepath.Join(out, "timecodin-"+time.Now().Format("2006-01-02-150405")+".db"), "timecodin-*.db"
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o700); err != nil {
		return err
	}
	if err := store.Backup(context.Background(), *dbPath, out); err != nil {
		return err
	}
	info, err := os.Stat(out)
	if err != nil {
		return err
	}
	size := fmt.Sprintf("%.1f MB", float64(info.Size())/1e6)
	noteEvent(*dbPath, "server.backup", size)
	fmt.Printf("Wrote %s (%s)\n", out, size)
	if *keep > 0 {
		old, _ := filepath.Glob(filepath.Join(filepath.Dir(out), kind)) // by name, so by date
		for len(old) > *keep {
			if err := os.Remove(old[0]); err != nil {
				return err
			}
			old = old[1:]
		}
	}
	return nil
}

func user(args []string) error {
	if len(args) < 2 || (args[0] != "create" && args[0] != "password") || strings.HasPrefix(args[1], "-") {
		usage()
		return errors.New("expected: user create <username>, or user password <username>")
	}
	fs := flag.NewFlagSet("user", flag.ExitOnError)
	dbPath := fs.String("db", defaultDB(), "SQLite file path, or a postgres:// URL")
	keyFile := fs.String("key-file", os.Getenv("TIMECODIN_KEY_FILE"), "file with the key that encrypts names and secrets in the database (default: next to a SQLite database, made the first time)")
	fs.Parse(args[2:])
	st, err := store.Open(context.Background(), *dbPath, store.KeySource{Value: os.Getenv("TIMECODIN_KEY"), File: *keyFile})
	if err != nil {
		return err
	}
	defer st.Close()
	name := strings.ToLower(args[1])
	if args[0] == "password" {
		return setPassword(context.Background(), st, name)
	}
	if !store.ValidSlug(name) {
		return errors.New("a username is 3-32 characters: lowercase letters, digits, - or _")
	}
	u, key, err := st.CreateUser(context.Background(), name)
	if err != nil {
		return err
	}
	noteCommand(context.Background(), st, u, "user.create")
	fmt.Printf("user: %s\napi key: %s\n", u.Username, key)
	return nil
}

// noteCommand records what a command on the server did to an account.
func noteCommand(ctx context.Context, st store.Store, u store.User, action string) {
	if err := st.AddEvent(ctx, store.Event{Kind: store.EventAdmin, UserID: u.ID, Action: action, Target: u.Username}); err != nil {
		fmt.Fprintln(os.Stderr, "This isn't in the activity log:", err)
	}
}

// setPassword sets the password an account signs in to the dashboard with, and
// signs it out everywhere. Names given with -admin can't be taken by signing
// up, so this is also how the admin's account gets its first password.
func setPassword(ctx context.Context, st store.Store, name string) error {
	u, _, err := st.UserForLogin(ctx, name)
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("there is no account named %q; make it with: timecodin user create %s", name, name)
	}
	if err != nil {
		return err
	}
	pw, err := readPassword()
	if err != nil {
		return err
	}
	if len(pw) < 8 || len(pw) > 72 { // bcrypt ignores bytes past 72
		return errors.New("a password is 8-72 characters")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	if err := st.SetPassword(ctx, u.ID, string(hash)); err != nil {
		return err
	}
	if err := st.DeleteOtherSessions(ctx, u.ID, ""); err != nil {
		return err
	}
	noteCommand(ctx, st, u, "user.password")
	fmt.Printf("Password set for %s.\n", u.Username)
	return nil
}

// readPassword asks twice without showing it, or takes one line from a pipe.
func readPassword() (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			return "", err
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	var typed [2]string
	for i, ask := range []string{"New password (hidden as you type): ", "Same again: "} {
		fmt.Print(ask)
		b, err := term.ReadPassword(fd)
		fmt.Println()
		if err != nil {
			return "", err
		}
		typed[i] = string(b)
	}
	if typed[0] != typed[1] {
		return "", errors.New("those two don't match; nothing was changed")
	}
	return typed[0], nil
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// defaultUsername names the first local user after the OS account when that is
// a valid slug, since the username is also the personal organization's slug.
// publicAddr turns a listen address such as ":8080" into one an editor can
// reach on this machine.
func publicAddr(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "localhost"
	}
	return net.JoinHostPort(host, port)
}

func defaultUsername() string {
	name := strings.ToLower(os.Getenv("USER"))
	name = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return -1
	}, name)
	if store.ValidSlug(name) {
		return name
	}
	return "timecodin-user"
}

// envInt reads a whole number from the environment, or def when unset or not a number.
func envInt(k string, def int) int {
	if n, err := strconv.Atoi(os.Getenv(k)); err == nil {
		return n
	}
	return def
}

// loopbackAddr says whether a listen address like 127.0.0.1:8080 or
// localhost:8080 is reachable only from this computer. ":8080" listens
// everywhere.
func loopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// upstreamSource is where TimeCodin's own source lives. A changed copy run
// for others should say where its source is with -source-url.
const upstreamSource = "https://github.com/davidamunga/timecodin"
