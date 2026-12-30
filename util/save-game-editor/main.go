package main

import (
	"bytes"
	"crypto/rand"
	"embed"
	"flag"
	"fmt"
	"html/template"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed index.html style.css shift-hover.js
var assets embed.FS

var layout = template.Must(template.New("index.html").Funcs(template.FuncMap{
	"add": func(a, b int) int { return a + b }, "min": func(a, b int) int { return min(a, b) }, "max": func(a, b int) int { return max(a, b) },
}).ParseFS(assets, "index.html"))

const historyLimit = 32

type editor struct {
	mu                    sync.Mutex
	host, token, filename string
	current, downloaded   *save
	history, redo         []*save
	version               uint64
	notice                string
}

type screen struct {
	page
	Sections                                 []section
	Token, Filename, Notice, Error, ReturnTo string
	Version                                  uint64
	Loaded, Changed, Undo, Redo              bool
	Turn, Players, Cities, Units             int
}

func newEditor(host string) *editor {
	return &editor{host: host, token: rand.Text()}
}

func main() {
	port := flag.Int("port", 8080, "localhost HTTP port (0 chooses a free port)")
	flag.Parse()
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		log.Fatal(err)
	}
	defer ln.Close()
	app := newEditor(ln.Addr().String())
	fmt.Printf("Open http://%s/ in your browser. Press Ctrl+C to stop.\n", app.host)
	server := &http.Server{Handler: app, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second}
	log.Fatal(server.Serve(ln))
}

func parseSelection(q url.Values, fallback point) selection {
	n := func(key string, def int) int {
		if v, err := strconv.Atoi(q.Get(key)); err == nil {
			return v
		}
		return def
	}
	owner, err := strconv.Atoi(q.Get("owner"))
	return selection{
		Tab:      q.Get("tab"),
		Index:    n("i", -1),
		Tile:     point{n("plane", fallback.Plane), n("x", fallback.X), n("y", fallback.Y)},
		Owner:    owner,
		HasOwner: err == nil,
	}
}

func safeReturn(s *save, raw string) selection {
	// Keep all post-edit navigation inside the editor.
	u, err := url.ParseRequestURI(raw)
	fallback := firstPoint(s)
	if err != nil || u.Path != "/" {
		return selection{Tab: "map", Tile: fallback}
	}
	return parseSelection(u.Query(), fallback)
}

func (e *editor) show(w http.ResponseWriter, sel selection, code int, failure string) {
	e.render(w, sel, code, failure, false)
}

