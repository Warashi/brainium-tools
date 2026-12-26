package taskweb

import (
	"context"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"testing"
)

func TestListenServesOnUnixSocket(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "taskweb.sock")
	// 前回の起動が残した socket があっても待ち受けられる
	for range 2 {
		ln, err := Listen("unix:" + socket)
		if err != nil {
			t.Fatal(err)
		}
		srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") })}
		go srv.Serve(ln)
		client := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		}}}
		res, err := client.Get("http://taskweb/")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if string(body) != "ok" {
			t.Fatalf("body = %q", body)
		}
		client.CloseIdleConnections()
		// Close は socket を消すので、残った場合を作るために unlink させない
		ln.(*net.UnixListener).SetUnlinkOnClose(false)
		srv.Close()
	}
}

func TestListenServesOnTCP(t *testing.T) {
	ln, err := Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if got := ln.Addr().Network(); got != "tcp" {
		t.Fatalf("network = %q", got)
	}
}
