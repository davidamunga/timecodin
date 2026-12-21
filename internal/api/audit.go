package api

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/davidamunga/timecodin/internal/store"
)

func (s *Server) auditRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/orgs/{org}/audit", s.withOrg(store.RoleAdmin, s.getAudit))
}

// audit records a change. A failure is logged, never shown: the change
// itself already happened.
func (s *Server) audit(r *http.Request, orgID int64, actor store.User, action, target, detail string) {
	if err := s.store.AddAudit(r.Context(), orgID, store.AuditEntry{Actor: actor.Username, Action: action, Target: target, Detail: detail}); err != nil {
		s.log.Error("audit", "err", err, "action", action)
	}
}

func (s *Server) getAudit(w http.ResponseWriter, r *http.Request, _ store.User, org store.Org, _ store.Role) {
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	const page = 50
	list, err := s.store.Audit(r.Context(), org.ID, before, page+1)
	if err != nil {
		s.fail(w, err, "audit")
		return
	}
	more := len(list) > page
	if more {
		list = list[:page]
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": list, "more": more})
}

// settingsChanges describes what changed between two sets of org settings.
func settingsChanges(a, b store.OrgSettings) string {
	var out []string
	if a.TimeoutMinutes != b.TimeoutMinutes {
		out = append(out, fmt.Sprintf("idle timeout %d → %d min", a.TimeoutMinutes, b.TimeoutMinutes))
	}
	if a.HideFileNames != b.HideFileNames {
		out = append(out, map[bool]string{true: "file names hidden", false: "file names shown"}[b.HideFileNames])
	}
	if a.AdminsNeed2FA != b.AdminsNeed2FA {
		out = append(out, map[bool]string{true: "admins need two-step sign-in", false: "admins don’t need two-step sign-in"}[b.AdminsNeed2FA])
	}
	if a.MemberStats != b.MemberStats {
		out = append(out, "member time visible to "+b.MemberStats)
	}
	return strings.Join(out, "; ")
}
