// Command taskweb-tailnet は taskweb のページを、自前の Tailscale ノードと
// して tailnet の中だけに HTTPS で出す。証明書は Tailscale から取るので、
// tailnet の MagicDNS と HTTPS を有効にしておく。http は https へ移す。
// host に tailscaled を要らず、ローカルのポートも開けない。初回はログに出
// る URL を開いてノードを登録する。
//
// -tasklog を渡すと、tailnet に届く相手は誰でも画面から task を書ける。
//
//	taskweb-tailnet [-C DIR] [-hostname NAME] [-state-dir DIR] [-tasklog PATH]
package main

import (
	"flag"
	"log"
	"net/http"
	"net/url"

	"github.com/Warashi/brainium-tools/internal/repo"
	"github.com/Warashi/brainium-tools/internal/tasklog"
	"github.com/Warashi/brainium-tools/internal/taskweb"
	"tailscale.com/tsnet"
)

func main() {
	dir := flag.String("C", ".", "brainium のリポジトリ")
	hostname := flag.String("hostname", "taskweb", "tailnet でのホスト名")
	state := flag.String("state-dir", "", "ノードの鍵と状態を置くディレクトリ。空なら tsnet の既定")
	writer := flag.String("tasklog", "", "画面からの操作を書く tasklog のパス。空なら読み取り専用")
	flag.Parse()
	root, err := repo.Root(*dir)
	if err != nil {
		log.Fatal(err)
	}
	s := &tsnet.Server{Hostname: *hostname, Dir: *state}
	defer s.Close()
	tlsLn, err := s.ListenTLS("tcp", ":443")
	if err != nil {
		log.Fatal(err)
	}
	// ListenTLS は証明書の名前が無ければ失敗するので、ここでは 1 つ以上ある
	domain := s.CertDomains()[0]
	httpLn, err := s.Listen("tcp", ":80")
	if err != nil {
		log.Fatal(err)
	}
	go func() { log.Fatal(http.Serve(httpLn, redirectToHTTPS(domain))) }()
	log.Printf("%s の task を tailnet の https://%s/ で出す", root, domain)
	var write taskweb.Writer
	if *writer != "" {
		write = taskweb.Tasklog(*writer, root)
	}
	log.Fatal(http.Serve(tlsLn, withHSTS(taskweb.Handler(tasklog.Log{Root: root}, write))))
}

// redirectToHTTPS は、短い名前や http で来たリクエストを、証明書の名前
// host の https の同じパスへ移す。
func redirectToHTTPS(host string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := url.URL{Scheme: "https", Host: host, Path: r.URL.Path, RawQuery: r.URL.RawQuery}
		http.Redirect(w, r, u.String(), http.StatusMovedPermanently)
	})
}

// withHSTS は h の応答に HSTS を付ける。
func withHSTS(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		h.ServeHTTP(w, r)
	})
}
