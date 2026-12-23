package scaffold

import (
	"bytes"
	"embed"
	"encoding/json"
	"text/template"
)

//go:embed templates/*.md.tmpl
var starters embed.FS

// JSON string literals are valid quoted YAML scalars, even for names like "true".
func quote(value string) (string, error) {
	data, err := json.Marshal(value)
	return string(data), err
}

func (r Request) Render() ([]byte, error) {
	name := r.Kind + ".md.tmpl"
	t, err := template.New(name).Funcs(template.FuncMap{"quote": quote}).ParseFS(starters, "templates/"+name)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, r); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
