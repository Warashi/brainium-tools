// Package taskweb は brainium の task と inbox と予定を読み取り専用の HTML で出す。
// リクエストごとにイベントログを読み直し、何も書かない。
package taskweb

import (
	"cmp"
	"html/template"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Warashi/brainium-tools/cmd/taskweb/internal/orghtml"
	"github.com/Warashi/brainium-tools/internal/tasklog"
)

type detail struct {
	ID, Title string
	Fields    [][2]string
	Body      template.HTML
	// Actions は画面からできる操作。読み取り専用か、操作できない task
	// なら nil。
	Actions *actions
}

// Handler は l の task の一覧と 1 件ずつのページと、予定のページを出す。
// write が nil なら読み取り専用で、あれば画面からの操作を write で実行
// する。
func Handler(l tasklog.Log, write Writer) http.Handler {
	return handler(l, time.Now, write)
}

func handler(l tasklog.Log, now func() time.Time, write Writer) http.Handler {
	mux := http.NewServeMux()
	load := func(w http.ResponseWriter) map[string]*tasklog.Task {
		events, err := l.ReadAll()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return nil
		}
		return tasklog.Fold(events)
	}
	// loadPages は task と org ファイルと、id をそのページへの行き先にす
	// る関数を返す。読めなければ tasks は nil。
	loadPages := func(w http.ResponseWriter) (map[string]*tasklog.Task, map[string]string, func(string) (string, bool)) {
		tasks := load(w)
		if tasks == nil {
			return nil, nil, nil
		}
		files, err := readOrgFiles(l.Root)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return nil, nil, nil
		}
		return tasks, files, resolver(fileLinks(files), tasks)
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		tasks := load(w)
		if tasks == nil {
			return
		}
		b := buildBoard(tasks, now())
		b.Write = write != nil
		render(w, indexPage, b)
	})
	mux.HandleFunc("GET /agenda", agendaHandler(load, now))
	mux.HandleFunc("GET /topics", topicsHandler(load, now))
	mux.HandleFunc("GET /file/{path...}", func(w http.ResponseWriter, r *http.Request) {
		if tasks, files, resolve := loadPages(w); tasks != nil {
			fileHandler(files, resolve)(w, r)
		}
	})
	mux.HandleFunc("GET /task/{id}", func(w http.ResponseWriter, r *http.Request) {
		tasks, _, resolve := loadPages(w)
		if tasks == nil {
			return
		}
		t, ok := tasks[r.PathValue("id")]
		if !ok || strings.HasPrefix(t.ID, tasklog.ReservedPrefix) {
			http.NotFound(w, r)
			return
		}
		d := detail{ID: t.ID, Title: t.Fields["title"], Body: orghtml.Render(t.Fields["body"], resolve)}
		for k, v := range t.Fields {
			if k != "body" && k != "title" && k != "logbook" {
				d.Fields = append(d.Fields, [2]string{k, v})
			}
		}
		slices.SortFunc(d.Fields, func(a, b [2]string) int { return cmp.Compare(a[0], b[0]) })
		if write != nil {
			d.Actions = newActions(t, now())
		}
		render(w, taskPage, d)
	})
	if write != nil {
		addWrites(mux, load, write)
	}
	// 認証は無く、届くこと自体を資格とみなす。よそのページがブラウザに
	// 書き込みを送らせるのだけ防ぐ。
	return http.NewCrossOriginProtection().Handler(mux)
}

// resolver は id を、org ファイルの :ID: ならそのページへ、task ならそ
// の task のページへの行き先にする。journal へ送った capture は journal
// の見出しも同じ ID を持つので、org ファイルを先に引く。
func resolver(fileLinks map[string]string, tasks map[string]*tasklog.Task) func(string) (string, bool) {
	return func(id string) (string, bool) {
		if href, ok := fileLinks[id]; ok {
			return href, true
		}
		if _, ok := tasks[id]; !ok || strings.HasPrefix(id, tasklog.ReservedPrefix) {
			return "", false
		}
		return "/task/" + id, true
	}
}

func render(w http.ResponseWriter, t *template.Template, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := t.Execute(w, data); err != nil {
		log.Print(err)
	}
}

const head = `<!doctype html><html lang="ja"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>brainium tasks</title>
<style>:root{color-scheme:light dark}
body{font-family:sans-serif;max-width:48rem;margin:auto;padding:0 1rem}
li{margin:.3rem 0}.state{font-weight:bold}.tag{color:light-dark(#666,#aaa);font-size:.85em}
.src{margin:.6rem 0;border-left:3px solid light-dark(#ccd,#556);padding-left:.8rem;overflow-wrap:anywhere}
.src:target{border-color:light-dark(#1555ad,#88bcff)}.src summary{cursor:pointer;font-family:monospace}.src details{margin-top:.5rem;font-size:.85em}
.src>pre{white-space:pre;overflow:auto;padding:.7rem;background:light-dark(#f6f7fa,#20232a)}
.src .kw{color:light-dark(#752098,#dcadff);font-weight:bold}.src .str{color:light-dark(#116235,#90dfa9)}
.src .fn{color:light-dark(#8b4100,#ffc17a)}.src .type{color:light-dark(#00666b,#74dedc)}.src .op{color:light-dark(#9b2455,#ff99bf)}
.src .comment{color:light-dark(#586479,#abb7cb);font-style:italic}.src .value{color:light-dark(#1555ad,#88bcff)}
pre{white-space:pre-wrap}.note{color:light-dark(#a50,#e90)}
code{background:light-dark(#f3f3f3,#333)}td{vertical-align:top}.body table td{border:1px solid light-dark(#ccc,#555);padding:0 .3rem}
li.sel{background:light-dark(#eef,#234)}li>.detail{border-left:3px solid light-dark(#ccc,#555);padding-left:.6rem;margin:.3rem 0}
.actions{margin:.4rem 0}.actions button,.actions select,.actions input{margin-right:.3rem}
#keys th{text-align:left;padding-right:1rem;white-space:nowrap}</style></head><body>`

var taskPage = template.Must(template.New("task").Parse(head + `
<p><a href="/">一覧</a></p><h1>{{.Title}}</h1>
<div class="detail">` + actionsTemplate + `<table>{{range .Fields}}<tr><th>{{index . 0}}</th><td>{{index . 1}}</td></tr>{{end}}<tr><th>id</th><td>{{.ID}}</td></tr></table>
<div class="body">{{.Body}}</div></div></body></html>`))
