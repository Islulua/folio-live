package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMountsAndHistory(t *testing.T) {
	hub := &library{roots: mounts{}, listeners: map[chan string]bool{}}
	for _, prefix := range []string{"one", "two"} {
		base := t.TempDir()
		l, e := openLibrary(base, prefix, hub, 0)
		if e != nil {
			t.Fatal(e)
		}
		defer l.root.Close()
		hub.roots[prefix] = l
		if e = os.WriteFile(filepath.Join(base, "test.md"), []byte("---\ntitle: Test\nagent: Demo\ntags: [git, quick]\n---\n# Hi"), 0600); e != nil {
			t.Fatal(e)
		}
		l.scan()
	}
	get := func(p string) string {
		w := httptest.NewRecorder()
		hub.ServeHTTP(w, httptest.NewRequest("GET", p, nil))
		return w.Body.String()
	}
	var rows []article
	if json.Unmarshal([]byte(get("/search?q=quick+Demo")), &rows) != nil || len(rows) != 2 || rows[0].Library == rows[1].Library {
		t.Fatal(rows)
	}
	if body := get("/docs/one/test.md"); !strings.Contains(body, "# Hi") || strings.Contains(body, "agent: Demo") {
		t.Fatal("markdown frontmatter")
	}
	if !strings.Contains(get("/docs/bad/test.md"), "404") {
		t.Fatal("bad mount")
	}
	h := &archive{dir: t.TempDir(), keep: 2}
	hub.roots["one"].archive = h
	for _, s := range []string{"a", "b", "c", "c"} {
		if err := h.save(snapshot{"test.md", []byte(s), time.Now().UnixMilli()}); err != nil {
			t.Fatal(err)
		}
	}
	ids := h.versions("test.md")
	if len(ids) != 2 {
		t.Fatal(ids)
	}
	diff := get("/history?path=one/test.md&from=" + ids[1] + "&to=" + ids[0])
	if !strings.Contains(diff, "-b") || !strings.Contains(diff, "+c") {
		t.Fatal(diff)
	}
}
