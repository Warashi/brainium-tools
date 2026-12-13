// Command taskweb は brainium の task と inbox を、読み取り専用の Web
// ページで出す。リクエストごとにイベントログを読み直し、何も書かない。
//
//	taskweb [-C DIR] [-addr HOST:PORT]
package main

import (
	"cmp"
	"flag"
	"html/template"
	"log"
	"net/http"
	"slices"
	"strings"

	"github.com/Warashi/brainium-tools/internal/repo"
	"github.com/Warashi/brainium-tools/internal/tasklog"
	"github.com/Warashi/brainium-tools/internal/taskorg"
	"github.com/Warashi/brainium-tools/internal/taskpick"
)

// lists は一覧に出す list の順。
var lists = []string{"Next", "Waiting", "Someday", "inbox"}

func main() {
	dir := flag.String("C", ".", "brainium のリポジトリ")
	addr := flag.String("addr", "127.0.0.1:8080", "待ち受けるアドレス")
	flag.Parse()
	root, err := repo.Root(*dir)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("%s の task を http://%s で出す", root, *addr)
	log.Fatal(http.ListenAndServe(*addr, handler(tasklog.Log{Root: root})))
}

type row struct {
	ID, State, Priority, Title string
	Tags                       []string
}

type section struct {
	List string
	Rows []row
}

type detail struct {
	ID, Title string
	Fields    [][2]string
	Body      string
}

func handler(l tasklog.Log) http.Handler {
	mux := http.NewServeMux()
	load := func(w http.ResponseWriter) map[string]*tasklog.Task {
		events, err := l.ReadAll()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return nil
		}
		return tasklog.Fold(events)
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		tasks := load(w)
		if tasks == nil {
			return
		}
		var sections []section
		for _, list := range lists {
			s := section{List: list}
			for _, t := range taskpick.In(tasks, list) {
				f := t.Fields
				s.Rows = append(s.Rows, row{ID: t.ID, State: f["state"], Priority: f["priority"], Title: f["title"], Tags: taskorg.Tags(t)})
			}
			sections = append(sections, s)
		}
		render(w, indexPage, sections)
	})
	mux.HandleFunc("GET /task/{id}", func(w http.ResponseWriter, r *http.Request) {
		tasks := load(w)
		if tasks == nil {
			return
		}
		t, ok := tasks[r.PathValue("id")]
		if !ok || strings.HasPrefix(t.ID, tasklog.ReservedPrefix) {
			http.NotFound(w, r)
			return
		}
		d := detail{ID: t.ID, Title: t.Fields["title"], Body: t.Fields["body"]}
		for k, v := range t.Fields {
			if k != "body" && k != "title" && k != "logbook" {
				d.Fields = append(d.Fields, [2]string{k, v})
			}
		}
		slices.SortFunc(d.Fields, func(a, b [2]string) int { return cmp.Compare(a[0], b[0]) })
		render(w, taskPage, d)
	})
	return mux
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
<style>body{font-family:sans-serif;max-width:48rem;margin:auto;padding:0 1rem}
li{margin:.3rem 0}.state{font-weight:bold}.tag{color:#666;font-size:.85em}
pre{white-space:pre-wrap}</style></head><body>`

var indexPage = template.Must(template.New("index").Parse(head + `
{{range .}}<h2>{{.List}} ({{len .Rows}})</h2><ul>
{{range .Rows}}<li>{{if .State}}<span class="state">{{.State}}</span> {{end}}{{if .Priority}}[#{{.Priority}}] {{end}}<a href="/task/{{.ID}}">{{.Title}}</a>{{range .Tags}} <span class="tag">:{{.}}:</span>{{end}}</li>
{{end}}</ul>{{end}}</body></html>`))

var taskPage = template.Must(template.New("task").Parse(head + `
<p><a href="/">一覧</a></p><h1>{{.Title}}</h1>
<table>{{range .Fields}}<tr><th>{{index . 0}}</th><td>{{index . 1}}</td></tr>{{end}}<tr><th>id</th><td>{{.ID}}</td></tr></table>
<pre>{{.Body}}</pre></body></html>`))
