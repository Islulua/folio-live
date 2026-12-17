package main

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/rjeczalik/notify"
	"golang.org/x/net/html"
)

//go:embed index.html
var home []byte

//go:embed live.js
var live []byte

type article struct {
	Path, Title, Summary string
	Modified             int64
	text                 string
	sum                  [32]byte
}
type library struct {
	root *os.Root
	sync.RWMutex
	pages     map[string]*article
	listeners map[chan string]bool
}

func allowed(name string) bool {
	if !fs.ValidPath(name) {
		return false
	}
	for _, s := range strings.Split(name, "/") {
		if strings.HasPrefix(s, ".") {
			return false
		}
	}
	return true
}

func report(name string) bool {
	ext := strings.ToLower(path.Ext(name))
	return allowed(name) && (ext == ".html" || ext == ".htm" || markdown(name)) && !strings.Contains("/"+name, "/assets/")
}

func parse(name string, f io.Reader, mod time.Time) *article {
	a := &article{Path: name, Modified: mod.UnixMilli()}
	hash := sha256.New()
	reader := io.TeeReader(f, hash)
	z := html.NewTokenizer(reader)
	var text strings.Builder
	tag := ""
	for {
		t := z.Next()
		if t == html.ErrorToken {
			break
		}
		switch t {
		case html.StartTagToken:
			b, more := z.TagName()
			tag = string(b)
			if tag == "meta" {
				var key, value string
				for more {
					k, v, m := z.TagAttr()
					more = m
					switch string(k) {
					case "name":
						key = string(v)
					case "content":
						value = string(v)
					}
				}
				if strings.EqualFold(key, "description") {
					a.Summary = value
				}
			}
		case html.EndTagToken:
			tag = ""
		case html.TextToken:
			if tag == "script" || tag == "style" {
				continue
			}
			s := strings.TrimSpace(string(z.Text()))
			if tag == "title" && a.Title == "" {
				a.Title = s
			}
			if s != "" {
				text.WriteString(s)
				text.WriteByte(' ')
			}
		}
	}
	io.Copy(io.Discard, reader)
	copy(a.sum[:], hash.Sum(nil))
	if a.Title == "" {
		a.Title = name
	}
	a.text = strings.ToLower(name + " " + a.Summary + " " + text.String())
	return a
}

func (l *library) refresh(name string) {
	if !report(name) {
		return
	}
	var next *article
	f, e := l.root.Open(name)
	if e == nil {
		defer f.Close()
		info, e := f.Stat()
		if e != nil || !info.Mode().IsRegular() {
			return
		}
		if markdown(name) {
			data, err := io.ReadAll(f)
			if err != nil {
				return
			}
			next = describe(name, data, info.ModTime())
		} else {
			next = parse(name, f, info.ModTime())
		}
	} else if !os.IsNotExist(e) {
		return
	}
	l.Lock()
	defer l.Unlock()
	prev := l.pages[name]
	if next == nil && prev == nil || next != nil && prev != nil && next.sum == prev.sum {
		return
	}
	if next == nil {
		delete(l.pages, name)
	} else {
		l.pages[name] = next
	}
	for c := range l.listeners {
		select {
		case c <- name:
		default:
			select {
			case <-c:
			default:
			}
			c <- "*"
		}
	}
}

func (l *library) scan() { l.subtree(".") }

func (l *library) subtree(prefix string) {
	stale := map[string]bool{}
	l.RLock()
	for k := range l.pages {
		if prefix == "." || strings.HasPrefix(k, prefix+"/") {
			stale[k] = true
		}
	}
	l.RUnlock()
	fs.WalkDir(l.root.FS(), prefix, func(n string, d fs.DirEntry, e error) error {
		if e != nil {
			log.Print(e)
			return nil
		}
		if d.IsDir() && n != "." && !allowed(n) {
			return fs.SkipDir
		}
		if d.Type().IsRegular() && report(n) {
			delete(stale, n)
			l.refresh(n)
		}
		return nil
	})
	for k := range stale {
		l.refresh(k)
	}
}

