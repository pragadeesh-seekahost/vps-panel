package sites

import (
	"bytes"
	"context"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/pragadeesh-seekahost/vps-panel/internal/agentproto"
	"github.com/pragadeesh-seekahost/vps-panel/internal/fault"
)

// MaxEditBytes is the largest file the browser editor opens.
const MaxEditBytes = 2 << 20

// FileOp runs a non-streaming file operation in the site's home.
func (svc *Service) FileOp(ctx context.Context, site Site, req agentproto.FSRequest) (agentproto.FSResponse, error) {
	req.Slug = site.Slug
	var res agentproto.FSResponse
	err := svc.agent.Call(ctx, agentproto.OpFS, req, &res)
	if res.Entries == nil && req.Op == "list" && err == nil {
		res.Entries = []agentproto.FSEntry{}
	}
	return res, err
}

// DownloadFile streams one file.
func (svc *Service) DownloadFile(ctx context.Context, site Site, path string, w io.Writer) error {
	sa, err := svc.streamAgent()
	if err != nil {
		return err
	}
	return sa.Download(ctx, agentproto.OpFSRead, agentproto.FSRequest{Slug: site.Slug, Path: path}, w, nil)
}

// DownloadZip streams a zip of paths.
func (svc *Service) DownloadZip(ctx context.Context, site Site, paths []string, w io.Writer) error {
	sa, err := svc.streamAgent()
	if err != nil {
		return err
	}
	return sa.Download(ctx, agentproto.OpFSZip, agentproto.FSRequest{Slug: site.Slug, Paths: paths}, w, nil)
}

// UploadFile stores r at path.
// size is the upload's length when known (-1 or 0 when not); the agent
// checks it against free space before writing.
func (svc *Service) UploadFile(ctx context.Context, site Site, path string, overwrite bool, expectMtime, size int64, r io.Reader) (agentproto.FSResponse, error) {
	var res agentproto.FSResponse
	sa, err := svc.streamAgent()
	if err != nil {
		return res, err
	}
	err = sa.Upload(ctx, agentproto.OpFSWrite, agentproto.FSRequest{Slug: site.Slug, Path: path, Overwrite: overwrite, ExpectMtime: expectMtime, Size: max(size, 0)}, r, &res)
	return res, err
}

type FileContent struct {
	Path    string `json:"path"`
	Content string `json:"content"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"mtime,string"`
	Mode    string `json:"mode"`
	Binary  bool   `json:"binary"`
}

// ReadText reads a file for the editor (at most MaxEditBytes).
func (svc *Service) ReadText(ctx context.Context, site Site, path string) (FileContent, error) {
	sa, err := svc.streamAgent()
	if err != nil {
		return FileContent{}, err
	}
	var buf bytes.Buffer
	var res agentproto.FSResponse
	err = sa.Download(ctx, agentproto.OpFSRead, agentproto.FSRequest{Slug: site.Slug, Path: path, MaxBytes: MaxEditBytes}, &buf, &res)
	if err != nil {
		return FileContent{}, err
	}
	fc := FileContent{Path: path}
	if res.Entry != nil {
		fc.Size, fc.ModTime, fc.Mode = res.Entry.Size, res.Entry.ModTime, res.Entry.Mode
	}
	b := buf.Bytes()
	if bytes.IndexByte(b, 0) >= 0 || !utf8.Valid(b) {
		fc.Binary = true
		return fc, nil
	}
	fc.Content = string(b)
	return fc, nil
}

// WriteText saves editor content. expectMtime guards against overwriting a
// change made since the file was opened; create makes a new file instead.
func (svc *Service) WriteText(ctx context.Context, site Site, path, content string, expectMtime int64, create bool) (agentproto.FSResponse, error) {
	if len(content) > MaxEditBytes {
		return agentproto.FSResponse{}, fault.Invalid("the file is too large to save from the editor")
	}
	return svc.UploadFile(ctx, site, path, !create, expectMtime, int64(len(content)), strings.NewReader(content))
}
