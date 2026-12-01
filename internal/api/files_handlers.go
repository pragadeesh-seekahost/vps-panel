package api

import (
	"fmt"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/security"
)

// maxUploadBytes bounds one file upload.
const maxUploadBytes = 4 << 30

var mutatingFileOps = map[string]bool{"mkdir": true, "rename": true, "copy": true, "delete": true, "chmod": true, "extract": true, "compress": true}

func (s *Server) listFiles(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("path")
	res, err := s.sites.FileOp(r.Context(), siteFrom(r), agentproto.FSRequest{Op: "list", Path: p})
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": p, "entries": res.Entries, "truncated": res.Truncated})
}

func (s *Server) fileOp(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Op        string   `json:"op"`
		Path      string   `json:"path"`
		To        string   `json:"to"`
		Paths     []string `json:"paths"`
		Mode      string   `json:"mode"` // octal, for chmod
		Overwrite bool     `json:"overwrite"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if !mutatingFileOps[req.Op] {
		writeError(w, http.StatusUnprocessableEntity, "invalid", "Unknown file operation.")
		return
	}
	fr := agentproto.FSRequest{Op: req.Op, Path: req.Path, To: req.To, Paths: req.Paths, Overwrite: req.Overwrite}
	if req.Op == "chmod" {
		m, err := strconv.ParseUint(req.Mode, 8, 32)
		if err != nil || m > 0o7777 {
			writeError(w, http.StatusUnprocessableEntity, "invalid", "Permissions must be an octal number such as 644 or 755.")
			return
		}
		fr.Mode = uint32(m)
	}
	site := siteFrom(r)
	res, err := s.sites.FileOp(r.Context(), site, fr)
	details := map[string]string{"site": site.Domain, "path": truncateRunes(req.Path, 300)}
	if req.To != "" {
		details["to"] = truncateRunes(req.To, 300)
	}
	if len(req.Paths) > 0 {
		details["paths"] = truncateRunes(strings.Join(req.Paths, ", "), 500)
	}
	if req.Mode != "" {
		details["mode"] = req.Mode
	}
	s.auditAction(r, "file."+req.Op, site.Domain, details, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) readFileContent(w http.ResponseWriter, r *http.Request) {
	fc, err := s.sites.ReadText(r.Context(), siteFrom(r), r.URL.Query().Get("path"))
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, fc)
}

func (s *Server) writeFileContent(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 3<<20)
	var req struct {
		Path        string `json:"path"`
		Content     string `json:"content"`
		ExpectMtime int64  `json:"expect_mtime,string"`
		Create      bool   `json:"create"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	site := siteFrom(r)
	res, err := s.sites.WriteText(r.Context(), site, req.Path, req.Content, req.ExpectMtime, req.Create)
	action := "file.save"
	if req.Create {
		action = "file.create"
	}
	s.auditAction(r, action, site.Domain, map[string]string{"site": site.Domain, "path": truncateRunes(req.Path, 300)}, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// attachment sets headers so the browser saves the response as name and
// never renders it (site files must not run as the panel's origin).
func attachment(w http.ResponseWriter, name, contentType string) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
}

func (s *Server) streamDownload(w http.ResponseWriter, r *http.Request, name, contentType, action string, run func(*headerWriter) error) {
	site := siteFrom(r)
	streaming(w)
	attachment(w, name, contentType)
	hw := &headerWriter{w: w}
	err := run(hw)
	s.auditAction(r, action, site.Domain, map[string]string{"site": site.Domain, "name": truncateRunes(name, 200)}, err)
	if err != nil && !hw.wrote {
		w.Header().Del("Content-Disposition")
		w.Header().Del("Content-Security-Policy")
		s.sitesError(w, err)
		return
	}
	if err != nil {
		s.log.Warn("download failed mid-stream", "name", name, "err", err)
		panic(http.ErrAbortHandler)
	}
}

func (s *Server) downloadFile(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("path")
	s.streamDownload(w, r, path.Base("/"+p), "application/octet-stream", "file.download", func(hw *headerWriter) error {
		return s.sites.DownloadFile(r.Context(), siteFrom(r), p, hw)
	})
}

func (s *Server) downloadZip(w http.ResponseWriter, r *http.Request) {
	paths := r.URL.Query()["path"]
	if len(paths) == 0 {
		writeError(w, http.StatusUnprocessableEntity, "invalid", "Choose what to download.")
		return
	}
	name := "files.zip"
	if len(paths) == 1 {
		if b := path.Base("/" + paths[0]); b != "/" {
			name = b + ".zip"
		}
	}
	s.streamDownload(w, r, name, "application/zip", "file.download_zip", func(hw *headerWriter) error {
		return s.sites.DownloadZip(r.Context(), siteFrom(r), paths, hw)
	})
}

func (s *Server) uploadFile(w http.ResponseWriter, r *http.Request) {
	site := siteFrom(r)
	p := r.URL.Query().Get("path")
	overwrite := r.URL.Query().Get("overwrite") == "1"
	streaming(w)
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	res, err := s.sites.UploadFile(r.Context(), site, p, overwrite, 0, r.ContentLength, r.Body)
	s.auditAction(r, "file.upload", site.Domain, map[string]string{"site": site.Domain, "path": truncateRunes(p, 300), "bytes": strconv.FormatInt(r.ContentLength, 10)}, err)
	if err != nil {
		s.sitesError(w, err)
		return
	}
	// Checked for malware as it arrives: a match goes to quarantine at once.
	// A check that cannot run leaves the file to the nightly scan.
	var blocked *security.BlockedUpload
	if s.security != nil {
		if blocked, err = s.security.CheckUpload(r.Context(), site, p); err != nil {
			s.log.Warn("checking an upload for malware", "site", site.Domain, "path", p, "err", err)
		}
	}
	if blocked != nil {
		s.auditAction(r, "file.upload_blocked", site.Domain, map[string]string{"site": site.Domain, "path": truncateRunes(p, 300), "signature": blocked.Signature}, nil)
		writeError(w, http.StatusUnprocessableEntity, "malware",
			fmt.Sprintf("Upload blocked: %s contains malware (%s). It was moved to quarantine and is not on the website; see Security → Malware.", path.Base(p), blocked.Signature))
		return
	}
	writeJSON(w, http.StatusOK, res)
}
