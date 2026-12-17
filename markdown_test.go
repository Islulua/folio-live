package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMarkdown(t *testing.T) {
	for _, n := range []string{"a.md", "dir/read.MARKDOWN"} {
		if !report(n) {
			t.Fatal(n)
		}
	}
	data, _ := os.ReadFile("examples/reading.md")
	a := describe("reading.md", data, time.Now())
	if !strings.HasPrefix(a.Title, "写入") || !strings.Contains(a.text, "时间预算") {
		t.Fatal(a.Title)
	}
	var out bytes.Buffer
	data = append(data, []byte("\n\n$<script>bad()</script>$\n\n<script>bad()</script>\n\n![pic](img/a.png)\n")...)
	if err := renderMarkdown(&out, data); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"<table>", "checkbox", "<del>", "language-python", "language-mermaid", "class=\"formula\"", "src=\"img/a.png\"", "href=\"./example.html\""} {
		if !strings.Contains(out.String(), s) {
			t.Error(s)
		}
	}
	if strings.Contains(out.String(), "<script>bad()") {
		t.Error("unescaped HTML")
	}
}
