package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"fmt"
	"html"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	pass "github.com/gohugoio/hugo-goldmark-extensions/passthrough"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

//go:embed reader/dist/*.gz reader/NOTICE.txt
var assets embed.FS

//go:embed reader/template.html
var layout string

func markdown(n string) bool {
	switch strings.ToLower(path.Ext(n)) {
	case ".md", ".markdown":
		return true
	}
	return false
}

// The passthrough parser preserves delimiters. Never emit the original raw
// renderer's unescaped user input, even for syntactically invalid math.
type mathRenderer struct{}

func (mathRenderer) RegisterFuncs(r renderer.NodeRendererFuncRegisterer) {
	fn := func(w util.BufWriter, src []byte, n ast.Node, in bool) (ast.WalkStatus, error) {
		if !in {
			return ast.WalkContinue, nil
		}
		var data []byte
		switch t := n.(type) {
		case *pass.PassthroughInline:
			data = t.Segment.Value(src)
		case *pass.PassthroughBlock:
			data = t.Lines().Value(src)
		}
		fmt.Fprintf(w, "<span class=\"formula\">%s</span>", html.EscapeString(string(data)))
		return ast.WalkSkipChildren, nil
	}
	r.Register(pass.KindPassthroughInline, fn)
	r.Register(pass.KindPassthroughBlock, fn)
}

var md = goldmark.New(goldmark.WithExtensions(extension.GFM, pass.New(pass.Config{
	InlineDelimiters: []pass.Delimiters{{Open: "$", Close: "$"}, {Open: "\\(", Close: "\\)"}},
	BlockDelimiters:  []pass.Delimiters{{Open: "$$", Close: "$$"}, {Open: "\\[", Close: "\\]"}},
})), goldmark.WithRendererOptions(renderer.WithNodeRenderers(util.Prioritized(mathRenderer{}, 1))))

func describe(n string, data []byte, mod time.Time) *article {
	a := &article{Path: n, Modified: mod.UnixMilli(), sum: sha256.Sum256(data)}
	doc := md.Parser().Parse(text.NewReader(data))
	ast.Walk(doc, func(node ast.Node, in bool) (ast.WalkStatus, error) {
		if !in {
			return ast.WalkContinue, nil
		}
		switch t := node.(type) {
		case *ast.Heading:
			if t.Level == 1 && a.Title == "" {
				a.Title = string(t.Text(data))
			}
		case *ast.Paragraph:
			if a.Summary == "" {
				s := []rune(string(t.Text(data)))
				if len(s) > 130 {
					s = append(s[:130], '…')
				}
				a.Summary = string(s)
			}
		}
		if a.Title != "" && a.Summary != "" {
			return ast.WalkStop, nil
		}
		return ast.WalkContinue, nil
	})
	if a.Title == "" {
		a.Title = path.Base(n)
	}
	a.text = strings.ToLower(n + " " + string(data))
	return a
}

func renderMarkdown(w io.Writer, data []byte) error {
	var b bytes.Buffer
	if err := md.Convert(data, &b); err != nil {
		return err
	}
	before, after, _ := strings.Cut(layout, "<!--BODY-->")
	_, err := fmt.Fprint(w, before, b.String(), strings.Replace(after, "<!--SOURCE-->", html.EscapeString(string(data)), 1), string(live))
	return err
}

func libraryAsset(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/reader/")
	if !allowed(name) || !(strings.HasSuffix(name, ".js") || name == "NOTICE.txt") {
		http.NotFound(w, r)
		return
	}
	if name == "NOTICE.txt" {
		b, _ := assets.ReadFile("reader/NOTICE.txt")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write(b)
		return
	}
	data, err := assets.ReadFile("reader/dist/" + name + ".gz")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/javascript")
	w.Header().Set("Vary", "Accept-Encoding")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Header().Set("Content-Encoding", "gzip")
		w.Write(data)
		return
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		http.Error(w, "Invalid bundle", 500)
		return
	}
	defer gz.Close()
	io.Copy(w, gz)
}
