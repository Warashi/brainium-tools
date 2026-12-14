package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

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
