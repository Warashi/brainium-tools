package taskweb

import (
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"os"

	"github.com/Warashi/brainium-tools/cmd/taskweb/internal/orghtml"
	"github.com/Warashi/brainium-tools/internal/org"
	"github.com/Warashi/brainium-tools/internal/orglint"
)

type filePage struct {
	Title string
	Body  template.HTML
}

// readOrgFiles は root 以下の、orglint が検査するのと同じ org ファイルを
// パスで引けるように読む。
func readOrgFiles(root string) (map[string]string, error) {
	fsys := os.DirFS(root)
	paths, err := orglint.OrgFiles(fsys)
	if err != nil {
		return nil, err
	}
	files := map[string]string{}
	for _, p := range paths {
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return nil, err
		}
		files[p] = string(data)
	}
	return files, nil
}

// fileLinks は org ファイルの :ID: を、ファイルのページか、見出しなら
// そのページの anchor への行き先にする。
func fileLinks(files map[string]string) map[string]string {
	links := map[string]string{}
	for p, source := range files {
		page := filePath(p)
		root := org.Parse(source)
		if d := org.FileProperties(root); d != nil {
			if id := org.PropertyID(d); id != "" {
				links[id] = page
			}
		}
		var walk func(n *org.Node)
		walk = func(n *org.Node) {
			if n.Type == org.TypeHeadline {
				if d := org.HeadlineProperties(n); d != nil {
					if id := org.PropertyID(d); id != "" {
						links[id] = page + "#" + id
					}
				}
			}
			for _, c := range n.Children {
				walk(c)
			}
		}
		walk(root)
	}
	return links
}

func filePath(p string) string {
	return (&url.URL{Path: "/file/" + p}).EscapedPath()
}

func fileHandler(files map[string]string, resolve func(string) (string, bool)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p := r.PathValue("path")
		source, ok := files[p]
		if !ok {
			http.NotFound(w, r)
			return
		}
		title := org.FileTitle(org.Parse(source))
		if title == "" {
			title = p
		}
		render(w, filePageTemplate, filePage{Title: title, Body: orghtml.Render(source, resolve)})
	}
}

var filePageTemplate = template.Must(template.New("file").Parse(head + `
<p><a href="/">一覧</a></p><h1>{{.Title}}</h1>
<div class="body">{{.Body}}</div></body></html>`))
