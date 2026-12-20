// Command taskweb-tailnet は unix socket で待つ taskweb を、自前の
// Tailscale ノードとして tailnet の中だけに HTTPS で出す。証明書は
// Tailscale から取るので、tailnet の MagicDNS と HTTPS を有効にしておく。
// http は https へ移す。host に tailscaled を要らず、ローカルのポートも
// 開けない。初回はログに出る URL を開いてノードを登録する。
//
// ノードの鍵を持つこのプロセスは中継だけをし、リポジトリを読まない。書
// き込みで git を動かす taskweb を別の権限で動かせば、リポジトリの Git
// 設定を書ける相手も鍵に届かない。
//
//	taskweb-tailnet -upstream PATH [-hostname NAME] [-state-dir DIR]
package main

import (
	"context"
	"flag"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"

	"tailscale.com/tsnet"
)

func main() {
	upstream := flag.String("upstream", "", "taskweb が -addr unix:PATH で待つ unix socket")
	hostname := flag.String("hostname", "taskweb", "tailnet でのホスト名")
	state := flag.String("state-dir", "", "ノードの鍵と状態を置くディレクトリ。空なら tsnet の既定")
	flag.Parse()
	if *upstream == "" {
		log.Fatal("-upstream が要る")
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
	log.Printf("%s の taskweb を tailnet の https://%s/ で出す", *upstream, domain)
	log.Fatal(http.Serve(tlsLn, withHSTS(proxy(*upstream))))
}

// proxy は、リクエストを socket で待つ taskweb へそのまま渡す。
func proxy(socket string) http.Handler {
	return &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(&url.URL{Scheme: "http", Host: "taskweb"})
			r.Out.Host = r.In.Host
		},
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		}},
	}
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
