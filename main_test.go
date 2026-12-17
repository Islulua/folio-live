package main

import (
	"github.com/rjeczalik/notify"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLibrary(t *testing.T) {
	base, _ := filepath.EvalSymlinks(t.TempDir())
	root, e := os.OpenRoot(base)
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	write := func(n, s string) {
		if e := os.WriteFile(filepath.Join(base, n), []byte(s), 0644); e != nil {
			t.Fatal(e)
		}
	}
	write("one.html", "<title>中文</title><svg><title>diagram</title></svg><meta name=description content=hello><script>noise</script><p>test</p>")
	write(".draft.html", "secret")
	write("asset.css", "body{}")
	l := &library{root: root, pages: map[string]*article{}, listeners: map[chan string]bool{}}
	l.scan()
	if len(l.pages) != 1 || l.pages["one.html"].Summary != "hello" {
		t.Fatal(l.pages)
	}
	get := func(p string) string {
		r := httptest.NewRecorder()
		l.ServeHTTP(r, httptest.NewRequest("GET", p, nil))
		return r.Body.String()
	}
	if !strings.Contains(get("/search?q=TEST"), "中文") || get("/search?q=noise") != "[]\n" {
		t.Fatal("search")
	}
	if !strings.Contains(get("/docs/one.html"), "postMessage") || get("/docs/asset.css") != "body{}" {
		t.Fatal("serve")
	}
	for _, p := range []string{"/docs/.draft.html", "/docs/%2e%2e/one.html"} {
		if !strings.Contains(get(p), "404") {
			t.Fatal(p)
		}
	}
	events := make(chan notify.EventInfo, 100)
	if err := notify.Watch(filepath.Join(base, "..."), events, changes...); err != nil {
		t.Fatal(err)
	}
	defer notify.Stop(events)
	ch := make(chan string, 10)
	l.listeners[ch] = true
	go l.watch(base, events, 60*time.Millisecond)
	for _, v := range []string{"first", "second", "last"} {
		write(".tmp", v)
		if err := os.Rename(filepath.Join(base, ".tmp"), filepath.Join(base, "one.html")); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case n := <-ch:
		if n != "one.html" || !strings.Contains(get("/search?q=last"), n) {
			t.Fatal("replacement")
		}
	case <-time.After(4 * time.Second):
		t.Fatal("watch timeout")
	}
	if e := os.Remove(filepath.Join(base, "one.html")); e != nil {
		t.Fatal(e)
	}
	select {
	case <-ch:
		if get("/search") != "[]\n" {
			t.Fatal("delete")
		}
	case <-time.After(4 * time.Second):
		t.Fatal("delete timeout")
	}
}
