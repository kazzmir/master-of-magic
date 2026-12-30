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
	"add": func(left, right int) int { return left + right }, "min": func(left, right int) int { return min(left, right) }, "max": func(left, right int) int { return max(left, right) },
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
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		log.Fatal(err)
	}
	defer listener.Close()
	app := newEditor(listener.Addr().String())
	fmt.Printf("Open http://%s/ in your browser. Press Ctrl+C to stop.\n", app.host)
	server := &http.Server{Handler: app, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second}
	log.Fatal(server.Serve(listener))
}

func parseSelection(query url.Values, fallback point) selection {
	readInt := func(key string, fallbackValue int) int {
		if value, err := strconv.Atoi(query.Get(key)); err == nil {
			return value
		}
		return fallbackValue
	}
	owner, err := strconv.Atoi(query.Get("owner"))
	return selection{
		Tab:      query.Get("tab"),
		Index:    readInt("i", -1),
		Tile:     point{readInt("plane", fallback.Plane), readInt("x", fallback.X), readInt("y", fallback.Y)},
		Owner:    owner,
		HasOwner: err == nil,
	}
}

func safeReturn(game *save, raw string) selection {
	// Keep all post-edit navigation inside the editor.
	target, err := url.ParseRequestURI(raw)
	fallback := firstPoint(game)
	if err != nil || target.Path != "/" {
		return selection{Tab: "map", Tile: fallback}
	}
	return parseSelection(target.Query(), fallback)
}

func (app *editor) show(response http.ResponseWriter, selected selection, code int, failure string) {
	app.render(response, selected, code, failure, false)
}

func (app *editor) render(response http.ResponseWriter, selected selection, code int, failure string, tilePanel bool) {
	model := screen{Sections: sections, Token: app.token, Version: app.version, Filename: app.filename, Notice: app.notice, Error: failure}
	if app.current != nil {
		current := app.current
		model.page = makePage(current, selected, !tilePanel)
		model.Loaded, model.Changed = true, !bytes.Equal(current.data, app.downloaded.data)
		model.Undo, model.Redo = len(app.history) > 0, len(app.redo) > 0
		model.Turn, model.Players, model.Cities, model.Units = current.turn, current.players, current.cities, current.units
		model.ReturnTo = pageURL(model.Selection)
	}
	// Render before writing response headers so template failures remain proper errors.
	var out bytes.Buffer
	name := "index.html"
	if tilePanel {
		name = "tile-panel"
	}
	if err := layout.ExecuteTemplate(&out, name, model); err != nil {
		log.Printf("render: %v", err)
		http.Error(response, "Could not render the editor", http.StatusInternalServerError)
		return
	}
	response.Header().Set("Content-Type", "text/html; charset=utf-8")
	response.WriteHeader(code)
	_, _ = out.WriteTo(response)
}

