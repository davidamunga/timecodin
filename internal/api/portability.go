package api

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/davidamunga/timecodin/internal/heartbeat"
	"github.com/davidamunga/timecodin/internal/store"
)

// Data portability: export everything a user recorded, and import history
// from a WakaTime data export (or from a TimeCodin export).

const (
	longTransfer   = 30 * time.Minute // for imports and exports, past the server's usual timeouts
	maxImportBytes = 1 << 30          // a WakaTime export of several years can run to hundreds of MB
	importBatch    = 1000
	exportWindow   = 30 * 24 * 3600.0
)

func (s *Server) portabilityRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/account/data", s.signedIn(s.dataStats))
	mux.HandleFunc("GET /api/account/export", s.signedIn(s.exportData))
	mux.HandleFunc("POST /api/account/import", s.signedIn(s.importData))
}

func (s *Server) dataStats(w http.ResponseWriter, r *http.Request, u store.User) {
	first, last, n, err := s.store.HeartbeatStats(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "data")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"heartbeats": n, "first": first, "last": last})
}

// exportData streams every heartbeat as one JSON document, a month at a time,
// so a large history never sits in memory.
func (s *Server) exportData(w http.ResponseWriter, r *http.Request, u store.User) {
	// Years of data can take longer to send than the server's usual limit.
	http.NewResponseController(w).SetWriteDeadline(time.Now().Add(longTransfer))
	first, last, _, err := s.store.HeartbeatStats(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "data")
		return
	}
	rules, err := s.store.Rules(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "data")
		return
	}
	type exportedRule struct {
		Kind   string `json:"kind"`
		Match  string `json:"match"`
		Target string `json:"target,omitempty"`
	}
	ruleOut := make([]exportedRule, len(rules))
	for i, rl := range rules {
		ruleOut[i] = exportedRule{rl.Kind, rl.Match, rl.Target}
	}
	entries, err := s.store.ManualEntries(r.Context(), u.ID, 0, float64(time.Now().Unix())+86400)
	if err != nil {
		s.fail(w, err, "data")
		return
	}
	manual := make([]exportedEntry, len(entries))
	for i, m := range entries {
		manual[i] = exportedEntry{Start: m.Start, Duration: m.Duration, Project: m.Project, Note: m.Note}
	}
	agentEvents, err := s.store.AgentEvents(r.Context(), u.ID, 0, float64(time.Now().Unix())+86400)
	if err != nil {
		s.fail(w, err, "data")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="timecodin-%s-%s.json"`, u.Username, time.Now().Format("2006-01-02")))
	bw := bufio.NewWriterSize(w, 64<<10)
	defer bw.Flush()

	// Version 2 adds the rules, the time typed in by hand and coding agent
	// events, ahead of the heartbeats so an importer meets them first.
	head, _ := json.Marshal(map[string]any{
		"format": "timecodin-export", "version": 2, "user": u.Username, "exported_at": time.Now().UTC().Format(time.RFC3339),
		"rules": ruleOut, "manual_entries": manual, "agent_events": agentEvents,
	})
	bw.Write(head[:len(head)-1]) // reopen the object to append the array
	bw.WriteString(`,"heartbeats":[`)
	enc := json.NewEncoder(bw)
	wrote := false
	if last > 0 {
		for from := first; from <= last; from += exportWindow {
			hbs, err := s.store.Heartbeats(r.Context(), u.ID, from, from+exportWindow)
			if err != nil {
				// Headers are gone; end the document so a truncated file fails to parse.
				s.log.Error("export", "err", err)
				return
			}
			for i := range hbs {
				hbs[i].ID = 0
				if wrote {
					bw.WriteByte(',')
				}
				enc.Encode(&hbs[i])
				wrote = true
			}
		}
	}
	bw.WriteString("]}\n")
}

type importResult struct {
	Read       int `json:"read"`       // heartbeats found in the file
	Stored     int `json:"stored"`     // new heartbeats saved
	Skipped    int `json:"skipped"`    // not saved: duplicates plus invalid entries
	Duplicates int `json:"duplicates"` // already on the server (or repeated in the file)
	Invalid    int `json:"invalid"`    // missing a time, entity or type

	Rules   addedSkipped `json:"rules"`
	Entries addedSkipped `json:"manual_entries"`
	Agents  addedSkipped `json:"agent_events"`
}

// addedSkipped counts rules or manual entries from a TimeCodin export: skipped
// ones were already here, overlap one that is, or aren't valid.
type addedSkipped struct {
	Added   int `json:"added"`
	Skipped int `json:"skipped"`
}

type exportedEntry struct {
	Start    float64 `json:"start"`
	Duration float64 `json:"duration"`
	Project  string  `json:"project"`
	Note     string  `json:"note,omitempty"`
}

// importData accepts a WakaTime data export ({"days":[{"heartbeats":[...]}]}),
// a TimeCodin export ({"heartbeats":[...]}), or a bare array of heartbeats. The
// file is read as a stream, so its size is not limited by memory.
func (s *Server) importData(w http.ResponseWriter, r *http.Request, u store.User) {
	// An export of several years can take a while to upload.
	rc := http.NewResponseController(w)
	rc.SetReadDeadline(time.Now().Add(longTransfer))
	rc.SetWriteDeadline(time.Now().Add(longTransfer))
	if ct := r.Header.Get("Content-Type"); len(ct) < 16 || ct[:16] != "application/json" {
		writeErr(w, http.StatusUnsupportedMediaType, "content-type must be application/json")
		return
	}
	var res importResult
	var batch []heartbeat.Heartbeat
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		_, added, err := s.store.InsertHeartbeats(r.Context(), u.ID, batch)
		if err != nil {
			return storeError{err}
		}
		res.Stored += added
		res.Duplicates += len(batch) - added
		res.Skipped += len(batch) - added
		batch = batch[:0]
		return nil
	}
	add := func(h heartbeat.Heartbeat) error {
		res.Read++
		if h.Validate() != nil {
			res.Invalid++
			res.Skipped++
			return nil
		}
		h.ID = 0
		if h.Editor == "" && h.OS == "" {
			h.Editor, h.OS = heartbeat.ParseUserAgent(h.UserAgent)
		}
		batch = append(batch, h)
		if len(batch) >= importBatch {
			return flush()
		}
		return nil
	}

	existing, err := s.store.Rules(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err, "rules")
		return
	}
	addRule := func(rl heartbeat.Rule) error {
		rl.ID = 0
		if heartbeat.CheckRule(rl) != nil || len(existing) >= maxRules {
			res.Rules.Skipped++
			return nil
		}
		for _, e := range existing {
			if e.Kind == rl.Kind && strings.EqualFold(e.Match, rl.Match) {
				res.Rules.Skipped++
				return nil
			}
		}
		saved, err := s.store.AddRule(r.Context(), u.ID, rl)
		if err != nil {
			return storeError{err}
		}
		existing = append(existing, saved)
		res.Rules.Added++
		return nil
	}
	now := float64(time.Now().Unix())
	addEntry := func(m exportedEntry) error {
		m.Project, m.Note = strings.TrimSpace(m.Project), strings.TrimSpace(m.Note)
		if m.Project == "" || len(m.Project) > 200 || len(m.Note) > 500 || m.Duration < 60 || m.Duration > maxManualMinutes*60 ||
			m.Start < 946684800 || m.Start+m.Duration > now+60 {
			res.Entries.Skipped++
			return nil
		}
		overlap, err := s.store.ManualEntries(r.Context(), u.ID, m.Start, m.Start+m.Duration)
		if err != nil {
			return storeError{err}
		}
		if len(overlap) > 0 {
			res.Entries.Skipped++
			return nil
		}
		if _, err := s.store.AddManualEntry(r.Context(), u.ID, store.ManualEntry{Start: m.Start, Duration: m.Duration, Project: m.Project, Note: m.Note}); err != nil {
			return storeError{err}
		}
		res.Entries.Added++
		return nil
	}

	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxImportBytes))
	addAgent := func(e store.AgentEvent) error {
		in := agentEventIn{Agent: e.Agent, Session: e.Session, Event: e.Kind, Time: e.Time, Project: e.Project, Branch: e.Branch, Usage: e.Usage}
		if e.Time == 0 || !in.check(now) {
			res.Agents.Skipped++
			return nil
		}
		e.Agent, e.Session, e.Project, e.Branch = in.Agent, in.Session, in.Project, in.Branch
		added, err := s.store.InsertAgentEvent(r.Context(), u.ID, e)
		if err != nil {
			return storeError{err}
		}
		if added {
			res.Agents.Added++
		} else {
			res.Agents.Skipped++
		}
		return nil
	}
	err = walkExport(dec, exportSinks{heartbeat: add, rule: addRule, entry: addEntry, agent: addAgent})
	if res.Rules.Added+res.Entries.Added > 0 {
		s.insightCache.forget(u.ID)
	}
	if err == nil {
		err = flush()
	}
	if err != nil {
		var tooBig *http.MaxBytesError
		switch {
		case errors.As(err, &tooBig):
			writeErr(w, http.StatusRequestEntityTooLarge, "file is larger than 1 GB")
		case errors.Is(err, errNotExport):
			writeErr(w, http.StatusBadRequest, err.Error())
		case errors.As(err, new(storeError)):
			s.log.Error("import", "err", err)
			writeErr(w, http.StatusInternalServerError, "could not store heartbeats")
		default: // anything the decoder raised: truncated or malformed JSON
			writeErr(w, http.StatusBadRequest, fmt.Sprintf("the file is not valid JSON (%d heartbeats were saved before the error)", res.Stored))
		}
		return
	}
	if res.Read == 0 && res.Rules == (addedSkipped{}) && res.Entries == (addedSkipped{}) && res.Agents == (addedSkipped{}) {
		writeErr(w, http.StatusBadRequest, errNotExport.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

type storeError struct{ error }

func (e storeError) Unwrap() error { return e.error }

var errNotExport = errors.New("no heartbeats found: upload the heartbeats export from WakaTime (Settings → Account → Export my data) or a TimeCodin export")

// exportSinks receive what walkExport finds.
type exportSinks struct {
	heartbeat func(heartbeat.Heartbeat) error
	rule      func(heartbeat.Rule) error
	entry     func(exportedEntry) error
	agent     func(store.AgentEvent) error
}

// walkExport reads the top level of an export and hands each item to sinks.
func walkExport(dec *json.Decoder, sinks exportSinks) error {
	add := sinks.heartbeat
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	switch tok {
	case json.Delim('['):
		return eachInArray(dec, func() error {
			var h heartbeat.Heartbeat
			if err := dec.Decode(&h); err != nil {
				return err
			}
			return add(h)
		})
	case json.Delim('{'):
		for dec.More() {
			key, err := dec.Token()
			if err != nil {
				return err
			}
			switch key {
			case "heartbeats", "data":
				if err := expectArray(dec, func() error {
					var h heartbeat.Heartbeat
					if err := dec.Decode(&h); err != nil {
						return err
					}
					return add(h)
				}); err != nil {
					return err
				}
			case "rules":
				if err := expectArray(dec, func() error {
					var rl heartbeat.Rule
					if err := dec.Decode(&rl); err != nil {
						return err
					}
					return sinks.rule(rl)
				}); err != nil {
					return err
				}
			case "manual_entries":
				if err := expectArray(dec, func() error {
					var m exportedEntry
					if err := dec.Decode(&m); err != nil {
						return err
					}
					return sinks.entry(m)
				}); err != nil {
					return err
				}
			case "agent_events":
				if err := expectArray(dec, func() error {
					var e store.AgentEvent
					if err := dec.Decode(&e); err != nil {
						return err
					}
					if sinks.agent == nil {
						return nil
					}
					return sinks.agent(e)
				}); err != nil {
					return err
				}
			case "days":
				if err := expectArray(dec, func() error {
					var day struct {
						Heartbeats []heartbeat.Heartbeat `json:"heartbeats"`
					}
					if err := dec.Decode(&day); err != nil {
						return err
					}
					for _, h := range day.Heartbeats {
						if err := add(h); err != nil {
							return err
						}
					}
					return nil
				}); err != nil {
					return err
				}
			default:
				var skip json.RawMessage
				if err := dec.Decode(&skip); err != nil {
					return err
				}
			}
		}
		return nil
	default:
		return errNotExport
	}
}

// expectArray reads an array value, or skips a non-array value (a WakaTime
// summary export has "days" without heartbeats, which simply yields nothing).
func expectArray(dec *json.Decoder, each func() error) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if tok != json.Delim('[') {
		if d, ok := tok.(json.Delim); ok && d == '{' {
			var skip json.RawMessage
			// Consume the rest of the object.
			for dec.More() {
				if _, err := dec.Token(); err != nil {
					return err
				}
				if err := dec.Decode(&skip); err != nil {
					return err
				}
			}
			_, err := dec.Token()
			return err
		}
		return nil
	}
	return eachInArray(dec, each)
}

func eachInArray(dec *json.Decoder, each func() error) error {
	for dec.More() {
		if err := each(); err != nil {
			return err
		}
	}
	_, err := dec.Token() // closing ]
	return err
}
