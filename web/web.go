// Package web embarque les templates et les ressources de distribution.
package web

import (
	"bytes"
	"embed"
	"html/template"
	"strings"
)

//go:embed templates/*.html static/* emails/*.html
var files embed.FS

func Templates() (*template.Template, error) {
	return template.New("layout").Funcs(template.FuncMap{
		"statusLabel":   statusLabel,
		"priorityLabel": priorityLabel,
		"roleLabel":     roleLabel,
		"hasPrefix":     strings.HasPrefix,
	}).ParseFS(files, "templates/*.html")
}

func Asset(name string) ([]byte, error) { return files.ReadFile("static/" + name) }

var emailTemplate = template.Must(template.New("emails").Funcs(template.FuncMap{"isLink": func(line string) bool { return strings.HasPrefix(line, "https://") }}).ParseFS(files, "emails/*.html"))

// EmailHTML échappe le corps texte et rend cliquables les liens HTTPS générés.
func EmailHTML(body string) ([]byte, error) {
	var output bytes.Buffer
	err := emailTemplate.ExecuteTemplate(&output, "message.html", strings.Split(strings.TrimSpace(body), "\n"))
	return output.Bytes(), err
}
