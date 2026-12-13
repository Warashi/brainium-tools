// Command taskweb-tailnet は taskweb のページを、自前の Tailscale ノードと
// して tailnet の中だけに出す。host に tailscaled を要らず、ローカルのポー
// トも開けない。初回はログに出る URL を開いてノードを登録する。
//
//	taskweb-tailnet [-C DIR] [-hostname NAME] [-state-dir DIR]
package main

import (
	"flag"
	"log"
	"net/http"

	"github.com/Warashi/brainium-tools/internal/repo"
	"github.com/Warashi/brainium-tools/internal/tasklog"
	"github.com/Warashi/brainium-tools/internal/taskweb"
	"tailscale.com/tsnet"
)

func main() {
	dir := flag.String("C", ".", "brainium のリポジトリ")
	hostname := flag.String("hostname", "taskweb", "tailnet でのホスト名")
	state := flag.String("state-dir", "", "ノードの鍵と状態を置くディレクトリ。空なら tsnet の既定")
	flag.Parse()
	root, err := repo.Root(*dir)
	if err != nil {
		log.Fatal(err)
	}
	s := &tsnet.Server{Hostname: *hostname, Dir: *state}
	defer s.Close()
	ln, err := s.Listen("tcp", ":80")
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("%s の task を tailnet の http://%s/ で出す", root, *hostname)
	log.Fatal(http.Serve(ln, taskweb.Handler(tasklog.Log{Root: root})))
}
