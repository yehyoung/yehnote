package main

import (
	"embed"
	"html/template"
	"io/fs"
	"net/http"
	"time"
)

//go:embed web/templates/*.html
var templatesFS embed.FS

//go:embed web/static
var staticFS embed.FS

func loadPages() (map[string]*template.Template, error) {
	pages := map[string]*template.Template{}
	names := []string{"login", "register", "pending", "app", "admin", "admin_user_notes", "public_note", "profile", "play"}
	funcs := template.FuncMap{
		"formatTime": func(t time.Time) string { return t.Format("2006-01-02 15:04") },
	}
	for _, name := range names {
		t := template.New("").Funcs(funcs)
		t, err := t.ParseFS(templatesFS,
			"web/templates/_layout.html",
			"web/templates/"+name+".html",
		)
		if err != nil {
			return nil, err
		}
		pages[name] = t
	}
	return pages, nil
}

func staticHandler() (http.Handler, error) {
	sub, err := fs.Sub(staticFS, "web/static")
	if err != nil {
		return nil, err
	}
	return http.StripPrefix("/static/", http.FileServer(http.FS(sub))), nil
}
