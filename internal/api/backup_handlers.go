package api

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/backup"
	"github.com/pragadeesh-seekahost/vps-panel/internal/jobs"
	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
)

func (s *Server) backupError(w http.ResponseWriter, err error) {
	var inv backup.Invalid
	var ae *agentproto.Error
	switch {
	case errors.Is(err, backup.ErrNotFound), errors.Is(err, sites.ErrNotFound), errors.Is(err, sql.ErrNoRows):
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
	case errors.Is(err, jobs.ErrBusy):
		writeError(w, http.StatusConflict, "busy", err.Error())
	case errors.As(err, &inv):
		writeError(w, http.StatusUnprocessableEntity, "invalid", err.Error())
	case errors.As(err, &ae):
		s.agentError(w, err)
	default:
		s.internalError(w, err)
	}
}

func urlID(r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	return id, err == nil && id > 0
}

func queryID(r *http.Request, name string) int64 {
	id, _ := strconv.ParseInt(r.URL.Query().Get(name), 10, 64)
	return id
}

// ------------------------------------------------------------ owners and admins

type backupsResponse struct {
	Destinations []backup.Destination `json:"destinations"`
	Plans        []backup.Plan        `json:"plans"`
	Runs         []backup.Run         `json:"runs"`
	TimeZone     string               `json:"time_zone"` // the server's, which schedules use
}

// serverTimeZone names the server's time zone for schedule labels, e.g.
// "UTC" or "IST (UTC+05:30)".
func serverTimeZone() string {
	now := time.Now()
	name, off := now.Zone()
	if off == 0 {
		return "UTC"
	}
	return name + " (UTC" + now.Format("-07:00") + ")"
}

func (s *Server) backupsOverview(w http.ResponseWriter, r *http.Request) {
	res := backupsResponse{TimeZone: serverTimeZone()}
	var err error
	if res.Destinations, err = s.backups.Destinations(r.Context()); err == nil {
		if res.Plans, err = s.backups.Plans(r.Context()); err == nil {
			res.Runs, err = s.backups.Runs(r.Context(), 30)
		}
	}
	if err != nil {
		s.backupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) createBackupDestination(w http.ResponseWriter, r *http.Request) {
	var req backup.DestinationInput
	if !decodeJSON(w, r, &req) {
		return
	}
	res, err := s.backups.CreateDestination(r.Context(), req)
	s.auditAction(r, "backup.destination_add", req.Name, map[string]string{"kind": req.Kind, "existing_repository": boolString(req.Password != "")}, err)
	if err != nil {
		s.backupError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) deleteBackupDestination(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(r, "did")
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	err := s.backups.DeleteDestination(r.Context(), id)
	s.auditAction(r, "backup.destination_delete", chi.URLParam(r, "did"), nil, err)
	if err != nil {
		s.backupError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) backupDestinationPassword(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(r, "did")
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	pw, err := s.backups.Password(r.Context(), id)
	s.auditAction(r, "backup.password_view", chi.URLParam(r, "did"), nil, err)
	if err != nil {
		s.backupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"password": pw})
}

func (s *Server) checkBackupDestination(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(r, "did")
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	job, err := s.backups.StartCheck(r.Context(), sessionFrom(r).User.ID, id, "manual")
	s.auditAction(r, "backup.check", chi.URLParam(r, "did"), nil, err)
	if err != nil {
		s.backupError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{Job: job})
}

func (s *Server) backupDestinationSnapshots(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(r, "did")
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	list, err := s.backups.Snapshots(r.Context(), id, nil)
	if err != nil {
		s.backupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"snapshots": list})
}

func (s *Server) backupSSHKey(w http.ResponseWriter, r *http.Request) {
	key, err := s.backups.SSHKey(r.Context())
	if err != nil {
		s.backupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"public_key": key})
}

func (s *Server) createBackupPlan(w http.ResponseWriter, r *http.Request) {
	var req backup.Plan
	if !decodeJSON(w, r, &req) {
		return
	}
	p, err := s.backups.CreatePlan(r.Context(), req)
	s.auditAction(r, "backup.plan_add", req.Name, nil, err)
	if err != nil {
		s.backupError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) updateBackupPlan(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(r, "pid")
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	var req backup.Plan
	if !decodeJSON(w, r, &req) {
		return
	}
	p, err := s.backups.UpdatePlan(r.Context(), id, req)
	s.auditAction(r, "backup.plan_update", req.Name, map[string]string{"enabled": boolString(req.Enabled)}, err)
	if err != nil {
		s.backupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) deleteBackupPlan(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(r, "pid")
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	err := s.backups.DeletePlan(r.Context(), id)
	s.auditAction(r, "backup.plan_delete", chi.URLParam(r, "pid"), nil, err)
	if err != nil {
		s.backupError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) runBackupPlan(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(r, "pid")
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	job, err := s.backups.StartPlan(r.Context(), sessionFrom(r).User.ID, id, "manual")
	s.auditAction(r, "backup.plan_run", chi.URLParam(r, "pid"), nil, err)
	if err != nil {
		s.backupError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{Job: job})
}

// ------------------------------------------------------------ one site (site managers too)

type destinationName struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// siteBackupDestinations names the destinations, without where they are.
func (s *Server) siteBackupDestinations(w http.ResponseWriter, r *http.Request) {
	list, err := s.backups.Destinations(r.Context())
	if err != nil {
		s.backupError(w, err)
		return
	}
	out := make([]destinationName, 0, len(list))
	for _, d := range list {
		out = append(out, destinationName{ID: d.ID, Name: d.Name, Kind: d.Kind})
	}
	writeJSON(w, http.StatusOK, map[string]any{"destinations": out})
}

func (s *Server) siteBackups(w http.ResponseWriter, r *http.Request) {
	site := siteFrom(r)
	list, err := s.backups.Snapshots(r.Context(), queryID(r, "destination"), &site)
	if err != nil {
		s.backupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"snapshots": list})
}

func (s *Server) siteBackupNow(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DestinationID int64 `json:"destination_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	site := siteFrom(r)
	job, err := s.backups.StartSite(r.Context(), sessionFrom(r).User.ID, site, req.DestinationID)
	s.auditAction(r, "backup.site", site.Domain, map[string]string{"destination": strconv.FormatInt(req.DestinationID, 10)}, err)
	if err != nil {
		s.backupError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{Job: job})
}

func (s *Server) siteBackupBrowse(w http.ResponseWriter, r *http.Request) {
	site := siteFrom(r)
	q := r.URL.Query()
	res, err := s.backups.Browse(r.Context(), queryID(r, "destination"), site, q.Get("snapshot"), q.Get("path"))
	if err != nil {
		s.backupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) siteBackupRestore(w http.ResponseWriter, r *http.Request) {
	var req backup.RestoreRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	site := siteFrom(r)
	job, err := s.backups.StartRestore(r.Context(), sessionFrom(r).User.ID, site, req)
	s.auditAction(r, "backup.restore", site.Domain, map[string]string{
		"snapshot": req.Snapshot, "files": boolString(req.Files), "paths": strconv.Itoa(len(req.Paths)), "databases": strconv.Itoa(len(req.DBs)),
	}, err)
	if err != nil {
		s.backupError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, jobResponse{Job: job})
}
