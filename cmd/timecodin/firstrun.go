package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"

	"github.com/davidamunga/timecodin/internal/api"
	"github.com/davidamunga/timecodin/internal/client"
	"github.com/davidamunga/timecodin/internal/store"
	"golang.org/x/term"
)

// firstRun is what a new server says to the person who started it: a link
// that signs them in once and sets everything up from there.
type firstRun struct {
	visit *api.FirstVisit
	link  string
	// key is a new account's API key, empty on later starts.
	key       string
	user      string
	connected bool // this computer already sends its time here
}

// beginFirstRun makes the first account on an empty database. Until that
// account has a password, or another way to sign in, every start makes a new
// link: the one printed before may be lost.
func beginFirstRun(ctx context.Context, st store.Store, name, base string) (firstRun, error) {
	n, err := st.UserCount(ctx)
	if err != nil || n > 1 {
		return firstRun{}, err
	}
	var u store.User
	var run firstRun
	if n == 0 {
		if u, run.key, err = st.CreateUser(ctx, name); err != nil {
			return firstRun{}, err
		}
	} else {
		id, err := st.FirstUserID(ctx)
		if err != nil {
			return firstRun{}, err
		}
		if u, err = st.UserByID(ctx, id); err != nil {
			return firstRun{}, err
		}
		if locked, err := store.LockedOut(ctx, st, u); err != nil || !locked {
			return firstRun{}, err
		}
	}
	run.user = u.Username
	token := make([]byte, 32)
	rand.Read(token)
	run.visit = &api.FirstVisit{UserID: u.ID, Token: hex.EncodeToString(token)}
	// After the #, so that it never reaches a proxy's logs.
	run.link = base + "/start#token=" + run.visit.Token
	return run, nil
}

// connectHere lets the computer the server runs on send its time to it,
// unless it already sends it somewhere.
func (run *firstRun) connectHere(ctx context.Context, st store.Store, base string) error {
	c := client.LoadConfig()
	if c.APIKey != "" || c.APIURL != "" {
		return nil
	}
	url, err := client.NormalizeURL(base)
	if err != nil {
		return err
	}
	key, _, err := st.AddComputer(ctx, run.visit.UserID, computerName())
	if err != nil {
		return err
	}
	c.APIURL, c.APIKey = url, key
	if err := c.Save(); err != nil {
		return err
	}
	run.connected = true
	return nil
}

func (run firstRun) print(base string, opened bool) {
	if run.link == "" {
		return
	}
	fmt.Printf("\nTimeCodin is running at %s\n\n", base)
	if opened {
		fmt.Print("Set it up in the browser window that just opened. If none did, open this:\n\n")
	} else {
		fmt.Print("Open this link to sign in and set it up. It works once:\n\n")
	}
	fmt.Printf("  %s\n\n", run.link)
	if run.connected {
		fmt.Printf("This computer is connected: its editors send their time here. The address and key are in %s.\n\n", client.ConfigPath())
	}
	if run.key != "" {
		fmt.Printf("Without a browser: created user %q. API key: %s\nTo set a password here instead:\n\n  timecodin user password %s\n\n", run.user, run.key, run.user)
	}
}

// ownScreen says whether someone is sitting at this computer, watching: only
// then does a browser open by itself.
func ownScreen() bool {
	return term.IsTerminal(int(os.Stdout.Fd())) && os.Getenv("SSH_CONNECTION") == ""
}
