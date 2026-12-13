// Command taskweb は brainium の task と inbox を、読み取り専用の Web
// ページで出す。リクエストごとにイベントログを読み直し、何も書かない。
//
//	taskweb [-C DIR] [-addr HOST:PORT]
package main

import (
	"flag"
	"log"
	"net/http"

	"github.com/Warashi/brainium-tools/internal/repo"
	"github.com/Warashi/brainium-tools/internal/tasklog"
	"github.com/Warashi/brainium-tools/internal/taskweb"
)

func main() {
	dir := flag.String("C", ".", "brainium のリポジトリ")
	addr := flag.String("addr", "127.0.0.1:8080", "待ち受けるアドレス")
	flag.Parse()
	root, err := repo.Root(*dir)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("%s の task を http://%s で出す", root, *addr)
	log.Fatal(http.ListenAndServe(*addr, taskweb.Handler(tasklog.Log{Root: root})))
}
