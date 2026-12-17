package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"go.yaml.in/yaml/v3"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type meta struct {
	Project, Agent, Type, Status, Topic, Category string
	Tags                                          []string
	Runs                                          []point
}
type point struct {
	ID, Parent, Check, Change, Decision string
	Time                                *float64
}

func (a *article) field(k, v string) {
	switch strings.TrimPrefix(strings.ToLower(k), "folio:") {
	case "project":
		a.Project = v
	case "agent":
		a.Agent = v
	case "type":
		a.Type = v
	case "status":
		a.Status = v
	case "category":
		a.Category = v
	case "topic":
		a.Topic = v
	case "tags", "keywords":
		for _, t := range strings.Split(v, ",") {
			if s := strings.TrimSpace(t); s != "" {
				a.Tags = append(a.Tags, s)
			}
		}
	case "runs":
		var p []point
		if len(v) < 1<<20 && json.Unmarshal([]byte(v), &p) == nil {
			a.Runs = p
		}
	}
}
func front(data []byte) (map[string]any, []byte) {
	if !bytes.HasPrefix(data, []byte("---")) {
		return nil, data
	}
	lines := bytes.SplitN(data, []byte("\n"), 2)
	if len(lines) < 2 || strings.TrimSpace(string(lines[0])) != "---" {
		return nil, data
	}
	body := lines[1]
	for off := 0; off < len(body) && off < 65536; {
		end := bytes.IndexByte(body[off:], '\n')
		if end < 0 {
			break
		}
		if strings.TrimSpace(string(body[off:off+end])) == "---" {
			var m map[string]any
			if yaml.Unmarshal(body[:off], &m) == nil {
				return m, body[off+end+1:]
			}
			break
		}
		off += end + 1
	}
	return nil, data
}
func describeMD(n string, data []byte, mod time.Time) *article {
	fields, body := front(data)
	a := describe(n, body, mod)
	a.sum = sha256.Sum256(data)
	for k, v := range fields {
		if list, ok := v.([]any); ok && k == "tags" {
			for _, s := range list {
				a.field(k, fmt.Sprint(s))
			}
			continue
		}
		s, ok := v.(string)
		if !ok {
			continue
		}
		switch k {
		case "title":
			a.Title = s
		case "description", "summary":
			a.Summary = s
		default:
			a.field(k, s)
		}
	}
	return a
}

// Keep rendered Markdown bounded independently of the document count.
var rendered = struct {
	sync.Mutex
	items map[[32]byte][]byte
	order [][32]byte
	size  int
}{items: make(map[[32]byte][]byte)}

func cachedMD(data []byte) ([]byte, error) {
	key := sha256.Sum256(data)
	c := &rendered
	c.Lock()
	v := c.items[key]
	c.Unlock()
	if v != nil {
		return v, nil
	}
	_, body := front(data)
	var buf bytes.Buffer
	if err := renderMarkdown(&buf, body); err != nil {
		return nil, err
	}
	v = buf.Bytes()
	if len(v) <= 4<<20 {
		c.Lock()
		defer c.Unlock()
		if c.items[key] == nil {
			for c.size+len(v) > 32<<20 {
				first := c.order[0]
				c.order = c.order[1:]
				c.size -= len(c.items[first])
				delete(c.items, first)
			}
			c.items[key] = v
			c.size += len(v)
			c.order = append(c.order, key)
		}
	}
	return v, nil
}

type mounts map[string]*library

func (m mounts) resolve(name string) (*library, string) {
	if l := m[""]; l != nil {
		return l, name
	}
	k, n, _ := strings.Cut(name, "/")
	return m[k], n
}
func (m mounts) search(w http.ResponseWriter, r *http.Request) {
	terms := strings.Fields(strings.ToLower(r.URL.Query().Get("q")))
	rows := []*article{}
	for _, l := range m {
		l.RLock()
		items := make([]*article, 0, len(l.pages))
		for _, a := range l.pages {
			items = append(items, a)
		}
		l.RUnlock()
	outer:
		for _, a := range items {
			for _, t := range terms {
				if !strings.Contains(a.text, t) {
					continue outer
				}
			}
			rows = append(rows, a)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Modified == rows[j].Modified {
			return rows[i].Path < rows[j].Path
		}
		return rows[i].Modified > rows[j].Modified
	})
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(rows)
}
func openLibrary(base, prefix string, hub *library, keep int) (*library, error) {
	if strings.HasPrefix(base, "~/") {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, base[2:])
	}
	real, e := filepath.EvalSymlinks(base)
	if e != nil {
		return nil, e
	}
	real, e = filepath.Abs(real)
	if e != nil {
		return nil, e
	}
	dir, e := os.OpenRoot(real)
	if e != nil {
		return nil, e
	}
	l := &library{base: real, root: dir, prefix: prefix, hub: hub, pages: map[string]*article{}}
	if keep > 0 {
		cache, err := os.UserCacheDir()
		if err != nil {
			return nil, err
		}
		l.archive = newArchive(filepath.Join(cache, "folio-live", fmt.Sprintf("%x", sha256.Sum256([]byte(real)))), keep)
	}
	return l, nil
}
