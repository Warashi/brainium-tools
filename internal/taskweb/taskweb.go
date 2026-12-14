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

	"github.com/Warashi/brainium-tools/internal/orghtml"
	"github.com/Warashi/brainium-tools/internal/tasklog"
	"github.com/Warashi/brainium-tools/internal/taskorg"
	"github.com/Warashi/brainium-tools/internal/taskpick"
)

// lists は一覧に出す list の順。
var lists = []string{"Next", "Waiting", "Someday", "inbox"}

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
	Body      template.HTML
}

// Handler は l の task の一覧と 1 件ずつのページと、予定のページを出す。
func Handler(l tasklog.Log) http.Handler {
	return handler(l, time.Now)
}

func handler(l tasklog.Log, now func() time.Time) http.Handler {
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
	mux.HandleFunc("GET /agenda", agendaHandler(load, now))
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
		render(w, taskPage, d)
	})
	return mux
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
<style>body{font-family:sans-serif;max-width:48rem;margin:auto;padding:0 1rem}
li{margin:.3rem 0}.state{font-weight:bold}.tag{color:#666;font-size:.85em}
pre{white-space:pre-wrap}.note{color:#a50}
code{background:#f3f3f3}td{vertical-align:top}.body table td{border:1px solid #ccc;padding:0 .3rem}</style></head><body>`

var indexPage = template.Must(template.New("index").Parse(head + `
<p><a href="/agenda">予定</a></p>
{{range .}}<h2>{{.List}} ({{len .Rows}})</h2><ul>
{{range .Rows}}<li>{{if .State}}<span class="state">{{.State}}</span> {{end}}{{if .Priority}}[#{{.Priority}}] {{end}}<a href="/task/{{.ID}}">{{.Title}}</a>{{range .Tags}} <span class="tag">:{{.}}:</span>{{end}}</li>
{{end}}</ul>{{end}}</body></html>`))

var taskPage = template.Must(template.New("task").Parse(head + `
<p><a href="/">一覧</a></p><h1>{{.Title}}</h1>
<table>{{range .Fields}}<tr><th>{{index . 0}}</th><td>{{index . 1}}</td></tr>{{end}}<tr><th>id</th><td>{{.ID}}</td></tr></table>
<div class="body">{{.Body}}</div></body></html>`))
