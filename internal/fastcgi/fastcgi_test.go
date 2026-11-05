package fastcgi

import (
	"bytes"
	"context"
	"crypto/rand"
	"io"
	"net"
	"net/http"
	"net/http/fcgi"
	"net/http/httptest"
	"strings"
	"testing"
)

func serve(t *testing.T, h http.Handler) *Client {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go fcgi.Serve(ln, h)
	return &Client{Dial: func(ctx context.Context) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "tcp", ln.Addr().String())
	}}
}

func TestServe(t *testing.T) {
	big := make([]byte, 300_000)
	_, _ = rand.Read(big)
	c := serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		env := fcgi.ProcessEnv(r)
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/redirect":
			http.SetCookie(w, &http.Cookie{Name: "a", Value: "1"})
			http.SetCookie(w, &http.Cookie{Name: "b", Value: "2"})
			w.Header().Set("Location", "/pma/index.php")
			w.WriteHeader(http.StatusFound)
		case "/echo":
			w.Header().Set("X-Script", env["SCRIPT_FILENAME"])
			w.Header().Set("X-User", r.Header.Get("X-Skpanel-Pma-User"))
			w.WriteHeader(http.StatusTeapot)
			w.Write(body)
		}
	}))
	ctx := context.Background()

	rec := httptest.NewRecorder()
	env := map[string]string{
		"REQUEST_METHOD": "POST", "REQUEST_URI": "/echo", "SCRIPT_FILENAME": "/srv/" + strings.Repeat("x", 200) + ".php",
		"SERVER_PROTOCOL": "HTTP/1.1", "CONTENT_LENGTH": "300000", "HTTP_X_SKPANEL_PMA_USER": "skppma_1",
	}
	if err := c.Serve(ctx, rec, env, bytes.NewReader(big)); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusTeapot || !bytes.Equal(rec.Body.Bytes(), big) || rec.Header().Get("X-User") != "skppma_1" || !strings.HasSuffix(rec.Header().Get("X-Script"), "x.php") {
		t.Fatalf("echo: %d %d bytes %v", rec.Code, rec.Body.Len(), rec.Header())
	}

	rec = httptest.NewRecorder()
	if err := c.Serve(ctx, rec, map[string]string{"REQUEST_METHOD": "GET", "REQUEST_URI": "/redirect", "SERVER_PROTOCOL": "HTTP/1.1"}, nil); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/pma/index.php" || len(rec.Header().Values("Set-Cookie")) != 2 {
		t.Fatalf("redirect: %d %v", rec.Code, rec.Header())
	}
}

func TestServeConnectionRefused(t *testing.T) {
	c := &Client{Dial: func(ctx context.Context) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", "/nonexistent/socket")
	}}
	if err := c.Serve(context.Background(), httptest.NewRecorder(), map[string]string{}, nil); err == nil {
		t.Fatal("no error")
	}
}
