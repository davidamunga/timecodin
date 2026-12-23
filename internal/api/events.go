package api

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/davidamunga/timecodin/internal/store"
)

// The server's activity log: what admins did, what happened to people's
// sign-ins, and what the server did itself.

const (
	eventPage = 50

	// Wrong guesses at one account before the log mentions them.
	noteWrongPasswords = 5
	noteWrongCodes     = 3

	// How often guessing is mentioned again, so that an attack can't fill the
	// log: once an hour for an account or an address, and no more addresses
	// an hour than this.
	noteAgain        = time.Hour
	notedAddresses   = 30
	notedOwnAnAction = 20 // sign-ins, or exports, of one account an hour
)

func (s *Server) eventRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/admin/events", s.admin(s.getServerEvents))
	mux.HandleFunc("GET /api/account/events", s.signedIn(s.getOwnEvents))
}

// event records something. Like audit, a failure is logged, never shown. It is
// recorded even when the visitor hangs up first.
func (s *Server) event(r *http.Request, e store.Event) {
	e.IP = s.clientIP(r)
	if err := s.store.AddEvent(context.WithoutCancel(r.Context()), e); err != nil {
		s.log.Error("event", "err", err, "action", e.Action)
	}
}

// secured records a change that someone made to their own account's safety.
// detail must not hold a name they chose: see store.Event.
func (s *Server) secured(r *http.Request, u store.User, action, detail string) {
	if s.isDemo(u) {
		return
	}
	s.event(r, store.Event{Kind: store.EventSecurity, UserID: u.ID, Actor: u.Username, Action: action, Detail: detail})
}

// securedID is secured for when only the account's id is known.
func (s *Server) securedID(r *http.Request, uid int64, action string) {
	if u, err := s.store.UserByID(r.Context(), uid); err == nil {
		s.secured(r, u, action, "")
	}
}

// own records an everyday thing that only the person themself gets to see.
func (s *Server) own(r *http.Request, u store.User, action string) {
	if s.isDemo(u) || !s.ownNotes.try(action+":"+strconv.FormatInt(u.ID, 10)) {
		return
	}
	s.event(r, store.Event{Kind: store.EventOwn, UserID: u.ID, Actor: u.Username, Action: action})
}

// signIn records a finished sign-in. Admins' are in the server's log too.
func (s *Server) signIn(r *http.Request, u store.User) {
	if s.isAdmin(r.Context(), u) {
		s.secured(r, u, "signin.admin", "")
		return
	}
	s.own(r, u, "signin")
}

// adminDid records what an admin did to an account, or to the server when
// there is no account.
func (s *Server) adminDid(r *http.Request, me, to store.User, action, detail string) {
	s.event(r, store.Event{Kind: store.EventAdmin, UserID: to.ID, Actor: me.Username, Action: action, Target: to.Username, Detail: detail})
}

// wrongGuess mentions repeated wrong guesses at an account.
func (s *Server) wrongGuess(r *http.Request, u store.User, action string, tries *failureLimiter, key string, from int) {
	n := tries.count(key)
	if u.ID == 0 || s.isDemo(u) || n < from || !s.guessNotes.try(action+":"+strconv.FormatInt(u.ID, 10)) {
		return
	}
	s.event(r, store.Event{Kind: store.EventSecurity, UserID: u.ID, Action: action, Target: u.Username, Detail: strconv.Itoa(n)})
}

// addressBlocked mentions an address that ran out of guesses.
func (s *Server) addressBlocked(r *http.Request) {
	if s.guessNotes.try("address:"+s.visitor(r)) && s.addressNotes.try("") {
		s.event(r, store.Event{Kind: store.EventSecurity, Action: "address.blocked"})
	}
}

// NoteVersion records that the server was updated since it last started.
func (s *Server) NoteVersion(ctx context.Context) error {
	if s.cfg.Version == "" || s.cfg.Version == "dev" {
		return nil
	}
	old, known, err := s.store.Setting(ctx, "version")
	if err != nil || old == s.cfg.Version {
		return err
	}
	if known {
		if err := s.store.AddEvent(ctx, store.Event{Kind: store.EventServer, Action: "server.update", Detail: fmt.Sprintf("%s → %s", old, s.cfg.Version)}); err != nil {
			return err
		}
	}
	return s.store.SetSetting(ctx, "version", s.cfg.Version)
}

func (s *Server) getServerEvents(w http.ResponseWriter, r *http.Request, _ store.User) {
	kind := r.URL.Query().Get("kind")
	switch kind {
	case "", store.EventAdmin, store.EventSecurity, store.EventServer:
	default:
		writeErr(w, http.StatusBadRequest, "kind is admin, security or server")
		return
	}
	list, err := s.store.ServerEvents(r.Context(), kind, eventsBefore(r), eventPage+1)
	s.writeEvents(w, list, err)
}

func (s *Server) getOwnEvents(w http.ResponseWriter, r *http.Request, u store.User) {
	// It lists addresses, which a token for reading time has no business with.
	if sessionToken(r) == "" {
		writeErr(w, http.StatusForbidden, "Sign in to TimeCodin in your browser to do this.")
		return
	}
	list, err := s.store.UserEvents(r.Context(), u.ID, eventsBefore(r), eventPage+1)
	for i := range list {
		if list[i].Kind == store.EventAdmin { // which admin, and from where, is theirs to tell
			list[i].Actor, list[i].IP = "", ""
		}
	}
	s.writeEvents(w, list, err)
}

func eventsBefore(r *http.Request) int64 {
	n, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	return n
}

func (s *Server) writeEvents(w http.ResponseWriter, list []store.Event, err error) {
	if err != nil {
		s.fail(w, err, "events")
		return
	}
	more := len(list) > eventPage
	if more {
		list = list[:eventPage]
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": list, "more": more})
}
