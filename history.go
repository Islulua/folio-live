package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/pmezard/go-difflib/difflib"
	"golang.org/x/net/html"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type snapshot struct {
	path     string
	data     []byte
	modified int64
}
type archive struct {
	dir   string
	keep  int
	queue chan snapshot
}

func newArchive(dir string, keep int) *archive {
	h := &archive{dir, keep, make(chan snapshot, 16)}
	go func() {
		for s := range h.queue {
			if e := h.save(s); e != nil {
				log.Print(e)
			}
		}
	}()
	return h
}
func (h *archive) folder(n string) string {
	return filepath.Join(h.dir, fmt.Sprintf("%x", sha256.Sum256([]byte(n))))
}
func (h *archive) versions(n string) []string {
	entries, _ := os.ReadDir(h.folder(n))
	vs := []string{}
	for _, e := range entries {
		if e.Type().IsRegular() && strings.HasSuffix(e.Name(), ".gz") {
			vs = append(vs, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(vs)))
	return vs
}
func (h *archive) save(s snapshot) error {
	d := h.folder(s.path)
	if err := os.MkdirAll(d, 0700); err != nil {
		return err
	}
	vs := h.versions(s.path)
	hash := fmt.Sprintf("-%x.gz", sha256.Sum256(s.data))
	if len(vs) > 0 && strings.HasSuffix(vs[0], hash) {
		return nil
	}
	f, e := os.CreateTemp(d, ".tmp")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	z := gzip.NewWriter(f)
	_, err := z.Write(s.data)
	if e = z.Close(); err == nil {
		err = e
	}
	if e = f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	name := fmt.Sprintf("%019d-%d%s", time.Now().UnixNano(), s.modified, hash)
	if e = os.Rename(f.Name(), filepath.Join(d, name)); e != nil {
		return e
	}
	for i := h.keep - 1; i < len(vs); i++ {
		os.Remove(filepath.Join(d, vs[i]))
	}
	return nil
}
func (h *archive) read(n, id string) (string, error) {
	f, e := os.Open(filepath.Join(h.folder(n), id))
	if e != nil {
		return "", e
	}
	defer f.Close()
	z, e := gzip.NewReader(f)
	if e != nil {
		return "", e
	}
	defer z.Close()
	b, e := io.ReadAll(io.LimitReader(z, 2<<20))
	if e != nil {
		return "", e
	}
	if markdown(n) {
		return string(b), nil
	}
	t := html.NewTokenizer(bytes.NewReader(b))
	var out strings.Builder
	for {
		switch t.Next() {
		case html.ErrorToken:
			return out.String(), nil
		case html.StartTagToken:
			tag, _ := t.TagName()
			if string(tag) == "script" || string(tag) == "style" {
				t.Next()
			}
		case html.TextToken:
			if s := strings.TrimSpace(string(t.Text())); s != "" {
				out.WriteString(s)
				out.WriteByte('\n')
			}
		}
	}
}
func (l *library) history(w http.ResponseWriter, r *http.Request, n string) {
	h := l.archive
	l.RLock()
	a := l.pages[n]
	l.RUnlock()
	w.Header().Set("Content-Type", "application/json")
	if h == nil || a == nil {
		io.WriteString(w, "[]")
		return
	}
	ids := h.versions(n)
	q := r.URL.Query()
	if q.Get("to") == "" {
		json.NewEncoder(w).Encode(ids)
		return
	}
	get := func(k string) (string, error) {
		for _, id := range ids {
			if id == q.Get(k) {
				return h.read(n, id)
			}
		}
		return "", os.ErrNotExist
	}
	b, e := get("to")
	if e != nil {
		http.NotFound(w, r)
		return
	}
	if q.Get("from") != "" {
		old, e := get("from")
		if e != nil {
			http.NotFound(w, r)
			return
		}
		if len(b)+len(old) > 512*1024 || strings.Count(b+old, "\n") > 6000 {
			http.Error(w, "版本过大，请在本地使用 git diff", 413)
			return
		}
		b, e = difflib.GetUnifiedDiffString(difflib.UnifiedDiff{A: difflib.SplitLines(old), B: difflib.SplitLines(b), FromFile: "旧版", ToFile: "新版", Context: 3})
		if e != nil {
			http.Error(w, "diff error", 500)
			return
		}
	}
	json.NewEncoder(w).Encode(b)
}
