package main

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func TestProxyPassesRequestAndResponseThroughUnixSocket(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "taskweb.sock")
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	upstream := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		w.Header().Set("Location", "/")
		w.WriteHeader(http.StatusSeeOther)
		io.WriteString(w, r.Method+" "+r.URL.Path+" "+r.Host+" "+r.PostForm.Get("title"))
	})}
	go upstream.Serve(ln)
	defer upstream.Close()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "https://hestia-taskweb.example.ts.net/capture", strings.NewReader(url.Values{"title": {"a b"}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	proxy(socket).ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
		t.Fatalf("code = %d, Location = %q", rec.Code, rec.Header().Get("Location"))
	}
	if got, want := rec.Body.String(), "POST /capture hestia-taskweb.example.ts.net a b"; got != want {
		t.Fatalf("upstream saw %q, want %q", got, want)
	}
}

func TestRedirectToHTTPSKeepsPathAndQuery(t *testing.T) {
	rec := httptest.NewRecorder()
	redirectToHTTPS("hestia-taskweb.example.ts.net").ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://hestia-taskweb/task/a?x=1", nil))
	if rec.Code != http.StatusMovedPermanently {
		t.Fatalf("code = %d", rec.Code)
	}
	if got, want := rec.Header().Get("Location"), "https://hestia-taskweb.example.ts.net/task/a?x=1"; got != want {
		t.Fatalf("Location = %q, want %q", got, want)
	}
}

func TestWithHSTSAddsHeader(t *testing.T) {
	rec := httptest.NewRecorder()
	withHSTS(http.NotFoundHandler()).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if got := rec.Header().Get("Strict-Transport-Security"); got != "max-age=31536000" {
		t.Fatalf("Strict-Transport-Security = %q", got)
	}
	if rec.Code != http.StatusNotFound {
		t.Fatalf("code = %d", rec.Code)
	}
}