func (e *editor) render(w http.ResponseWriter, sel selection, code int, failure string, tilePanel bool) {
	s := screen{Sections: sections, Token: e.token, Version: e.version, Filename: e.filename, Notice: e.notice, Error: failure}
	if e.current != nil {
		cur := e.current
		s.page = makePage(cur, sel, !tilePanel)
		s.Loaded, s.Changed = true, !bytes.Equal(cur.data, e.downloaded.data)
		s.Undo, s.Redo = len(e.history) > 0, len(e.redo) > 0
		s.Turn, s.Players, s.Cities, s.Units = cur.turn, cur.players, cur.cities, cur.units
		s.ReturnTo = pageURL(s.Selection)
	}
	// Render before writing response headers so template failures remain proper errors.
	var out bytes.Buffer
	name := "index.html"
	if tilePanel {
		name = "tile-panel"
	}
	if err := layout.ExecuteTemplate(&out, name, s); err != nil {
		log.Printf("render: %v", err)
		http.Error(w, "Could not render the editor", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_, _ = out.WriteTo(w)
}

func (e *editor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_, port, _ := net.SplitHostPort(e.host)
	// Accept the conventional localhost alias without accepting arbitrary
	// domains that happen to resolve to the loopback listener.
	if r.Host != e.host && !strings.EqualFold(r.Host, net.JoinHostPort("localhost", port)) {
		http.Error(w, "Open the localhost address printed by the editor", http.StatusForbidden)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	const policy = "default-src 'none'; style-src 'self'; form-action 'self'; base-uri 'none'; "
	w.Header().Set("Content-Security-Policy", policy+"script-src 'self'; frame-src 'self'; frame-ancestors 'none'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method == http.MethodGet {
		assetType := map[string]string{"/style.css": "text/css", "/shift-hover.js": "text/javascript"}[r.URL.Path]
		if assetType != "" {
			data, _ := assets.ReadFile(strings.TrimPrefix(r.URL.Path, "/"))
			w.Header().Set("Content-Type", assetType+"; charset=utf-8")
			_, _ = w.Write(data)
			return
		}
	}
	if r.URL.Path != "/" && r.URL.Path != "/tile" {
		http.NotFound(w, r)
		return
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	if r.URL.Path == "/tile" {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Security-Policy", policy+"frame-ancestors 'self'")
		var fallback point
		if e.current != nil {
			fallback = firstPoint(e.current)
		}
		sel := parseSelection(r.URL.Query(), fallback)
		sel.Tab = "map"
		e.render(w, sel, http.StatusOK, "", true)
		return
	}
	switch r.Method {
	case http.MethodGet:
		var fallback point
		if e.current != nil {
			fallback = firstPoint(e.current)
		}
		e.show(w, parseSelection(r.URL.Query(), fallback), http.StatusOK, "")
	case http.MethodPost:
		e.post(w, r)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func (e *editor) post(w http.ResponseWriter, r *http.Request) {
	// The upload form is the only multipart form. Other edits use small URL-encoded bodies.
	multipart := strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data")
	limit := int64(32 << 10)
	if multipart {
		limit = saveSize + (16 << 10)
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	var err error
	if multipart {
		err = r.ParseMultipartForm(limit)
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
	} else {
		err = r.ParseForm()
	}
	if err != nil {
		http.Error(w, "Could not read the form; choose an uncompressed 123,300-byte DOS save", http.StatusBadRequest)
		return
	}
	data := r.PostForm
	if data.Get("token") != e.token {
		http.Error(w, "Invalid editor form token", http.StatusForbidden)
		return
	}
	action := data.Get("action")
	sel := selection{Tab: "map"}
	if e.current != nil {
		sel = safeReturn(e.current, data.Get("return"))
	}
	fail := func(err error) { e.show(w, sel, http.StatusBadRequest, err.Error()) }
	if data.Get("version") != strconv.FormatUint(e.version, 10) {
		e.show(w, sel, http.StatusConflict, "This page is out of date. Review the current save and try again.")
		return
	}
	if action == "open" {
		if e.current != nil && !bytes.Equal(e.current.data, e.downloaded.data) && data.Get("replace") != "1" {
			fail(fmt.Errorf("confirm that you want to discard the current save’s undownloaded changes"))
			return
		}
		if !multipart {
			fail(fmt.Errorf("choose a DOS save file"))
			return
		}
		file, header, err := r.FormFile("savefile")
		if err != nil {
			fail(fmt.Errorf("choose a DOS save file"))
			return
		}
		defer file.Close()
		if header.Size != saveSize {
			fail(fmt.Errorf("expected an uncompressed 123,300-byte DOS .GAM file; got %d bytes", header.Size))
			return
		}
		content, err := io.ReadAll(io.LimitReader(file, saveSize+1))
		if err != nil {
			fail(fmt.Errorf("could not read the save"))
			return
		}
		next, err := loadSave(content)
		if err != nil {
			fail(err)
			return
		}
		e.current, e.downloaded = next, next
		e.filename = path.Base(strings.ReplaceAll(header.Filename, "\\", "/"))
		e.history, e.redo = nil, nil
		e.version++
		e.notice = "Original save opened."
		http.Redirect(w, r, pageURL(selection{Tab: "map", Tile: firstPoint(next)}), http.StatusSeeOther)
		return
	}
	if e.current == nil {
		fail(fmt.Errorf("open a save first"))
		return
	}
	switch action {
	case "download":
		name := e.filename
		if strings.EqualFold(path.Ext(name), ".gam") {
			name = strings.TrimSuffix(name, path.Ext(name))
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name + "-edited.GAM"}))
		w.Header().Set("Content-Length", strconv.Itoa(saveSize))
		if _, err := w.Write(e.current.data); err == nil {
			e.downloaded = e.current
		}
		return
	case "undo":
		if n := len(e.history); n > 0 {
			e.redo = append(e.redo, e.current)
			e.current, e.history = e.history[n-1], e.history[:n-1]
			e.version++
			e.notice = "Edit undone."
		}
	case "redo":
		if n := len(e.redo); n > 0 {
			e.history = append(e.history, e.current)
			e.current, e.redo = e.redo[n-1], e.redo[:n-1]
			e.version++
			e.notice = "Edit redone."
		}
	default:
		p := makePage(e.current, sel, false)
		sel = p.Selection
		for _, form := range p.Forms {
			if form.Action != action {
				continue
			}
			next := e.current.clone()
			if err := form.applyTo(next, data); err != nil {
				fail(err)
				return
			}
			e.notice = "No changes to apply."
			if !bytes.Equal(next.data, e.current.data) {
				e.history = append(e.history, e.current)
				if len(e.history) > historyLimit {
					e.history = e.history[1:]
				}
				e.current, e.redo = next, nil
				e.version++
				e.notice = "Changes applied."
			}
			http.Redirect(w, r, pageURL(sel), http.StatusSeeOther)
			return
		}
		fail(fmt.Errorf("unknown editor action"))
		return
	}
	http.Redirect(w, r, pageURL(sel), http.StatusSeeOther)
}
