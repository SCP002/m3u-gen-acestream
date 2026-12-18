package m3u

import (
	"testing"
	"text/template"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTemplateUsesContentID(t *testing.T) {
	tests := map[string]struct {
		source string
		want   bool
	}{
		"field":                 {source: "http://example/?content_id={{.ContentID}}", want: true},
		"field with spaces":     {source: "{{ .ContentID }}", want: true},
		"inside if":             {source: "{{if .ContentID}}{{.ContentID}}{{end}}", want: true},
		"inside with":           {source: "{{with .}}{{.ContentID}}{{end}}", want: true},
		"as function argument":  {source: `{{printf "%s" .ContentID}}`, want: true},
		"through root variable": {source: "{{$entry := .}}{{$entry.ContentID}}", want: true},
		"through index":         {source: `{{index . "ContentID"}}`, want: true},
		"inside named template": {
			source: `{{define "entry"}}{{.ContentID}}{{end}}{{template "entry" .}}`,
			want:   true,
		},
		"only infohash":            {source: "http://example/?infohash={{.Infohash}}", want: false},
		"literal text without use": {source: "literal .ContentID text", want: false},
		"template comment":         {source: "{{/* .ContentID */}}{{.Infohash}}", want: false},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			templ, err := template.New("").Parse(test.source)
			require.NoError(t, err)
			assert.Equal(t, test.want, templateUsesContentID(templ))
		})
	}
}
