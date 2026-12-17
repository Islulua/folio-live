package main

import (
	"bytes"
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
	meta
	Library              string
	Path, Title, Summary string
	Modified             int64
	text                 string
	sum                  [32]byte
}
type library struct {
	base, prefix string
	initializing bool
	hub          *library
	roots        mounts
	archive      *archive
	root         *os.Root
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
		case html.StartTagToken, html.SelfClosingTagToken:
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
				if strings.HasPrefix(key, "folio:") || key == "keywords" {
					a.field(key, value)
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
	var snap snapshot
	if !l.safe(name) {
		return
	}
	f, e := l.root.Open(name)
	if e == nil {
		defer f.Close()
		info, e := f.Stat()
		if e != nil || !info.Mode().IsRegular() {
			return
		}
		var source io.Reader = f
		if l.archive != nil && info.Size() <= 2<<20 {
			b, err := io.ReadAll(io.LimitReader(f, (2<<20)+1))
			if err != nil || len(b) > 2<<20 {
				return
			}
			snap = snapshot{name, b, info.ModTime().UnixMilli()}
			source = bytes.NewReader(b)
		}
		if markdown(name) {
			data, err := io.ReadAll(source)
			if err != nil {
				return
			}
			next = describeMD(name, data, info.ModTime())
		} else {
			next = parse(name, source, info.ModTime())
		}
	} else if !os.IsNotExist(e) {
		return
	}
	public := name
	if l.prefix != "" {
		public = l.prefix + "/" + name
	}
	if next != nil {
		next.Path = public
		next.Library = l.prefix
		next.text += " " + strings.ToLower(strings.Join([]string{l.prefix, next.Title, next.Summary, next.Project, next.Agent, next.Status, next.Category, next.Type, next.Topic, strings.Join(next.Tags, " ")}, " "))
	}
	l.Lock()
	prev := l.pages[name]
	if next == nil && prev == nil || next != nil && prev != nil && next.sum == prev.sum {
		l.Unlock()
		return
	}
	if next == nil {
		delete(l.pages, name)
	} else {
		l.pages[name] = next
	}
	l.Unlock()
	if snap.path != "" {
		select {
		case l.archive.queue <- snap:
		default:
			if l.initializing {
				l.archive.queue <- snap
			} else {
				log.Printf("Snapshot queue full, skipped %s", name)
			}
		}
	}
	l.send(public)
}
func (l *library) send(public string) {
	target := l.hub
	if target == nil {
		target = l
	}
	target.Lock()
	defer target.Unlock()
	for c := range target.listeners {
		select {
		case c <- public:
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
	var lastWrite time.Time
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
			if writing(e) {
				if report(n) && time.Since(lastWrite) > 100*time.Millisecond {
					lastWrite = time.Now()
					l.send("\x00" + path.Join(l.prefix, n))
				}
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
			if strings.HasPrefix(n, "\x00") {
				fmt.Fprint(w, "event: writing\n")
				n = n[1:]
			}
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
		roots := l.roots
		if roots == nil {
			roots = mounts{"": l}
		}
		roots.search(w, r)
	case "/history":
		n := r.URL.Query().Get("path")
		if l.roots != nil {
			l, n = l.roots.resolve(n)
		}
		if l == nil || !report(n) {
			http.NotFound(w, r)
			return
		}
		l.history(w, r, n)
	default:
		n, ok := strings.CutPrefix(r.URL.Path, "/docs/")
		if !ok || !allowed(n) {
			http.NotFound(w, r)
			return
		}
		if l.roots != nil {
			l, n = l.roots.resolve(n)
		}
		if l == nil || !allowed(n) || !l.safe(n) {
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
				page, err := cachedMD(data)
				if err != nil {
					http.Error(w, "Render failed", 500)
					return
				}
				w.Write(page)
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
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		if err := setup(os.Args[1:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	root := flag.String("root", defaultDocs(), "document directory")
	addr := flag.String("listen", "127.0.0.1:8080", "address:port")
	delay := flag.Duration("debounce", 60*time.Millisecond, "30ms to 100ms")
	keep := flag.Int("history", 20, "snapshots per document, 0 disables")
	dirs := map[string]string{}
	flag.Func("mount", "repeat NAME=PATH for multiple libraries", func(v string) error {
		key, p, ok := strings.Cut(v, "=")
		if !ok || !allowed(key) || strings.Contains(key, "/") || p == "" || dirs[key] != "" {
			return fmt.Errorf("invalid mount %q", v)
		}
		dirs[key] = p
		return nil
	})
	flag.Parse()
	if *keep < 0 {
		log.Fatal("negative history")
	}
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
	if len(dirs) == 0 {
		dirs[""] = *root
	}
	l := &library{roots: mounts{}, listeners: map[chan string]bool{}}
	for prefix, p := range dirs {
		child, err := openLibrary(p, prefix, l, *keep)
		if err != nil {
			log.Fatal(err)
		}
		l.roots[prefix] = child
		events := make(chan notify.EventInfo, 8192)
		if err := notify.Watch(filepath.Join(child.base, "..."), events, changes...); err != nil {
			log.Fatal(err)
		}
		defer notify.Stop(events)
		child.initializing = true
		child.scan()
		child.initializing = false
		go child.watch(child.base, events, *delay)
	}
	log.Printf("Serving %d libraries on http://%s", len(dirs), *addr)
	log.Fatal((&http.Server{Addr: *addr, Handler: l, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 90 * time.Second}).ListenAndServe())
}

// Only serve real paths. In particular, aliases must not expose hidden .git data.
func (l *library) safe(n string) bool {
	for p := n; p != "."; p = path.Dir(p) {
		st, err := l.root.Lstat(p)
		if err != nil && !os.IsNotExist(err) || err == nil && st.Mode()&os.ModeSymlink != 0 {
			return false
		}
	}
	return true
}