func (app *editor) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	_, port, _ := net.SplitHostPort(app.host)
	// Accept the conventional localhost alias without accepting arbitrary
	// domains that happen to resolve to the loopback listener.
	if request.Host != app.host && !strings.EqualFold(request.Host, net.JoinHostPort("localhost", port)) {
		http.Error(response, "Open the localhost address printed by the editor", http.StatusForbidden)
		return
	}
	response.Header().Set("Cache-Control", "no-store")
	const policy = "default-src 'none'; style-src 'self'; form-action 'self'; base-uri 'none'; "
	response.Header().Set("Content-Security-Policy", policy+"script-src 'self'; frame-src 'self'; frame-ancestors 'none'")
	response.Header().Set("X-Content-Type-Options", "nosniff")
	if request.Method == http.MethodGet {
		assetType := map[string]string{"/style.css": "text/css", "/shift-hover.js": "text/javascript"}[request.URL.Path]
		if assetType != "" {
			data, _ := assets.ReadFile(strings.TrimPrefix(request.URL.Path, "/"))
			response.Header().Set("Content-Type", assetType+"; charset=utf-8")
			_, _ = response.Write(data)
			return
		}
	}
	if request.URL.Path != "/" && request.URL.Path != "/tile" {
		http.NotFound(response, request)
		return
	}

	app.mu.Lock()
	defer app.mu.Unlock()
	if request.URL.Path == "/tile" {
		if request.Method != http.MethodGet {
			response.Header().Set("Allow", "GET")
			http.Error(response, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		response.Header().Set("Content-Security-Policy", policy+"frame-ancestors 'self'")
		var fallback point
		if app.current != nil {
			fallback = firstPoint(app.current)
		}
		selected := parseSelection(request.URL.Query(), fallback)
		selected.Tab = "map"
		app.render(response, selected, http.StatusOK, "", true)
		return
	}
	switch request.Method {
	case http.MethodGet:
		var fallback point
		if app.current != nil {
			fallback = firstPoint(app.current)
		}
		app.show(response, parseSelection(request.URL.Query(), fallback), http.StatusOK, "")
	case http.MethodPost:
		app.post(response, request)
	default:
		response.Header().Set("Allow", "GET, POST")
		http.Error(response, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func (app *editor) post(response http.ResponseWriter, request *http.Request) {
	// The upload form is the only multipart form. Other edits use small URL-encoded bodies.
	multipart := strings.HasPrefix(request.Header.Get("Content-Type"), "multipart/form-data")
	limit := int64(32 << 10)
	if multipart {
		limit = saveSize + (16 << 10)
	}
	request.Body = http.MaxBytesReader(response, request.Body, limit)
	var err error
	if multipart {
		err = request.ParseMultipartForm(limit)
		if request.MultipartForm != nil {
			defer request.MultipartForm.RemoveAll()
		}
	} else {
		err = request.ParseForm()
	}
	if err != nil {
		http.Error(response, "Could not read the form; choose an uncompressed 123,300-byte DOS save", http.StatusBadRequest)
		return
	}
	data := request.PostForm
	if data.Get("token") != app.token {
		http.Error(response, "Invalid editor form token", http.StatusForbidden)
		return
	}
	action := data.Get("action")
	selected := selection{Tab: "map"}
	if app.current != nil {
		selected = safeReturn(app.current, data.Get("return"))
	}
	fail := func(err error) { app.show(response, selected, http.StatusBadRequest, err.Error()) }
	if data.Get("version") != strconv.FormatUint(app.version, 10) {
		app.show(response, selected, http.StatusConflict, "This page is out of date. Review the current save and try again.")
		return
	}
	if action == "open" {
		if app.current != nil && !bytes.Equal(app.current.data, app.downloaded.data) && data.Get("replace") != "1" {
			fail(fmt.Errorf("confirm that you want to discard the current save’s undownloaded changes"))
			return
		}
		if !multipart {
			fail(fmt.Errorf("choose a DOS save file"))
			return
		}
		file, header, err := request.FormFile("savefile")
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
		app.current, app.downloaded = next, next
		app.filename = path.Base(strings.ReplaceAll(header.Filename, "\\", "/"))
		app.history, app.redo = nil, nil
		app.version++
		app.notice = "Original save opened."
		http.Redirect(response, request, pageURL(selection{Tab: "map", Tile: firstPoint(next)}), http.StatusSeeOther)
		return
	}
	if app.current == nil {
		fail(fmt.Errorf("open a save first"))
		return
	}
	switch action {
	case "download":
		name := app.filename
		if strings.EqualFold(path.Ext(name), ".gam") {
			name = strings.TrimSuffix(name, path.Ext(name))
		}
		response.Header().Set("Content-Type", "application/octet-stream")
		response.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name + "-edited.GAM"}))
		response.Header().Set("Content-Length", strconv.Itoa(saveSize))
		if _, err := response.Write(app.current.data); err == nil {
			app.downloaded = app.current
		}
		return
	case "undo":
		if count := len(app.history); count > 0 {
			app.redo = append(app.redo, app.current)
			app.current, app.history = app.history[count-1], app.history[:count-1]
			app.version++
			app.notice = "Edit undone."
		}
	case "redo":
		if count := len(app.redo); count > 0 {
			app.history = append(app.history, app.current)
			app.current, app.redo = app.redo[count-1], app.redo[:count-1]
			app.version++
			app.notice = "Edit redone."
		}
	default:
		view := makePage(app.current, selected, false)
		selected = view.Selection
		for _, form := range view.Forms {
			if form.Action != action {
				continue
			}
			next := app.current.clone()
			if err := form.applyTo(next, data); err != nil {
				fail(err)
				return
			}
			app.notice = "No changes to apply."
			if !bytes.Equal(next.data, app.current.data) {
				app.history = append(app.history, app.current)
				if len(app.history) > historyLimit {
					app.history = app.history[1:]
				}
				app.current, app.redo = next, nil
				app.version++
				app.notice = "Changes applied."
			}
			http.Redirect(response, request, pageURL(selected), http.StatusSeeOther)
			return
		}
		fail(fmt.Errorf("unknown editor action"))
		return
	}
	http.Redirect(response, request, pageURL(selected), http.StatusSeeOther)
}