func (l *library) watch(base string, events chan notify.EventInfo, delay time.Duration) {
	due := map[string]time.Time{}
	limit := map[string]time.Time{}
	timer := time.NewTimer(time.Hour)
	for {
		select {
		case e := <-events:
			n, err := filepath.Rel(base, e.Path())
			if err != nil || !allowed(n) {
				continue
			}
			if !report(n) {
				if st, err := l.root.Stat(n); err == nil {
					if !st.IsDir() {
						continue
					}
				} else {
					found := false
					l.RLock()
					for k := range l.pages {
						if strings.HasPrefix(k, n+"/") {
							found = true
							break
						}
					}
					l.RUnlock()
					if !found {
						continue
					}
				}
				n += "/"
			} else if ignoreCreate(e) {
				continue
			}
			now := time.Now()
			if _, ok := limit[n]; !ok {
				limit[n] = now.Add(300 * time.Millisecond)
			}
			due[n] = now.Add(delay)
			if due[n].After(limit[n]) {
				due[n] = limit[n]
			}
		case now := <-timer.C:
			for n, t := range due {
				if !t.After(now) {
					delete(due, n)
					delete(limit, n)
					if strings.HasSuffix(n, "/") {
						l.subtree(strings.TrimSuffix(n, "/"))
					} else {
						l.refresh(n)
					}
				}
			}
		}
		var soon time.Time
		for _, t := range due {
			if soon.IsZero() || t.Before(soon) {
				soon = t
			}
		}
		if !soon.IsZero() {
			timer.Reset(time.Until(soon))
		}
	}
}

func (l *library) events(w http.ResponseWriter, r *http.Request) {
	c := make(chan string, 32)
	l.Lock()
	l.listeners[c] = true
	l.Unlock()
	defer func() { l.Lock(); delete(l.listeners, c); l.Unlock() }()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	fmt.Fprint(w, "event: ready\ndata: ok\n\n")
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		if http.NewResponseController(w).Flush() != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case n := <-c:
			b, _ := json.Marshal(n)
			fmt.Fprintf(w, "data: %s\n\n", b)
		case <-ticker.C:
			fmt.Fprint(w, ": keepalive\n\n")
		}
	}
}

func (l *library) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if r.Method != "GET" && r.Method != "HEAD" {
		http.Error(w, "Read only", 405)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/reader/") {
		libraryAsset(w, r)
		return
	}
	switch r.URL.Path {
	case "/":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(home)
	case "/events":
		l.events(w, r)
	case "/search":
		terms := strings.Fields(strings.ToLower(r.URL.Query().Get("q")))
		rows := []*article{}
		l.RLock()
	outer:
		for _, a := range l.pages {
			for _, term := range terms {
				if !strings.Contains(a.text, term) {
					continue outer
				}
			}
			rows = append(rows, a)
		}
		l.RUnlock()
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].Modified == rows[j].Modified {
				return rows[i].Path < rows[j].Path
			}
			return rows[i].Modified > rows[j].Modified
		})
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(rows)
	default:
		n, ok := strings.CutPrefix(r.URL.Path, "/docs/")
		if !ok || !allowed(n) {
			http.NotFound(w, r)
			return
		}
		st, e := l.root.Stat(n)
		if e != nil || !st.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		f, e := l.root.Open(n)
		if e != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		w.Header().Set("Content-Security-Policy", "sandbox allow-scripts")
		if markdown(n) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Security-Policy", "sandbox allow-scripts; default-src 'none'; script-src 'self' 'unsafe-inline'; style-src 'unsafe-inline'; img-src 'self' data:; font-src data:")
			if r.Method == "GET" {
				data, err := io.ReadAll(f)
				if err != nil {
					http.Error(w, "Unable to read", 500)
					return
				}
				if err = renderMarkdown(w, data); err != nil {
					log.Print(err)
				}
			}
		} else if report(n) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			if r.Method == "GET" {
				io.Copy(w, f)
				w.Write(live)
			}
		} else {
			http.ServeContent(w, r, n, time.Time{}, f)
		}
	}
}

func main() {
	root := flag.String("root", os.Getenv("HTML_DOCS_ROOT"), "document directory")
	addr := flag.String("listen", "127.0.0.1:8080", "address:port")
	delay := flag.Duration("debounce", 60*time.Millisecond, "30ms to 100ms")
	flag.Parse()
	if *delay < 30*time.Millisecond || *delay > 100*time.Millisecond {
		log.Fatal("invalid debounce")
	}
	if *root == "" {
		home, e := os.UserHomeDir()
		if e != nil {
			log.Fatal(e)
		}
		*root = filepath.Join(home, "html-docs")
	}
	base, e := filepath.EvalSymlinks(*root)
	if e != nil {
		log.Fatal(e)
	}
	base, e = filepath.Abs(base)
	if e != nil {
		log.Fatal(e)
	}
	dir, e := os.OpenRoot(base)
	if e != nil {
		log.Fatal(e)
	}
	l := &library{root: dir, pages: map[string]*article{}, listeners: map[chan string]bool{}}
	events := make(chan notify.EventInfo, 8192)
	if e = notify.Watch(filepath.Join(base, "..."), events, changes...); e != nil {
		log.Fatal(e)
	}
	defer notify.Stop(events)
	l.scan()
	go l.watch(base, events, *delay)
	log.Printf("Serving %s on http://%s", base, *addr)
	log.Fatal((&http.Server{Addr: *addr, Handler: l, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 90 * time.Second}).ListenAndServe())
}
