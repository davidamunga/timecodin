package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/mail"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/davidamunga/timecodin/internal/api"
	"golang.org/x/term"
)

var mailbox = regexp.MustCompile(`^[A-Za-z0-9._+-]{1,64}$`)

// loopsCmd makes TimeCodin's two templates in a Loops account and prints the
// setting that uses them. Only that line goes to stdout, so a script can keep
// it without showing it: it holds the key.
func loopsCmd(args []string) error {
	fs := flag.NewFlagSet("loops", flag.ExitOnError)
	from := fs.String("from", "hello", "the sender's name before the @; Loops adds your sending domain")
	test := fs.String("test", "", "also send a test email to this address")
	reset := fs.Bool("reset", false, "put TimeCodin's design back in templates you changed on Loops")
	host := fs.String("host", api.LoopsHost, "where the Loops API is (for testing)")
	fs.Parse(args)
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected %q", fs.Arg(0))
	}
	if !mailbox.MatchString(*from) {
		return errors.New(`-from is only the part before the @, like "hello"`)
	}
	if *test != "" {
		if a, err := mail.ParseAddress(*test); err != nil || a.Address != *test {
			return errors.New("-test must be an email address")
		}
	}
	key, err := loopsKey()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	say := func(format string, a ...any) { fmt.Fprintf(os.Stderr, format+"\n", a...) }
	setting, err := api.SetUpLoops(ctx, api.LoopsSetup{Host: *host, Key: key, From: *from, Reset: *reset, Say: say})
	if err != nil {
		return err
	}
	if *test != "" {
		m, err := api.NewMailer(setting, "", slog.New(slog.DiscardHandler))
		if err != nil {
			return err
		}
		link := os.Getenv("TIMECODIN_PUBLIC_URL")
		if link == "" {
			link = "https://timecodin.com"
		}
		if err := api.SendTest(ctx, m, *test, link); err != nil {
			return fmt.Errorf("the test email: %w", err)
		}
		say("Loops took a test email for %s. See that it arrives.", *test)
	}
	say("Start TimeCodin with this setting. It holds your key, so keep it private:")
	fmt.Println("TIMECODIN_SMTP=" + setting)
	return nil
}

// loopsKey reads the key from LOOPS_API_KEY, from a pipe, or by asking.
func loopsKey() (string, error) {
	key := os.Getenv("LOOPS_API_KEY")
	if key == "" {
		if fd := int(os.Stdin.Fd()); term.IsTerminal(fd) {
			fmt.Fprint(os.Stderr, "Loops API key (hidden as you paste it): ")
			b, err := term.ReadPassword(fd)
			fmt.Fprintln(os.Stderr)
			if err != nil {
				return "", err
			}
			key = string(b)
		} else {
			line, err := bufio.NewReader(io.LimitReader(os.Stdin, 1024)).ReadString('\n')
			if err != nil && !errors.Is(err, io.EOF) {
				return "", err
			}
			key = line
		}
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return "", errors.New("no API key; make one on Loops under Settings, API")
	}
	return key, nil
}
