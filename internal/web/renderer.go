package web

import (
	"html/template"
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

// Renderer wires html/template into Gin with a base layout + per-page content templates.
// Each page sits in templates/<group>/<name>.html and is rendered inside templates/layouts/base.html.
type Renderer struct {
	root      string
	templates map[string]*template.Template
}

func NewRenderer(root string) (*Renderer, error) {
	r := &Renderer{root: root, templates: map[string]*template.Template{}}
	if err := r.load(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *Renderer) load() error {
	base := filepath.Join(r.root, "layouts", "base.html")
	partials, _ := filepath.Glob(filepath.Join(r.root, "partials", "*.html"))

	return filepath.WalkDir(r.root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !strings.HasSuffix(path, ".html") {
			return nil
		}
		rel, _ := filepath.Rel(r.root, path)
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, "layouts/") || strings.HasPrefix(rel, "partials/") {
			return nil
		}
		files := append([]string{base}, partials...)
		files = append(files, path)
		t, perr := template.New("base.html").Funcs(funcs()).ParseFiles(files...)
		if perr != nil {
			return perr
		}
		r.templates[rel] = t
		return nil
	})
}

func funcs() template.FuncMap {
	return template.FuncMap{
		"truncate": func(s string, n int) string {
			if len(s) <= n {
				return s
			}
			return s[:n] + "…"
		},
		"shortTime": func(layout, value string) string { return value },
	}
}

// Render writes a full page response. `name` is the path relative to templates/, e.g. "dashboard/index.html".
func (r *Renderer) Render(c *gin.Context, name string, data gin.H) {
	t, ok := r.templates[name]
	if !ok {
		c.String(http.StatusInternalServerError, "template not found: "+name)
		return
	}
	if data == nil {
		data = gin.H{}
	}
	// Inject common values pulled from gin context.
	if u, exists := c.Get("currentUser"); exists {
		data["CurrentUser"] = u
	}
	if s, exists := c.Get("currentSchool"); exists {
		data["CurrentSchool"] = s
	}
	if flash, exists := c.Get("flash"); exists {
		data["Flash"] = flash
	}
	data["Path"] = c.Request.URL.Path
	c.Status(http.StatusOK)
	c.Header("Content-Type", "text/html; charset=utf-8")
	if err := t.ExecuteTemplate(c.Writer, "base.html", data); err != nil {
		c.String(http.StatusInternalServerError, "render error: "+err.Error())
	}
}

// Partial renders just a template fragment (no base layout) — useful for HTMX swaps.
func (r *Renderer) Partial(c *gin.Context, name string, data gin.H) {
	t, ok := r.templates[name]
	if !ok {
		c.String(http.StatusInternalServerError, "template not found: "+name)
		return
	}
	c.Status(http.StatusOK)
	c.Header("Content-Type", "text/html; charset=utf-8")
	// Render the "content" block (defined in the page template) only.
	if err := t.ExecuteTemplate(c.Writer, "content", data); err != nil {
		c.String(http.StatusInternalServerError, "render error: "+err.Error())
	}
}
