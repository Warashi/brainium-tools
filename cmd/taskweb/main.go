// Command taskweb は brainium の task と inbox を Web ページで出す。リク
// エストごとにイベントログを読み直す。-tasklog を渡さなければ読み取り専
// 用で、渡せば画面からの操作をその tasklog で書く。認証は無いので、届く
// 相手を待ち受けるアドレスで絞る。-addr unix:PATH は unix socket で待ち
// 受ける。
//
//	taskweb [-C DIR] [-addr HOST:PORT|unix:PATH] [-tasklog PATH]
package main

import (
	"flag"
	"log"
	"net/http"

	"github.com/Warashi/brainium-tools/cmd/taskweb/internal/taskweb"
	"github.com/Warashi/brainium-tools/internal/repo"
	"github.com/Warashi/brainium-tools/internal/tasklog"
)

func main() {
	dir := flag.String("C", ".", "brainium のリポジトリ")
	addr := flag.String("addr", "127.0.0.1:8080", "待ち受けるアドレス。unix:PATH なら unix socket")
	writer := flag.String("tasklog", "", "画面からの操作を書く tasklog のパス。空なら読み取り専用")
	flag.Parse()
	root, err := repo.Root(*dir)
	if err != nil {
		log.Fatal(err)
	}
	ln, err := taskweb.Listen(*addr)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("%s の task を %s で出す", root, *addr)
	var write taskweb.Writer
	if *writer != "" {
		write = taskweb.Tasklog(*writer, root)
	}
	log.Fatal(http.Serve(ln, taskweb.Handler(tasklog.Log{Root: root}, write)))
}
