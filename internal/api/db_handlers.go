package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/pragadeesh-seekahost/vps-panel/internal/sites"
)

// maxImportBytes bounds one database import upload.
const maxImportBytes = 8 << 30

func (s *Server) listDatabases(w http.ResponseWriter, r *http.Request) {
	res, err := s.sites.Databases(r.Context(), siteFrom(r))
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) createDatabase(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"` // the part after "<slug>_"
		// User, when set, also creates a user (suffix) with a generated
		// password that can use the new database.
		User string `json:"user"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	site := siteFrom(r)
	name, err := s.sites.CreateDatabase(r.Context(), site, req.Name)
	s.auditAction(r, "db.create", name, map[string]string{"site": site.Domain}, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	resp := map[string]string{"name": name}
	if req.User != "" {
		user, err := sites.DBName(site, req.User)
		if err == nil {
			var pw string
			pw, err = s.sites.ApplyDatabaseUser(r.Context(), site, user, "", true, []string{name})
			resp["user"], resp["password"] = user, pw
		}
		s.auditAction(r, "db.user_create", user, map[string]string{"site": site.Domain, "dbs": name}, err)
		if err != nil {
			s.sitesError(w, err)
			return
		}
	}
	writeJSON(w, http.StatusCreated, resp)
}

func (s *Server) dropDatabase(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Confirm string `json:"confirm"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	name := chi.URLParam(r, "name")
	if req.Confirm != name {
		writeError(w, http.StatusUnprocessableEntity, "invalid", "Type the database name to confirm.")
		return
	}
	site := siteFrom(r)
	err := s.sites.DropDatabase(r.Context(), site, name)
	s.auditAction(r, "db.drop", name, map[string]string{"site": site.Domain}, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type dbUserRequest struct {
	Name string `json:"name"` // suffix, only when creating
	// Password: "" keeps the current one; GeneratePassword makes a new one.
	Password         string   `json:"password"`
	GeneratePassword bool     `json:"generate_password"`
	DBs              []string `json:"dbs"`
}

func (s *Server) applyDatabaseUser(create bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req dbUserRequest
		if !decodeJSON(w, r, &req) {
			return
		}
		site := siteFrom(r)
		name := chi.URLParam(r, "name")
		if create {
			var err error
			if name, err = sites.DBName(site, req.Name); err != nil {
				s.sitesError(w, err)
				return
			}
			if req.Password == "" {
				req.GeneratePassword = true
			}
		}
		pw, err := s.sites.ApplyDatabaseUser(r.Context(), site, name, req.Password, req.GeneratePassword, req.DBs)
		action := "db.user_update"
		if create {
			action = "db.user_create"
		}
		s.auditAction(r, action, name, map[string]string{
			"site": site.Domain, "dbs": truncateRunes(joinComma(req.DBs), 500),
			"password_changed": boolString(req.Password != "" || req.GeneratePassword),
		}, err)
		if err != nil {
			s.sitesError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"name": name, "password": pw})
	}
}

func joinComma(v []string) string {
	out := ""
	for i, x := range v {
		if i > 0 {
			out += ","
		}
		out += x
	}
	return out
}

func (s *Server) dropDatabaseUser(w http.ResponseWriter, r *http.Request) {
	site := siteFrom(r)
	name := chi.URLParam(r, "name")
	err := s.sites.DropDatabaseUser(r.Context(), site, name)
	s.auditAction(r, "db.user_drop", name, map[string]string{"site": site.Domain}, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// streaming lifts the server's read and write deadlines for transfers that
// can take longer than an ordinary request.
func streaming(w http.ResponseWriter) {
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Time{})
	_ = rc.SetWriteDeadline(time.Time{})
}

func (s *Server) exportDatabase(w http.ResponseWriter, r *http.Request) {
	site := siteFrom(r)
	name := chi.URLParam(r, "name")
	streaming(w)
	filename := name + "-" + time.Now().UTC().Format("20060102-150405") + ".sql.gz"
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	hw := &headerWriter{w: w}
	err := s.sites.ExportDatabase(r.Context(), site, name, hw)
	s.auditAction(r, "db.export", name, map[string]string{"site": site.Domain}, err)
	if err != nil && !hw.wrote {
		w.Header().Del("Content-Disposition")
		s.sitesError(w, err)
		return
	}
	if err != nil {
		// Headers are gone: break the connection so the browser shows a
		// failed download instead of a truncated file.
		s.log.Warn("database export failed mid-stream", "db", name, "err", err)
		panic(http.ErrAbortHandler)
	}
}

// headerWriter remembers whether any body bytes were sent.
type headerWriter struct {
	w     http.ResponseWriter
	wrote bool
}

func (h *headerWriter) Write(p []byte) (int, error) {
	h.wrote = true
	return h.w.Write(p)
}

func (s *Server) importDatabase(w http.ResponseWriter, r *http.Request) {
	site := siteFrom(r)
	name := chi.URLParam(r, "name")
	streaming(w)
	r.Body = http.MaxBytesReader(w, r.Body, maxImportBytes)
	res, err := s.sites.ImportDatabase(r.Context(), site, name, r.ContentLength, r.Body)
	s.auditAction(r, "db.import", name, map[string]string{"site": site.Domain, "bytes": strconv.FormatInt(res.Bytes, 10)}, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
