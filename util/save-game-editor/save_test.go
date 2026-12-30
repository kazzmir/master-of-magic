package main

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
)

func dosFixture(t *testing.T) []byte {
	t.Helper()
	f, err := os.Open("../../game/magic/load/files/save1.gam.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	data, err := io.ReadAll(g)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func testSave(t *testing.T) *save {
	t.Helper()
	s, err := loadSave(dosFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestLoadAndNames(t *testing.T) {
	data := dosFixture(t)
	s, err := loadSave(data)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(s.data, data) || s.players < 1 || s.cities < 1 || s.units < 1 {
		t.Fatal("bad DOS fixture round trip")
	}
	a := s.wizard(0) + 1
	if err := s.setName(a, 20, "Éric"); err != nil {
		t.Fatal(err)
	}
	if s.name(a, 20) != "Éric" || s.data[a] != 144 || !bytes.Equal(s.data[a+5:], data[a+5:]) {
		t.Fatal("name encoding or padding changed")
	}
	if err := s.setName(a, 20, "🧙"); err == nil {
		t.Fatal("unsupported name accepted")
	}
	if _, err := loadSave(data[:len(data)-1]); err == nil {
		t.Fatal("truncated save accepted")
	}
	binary.LittleEndian.PutUint16(data[2528:], 101)
	if _, err := loadSave(data); err == nil {
		t.Fatal("invalid city count accepted")
	}
}

func TestEditMyrrorTile(t *testing.T) {
	s := testSave(t)
	var p point
	found := false
	for i := range area {
		p = point{1, i % width, i / width}
		old := s.tile(p)
		if old.ID != 0xa3 && paintable(old.ID) && old.Flags&0x18 == 0 {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("missing paintable fixture tile")
	}
	before := s.clone()
	old := s.tile(p)
	if err := s.setTile(p, 0xa3, 9, old.Flags&0x20 == 0); err != nil {
		t.Fatal(err)
	}
	if got := s.tile(p); got != (tile{0xa3, 9, old.Flags ^ 0x20}) {
		t.Fatalf("tile after editing: %+v", got)
	}
	i := p.index()
	changed := map[int]bool{9880 + 2*i: true, 9881 + 2*i: true, 79188 + i: true, 117688 + i: true}
	for mode, cost := range []int{4, 4, 2, 4, 4, 255} {
		a := 88788 + (6+mode)*2400 + i%2400
		if s.u8(a) != cost {
			t.Fatalf("mode %d got %d, want %d", mode, s.u8(a), cost)
		}
		changed[a] = true
	}
	for i, b := range s.data {
		if b != before.data[i] && !changed[i] {
			t.Fatalf("unexpected change at %d", i)
		}
	}
	if err := s.setTile(p, 0, 9, false); err == nil {
		t.Fatal("land changed to ocean")
	}
}

func TestCityFields(t *testing.T) {
	s := testSave(t)
	a := s.city(0)
	copy(s.data[a+19:], []byte{5, 19, 15})
	if err := s.setPopulation(0, 9, 30, 15); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(s.data[a+19:a+22], []byte{3, 9, 9}) || s.i16(a+24) != 30 {
		t.Fatal("population dependencies not updated")
	}
	if err := s.setPopulation(0, 0, 0, 0); err == nil {
		t.Fatal("converted a city to an outpost")
	}
	const granary = 29
	s.put8(a+31+granary, -1)
	s.put8(a+30, 5)
	s.put8(a+97, 8)
	s.put16(a+28, granary)
	s.put16(a+94, 5)
	var states [36]int
	for id := range states {
		states[id] = s.i8(a + 31 + id)
	}
	states[granary] = 1
	if err := s.setBuildings(0, states); err != nil {
		t.Fatal(err)
	}
	if s.u8(a+30) != 6 || s.u8(a+97) != 9 || s.i16(a+28) != 1 || s.i16(a+94) != 0 {
		t.Fatal("building dependencies not updated")
	}
	states[granary] = -1
	if err := s.setBuildings(0, states); err != nil {
		t.Fatal(err)
	}
	if s.u8(a+30) != 5 || s.u8(a+97) != 8 {
		t.Fatal("building removal dependencies not updated")
	}
}

func TestRelocateStackAndFindHero(t *testing.T) {
	s := testSave(t)
	s.cities, s.units = 0, 11
	for i := range s.units {
		a := s.unit(i)
		clear(s.data[a : a+32])
		s.put8(a, 2)
		if i < 2 {
			s.put8(a, 1)
		}
		copy(s.data[a+9:], []byte{1, 2, 3})
	}
	for _, x := range []int{1, 2, 3} {
		s.put16(9880+2*x, 0xac)
	}
	s.put16(9880+2*4, 0)
	if err := s.moveStack(0, point{0, 2, 0}); err == nil {
		t.Fatal("oversized merge accepted")
	}
	s.put8(s.unit(2)+3, 1)
	if err := s.moveStack(0, point{0, 2, 0}); err == nil {
		t.Fatal("enemy merge accepted")
	}
	if err := s.moveStack(0, point{0, 4, 0}); err == nil {
		t.Fatal("land-to-ocean relocation accepted")
	}
	if err := s.moveStack(0, point{0, 3, 0}); err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		a := s.unit(i)
		if s.position(a) != (point{0, 3, 0}) || !bytes.Equal(s.data[a+9:a+12], []byte{0, 0, 0}) {
			t.Fatal("wrong stack location or orders")
		}
	}
	a, w := s.unit(0), s.wizard(0)
	copy(s.data[a+3:], []byte{0, 4, 0, 1})
	s.put16(w+146, -1)
	if _, ok := s.hero(0); ok {
		t.Fatal("accepted invalid roster link")
	}
	s.put16(w+146, 0)
	if h, ok := s.hero(0); !ok || h.Roster != w+146 || h.Stats != 0 {
		t.Fatal("wrong hero roster or stats")
	}
	s.put32(a+24, 0x01000000)
	s.put8(w+0x65, 1)
	s.put8(w+0x482+0x11, 0)
	if err := s.setExperience(0, 200); err != nil {
		t.Fatal(err)
	}
	if s.i16(a+14) != 200 || s.u32(a+24) != 0 || s.i8(a+12) != 5 {
		t.Fatal("experience dependencies not updated")
	}
}

func TestEditorHost(t *testing.T) {
	app := newEditor("127.0.0.1:8080")
	for _, tc := range []struct {
		host string
		want int
	}{
		{"127.0.0.1:8080", http.StatusOK},
		{"localhost:8080", http.StatusOK},
		{"LOCALHOST:8080", http.StatusOK},
		{"localhost:8081", http.StatusForbidden},
		{"example.test:8080", http.StatusForbidden},
	} {
		t.Run(tc.host, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "http://"+tc.host+"/", nil)
			w := httptest.NewRecorder()
			app.ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d", w.Code, tc.want)
			}
		})
	}
}

func TestTileSelectionRendersOnlyThePanel(t *testing.T) {
	app := newEditor("127.0.0.1:8080")
	app.current = testSave(t)
	app.downloaded = app.current
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "http://"+app.host+path, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s: %d", path, w.Code)
		}
		return w
	}
	world := get("/?tab=map&plane=0&x=8&y=10")
	if body := world.Body.String(); !strings.Contains(body, `name="tile-details"`) || !strings.Contains(body, `href="/tile?plane=`) || !strings.Contains(body, `target="tile-details"`) {
		t.Fatal("map links do not target the tile details frame")
	}
	body := get("/?tab=map&plane=1").Body.String()
	if !strings.Contains(body, `name="plane" value="0"`) ||
		!strings.Contains(body, `name="plane" value="1" aria-current="true"`) ||
		strings.Contains(body, "Show plane") || strings.Contains(body, `<select name="plane">`) {
		t.Fatal("plane selection should use direct buttons and highlight the current plane")
	}
	if asset := get("/shift-hover.js"); !strings.HasPrefix(asset.Header().Get("Content-Type"), "text/javascript") {
		t.Fatal("Shift-hover input handler is not served as JavaScript")
	}
	if !strings.Contains(world.Body.String(), `class="tile-outline" transform="translate(96 120)"`) {
		t.Fatal("map outline is not on the initial tile")
	}
	for _, tc := range []struct{ url, title, returnURL, transform string }{
		{"/tile?plane=0&x=8&y=10", "Arcanus · (8, 10)", "/?plane=0&amp;tab=map&amp;x=8&amp;y=10", "translate(96 120)"},
		{"/tile?plane=1&x=32&y=27", "Myrror · (32, 27)", "/?plane=1&amp;tab=map&amp;x=32&amp;y=27", "translate(384 324)"},
	} {
		panel := get(tc.url)
		body := panel.Body.String()
		if strings.Contains(body, `class="masthead"`) || strings.Contains(body, `class="world"`) {
			t.Fatal("tile response included the full editor")
		}
		if !strings.Contains(body, tc.title) || !strings.Contains(body, tc.returnURL) || !strings.Contains(body, `target="_top"`) ||
			!strings.Contains(body, `data-tile-transform="`+tc.transform+`"`) {
			t.Fatal("tile response did not render the selected tile and its form")
		}
		if !strings.Contains(panel.Header().Get("Content-Security-Policy"), "frame-ancestors 'self'") {
			t.Fatal("tile response cannot be embedded in the editor")
		}
	}
}

func TestWizardRecordFilters(t *testing.T) {
	s := testSave(t)
	s.players, s.cities, s.units = 3, 3, 4
	for i, owner := range []int{0, 1, 5} {
		a := s.city(i)
		clear(s.data[a : a+114])
		s.put8(a+18, owner)
	}
	for i, owner := range []int{0, 0, 1, 5} {
		a := s.unit(i)
		clear(s.data[a : a+32])
		s.put8(a, owner) // Put each owner's units at a different X coordinate.
		s.put8(a+3, owner)
		s.put8(a+5, 35)
		s.put8(a+6, -1)
	}
	for i, owner := range map[int]int{1: 0, 2: 1} {
		a := s.unit(i)
		s.put8(a+5, i)
		s.put8(a+6, 0)
		s.put16(s.wizard(owner)+118, i)
	}
	app := newEditor("127.0.0.1:8080")
	app.current, app.downloaded = s, s
	for _, tc := range []struct {
		tab                   string
		human, rival, neutral int
	}{
		{"cities", 0, 1, 2},
		{"armies", 0, 2, 3},
		{"heroes", 1, 2, -1},
	} {
		t.Run(tc.tab, func(t *testing.T) {
			check := func(query string, owner, record int) page {
				t.Helper()
				u, err := url.Parse("/?tab=" + tc.tab + query)
				if err != nil {
					t.Fatal(err)
				}
				p := makePage(s, parseSelection(u.Query(), point{}), false)
				if !p.Selection.HasOwner || p.Selection.Owner != owner || p.Selection.Index != record {
					t.Fatalf("%s: got selection %+v, want owner %d / record %d", query, p.Selection, owner, record)
				}
				if record < 0 {
					if len(p.Records) != 0 || len(p.Forms) != 0 || p.Hint == "" {
						t.Fatal("empty filter should display a message and no records or forms")
					}
				} else if len(p.Records) != 1 || !p.Records[0].Current || !strings.Contains(p.Records[0].URL, "owner="+strconv.Itoa(owner)) {
					t.Fatalf("expected only the selected wizard's record: %+v", p.Records)
				}
				return p
			}
			check("", 0, tc.human)
			check("&owner=1&i="+strconv.Itoa(tc.human), 1, tc.rival)
			check("&i="+strconv.Itoa(tc.rival), 1, tc.rival)
			check("&owner=2", 2, -1)
			if tc.neutral >= 0 {
				check("&owner=5", 5, tc.neutral)
			}
			if tc.tab == "armies" {
				check("&owner=0&i=1", 0, 1) // Keep a non-lead unit selected.
			}
			w := httptest.NewRecorder()
			app.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "http://"+app.host+"/?tab="+tc.tab+"&owner=1", nil))
			if body := w.Body.String(); w.Code != http.StatusOK ||
				!strings.Contains(body, `name="owner" value="1" aria-current="true"`) ||
				!strings.Contains(body, `aria-label="Matching records"`) ||
				strings.Contains(body, "Show City") || strings.Contains(body, "Show Stack") || strings.Contains(body, "Show Hero") {
				t.Fatal("expected owner buttons and direct links in place of the unfiltered picker")
			}
		})
	}
}

func TestSpellCatalogMatchesDOSOrder(t *testing.T) {
	data, err := os.ReadFile("../../test/combat-run/spelldat.lbx")
	if err != nil {
		t.Fatal(err)
	}
	entry := int(binary.LittleEndian.Uint32(data[8:]))
	count := int(binary.LittleEndian.Uint16(data[entry:]))
	size := int(binary.LittleEndian.Uint16(data[entry+2:]))
	if count != len(spellNames)+1 || size != 36 {
		t.Fatalf("unexpected SPELLDAT entry count/size: %d/%d", count, size)
	}
	for index, label := range spellNames {
		a := entry + 4 + (index+1)*size
		name, _, _ := bytes.Cut(data[a:a+19], []byte{0})
		if string(name) != label || int(data[a+23]) != index/spellsPerRealm {
			t.Fatalf("spell ID %d: name or realm does not match SPELLDAT", index+1)
		}
	}
}

func TestSpellLibraryForm(t *testing.T) {
	s := testSave(t)
	wizard := s.players - 1
	a := s.wizard(wizard)
	clear(s.data[a+wizardSpellLibrary : a+wizardSpellLibrary+240])
	s.put8(a+wizardSpellLibrary, spellKnown) // Earth to Mud
	s.put8(a+wizardSpellLibrary+1, 3)        // Resist Elements, option under research
	s.put8(a+wizardSpellLibrary+2, 3)        // Wall of Stone, another candidate
	s.put8(a+wizardSpellLibrary+3, spellKnowable)
	s.put8(a+wizardSpellLibrary+239, 0x7e) // Unused slot must stay unchanged.
	clear(s.data[a+wizardResearchSlots : a+wizardResearchSlots+2*researchSlots])
	s.put16(a+wizardResearchSlots, 2)
	s.put16(a+wizardResearchSlots+2, 3)
	s.put16(a+wizardResearchTarget, 2)
	s.put16(a+wizardResearchLeft, 42)

	form := spellForm(s, wizard)
	original := s.clone()
	values := make(url.Values)
	count := 0
	for _, group := range form.Groups {
		for _, spell := range group.Fields {
			count++
			if spell.Kind != "check" {
				t.Fatal("expected spell checkboxes")
			}
			if spell.Number == 1 {
				values.Set(spell.Name, "1")
			}
		}
	}
	if count != 214 || len(values) != 1 || values.Get("spell-1") != "1" {
		t.Fatalf("expected a checkbox for all 214 spells and the known spell checked, got %d fields and %v", count, values)
	}
	if err := form.applyTo(s, values); err != nil || !bytes.Equal(s.data, original.data) {
		t.Fatal("submitting unchanged spells altered the save", err)
	}
	values.Del("spell-1")
	values.Set("spell-2", "1")
	values.Set("spell-214", "1")
	if err := form.applyTo(s, values); err != nil {
		t.Fatal(err)
	}
	if got := s.data[a+wizardSpellLibrary : a+wizardSpellLibrary+4]; !bytes.Equal(got, []byte{spellKnowable, spellKnown, 3, spellKnowable}) {
		t.Fatalf("wrong spell states: %v", got)
	}
	if !s.knowsSpell(wizard, 213) || s.u8(a+wizardSpellLibrary+239) != 0x7e {
		t.Fatal("last real spell or unused library slots changed incorrectly")
	}
	if s.u16(a+wizardResearchSlots) != 3 || s.u16(a+wizardResearchSlots+2) != 0 || s.u16(a+wizardResearchTarget) != 0 || s.u16(a+wizardResearchLeft) != 0 {
		t.Fatal("newly learned spell was not removed from the current research and the candidates")
	}
	if !bytes.Equal(s.data[:a], original.data[:a]) || !bytes.Equal(s.data[a+1224:], original.data[a+1224:]) {
		t.Fatal("edited bytes outside the selected wizard")
	}
}

func TestWizardButtons(t *testing.T) {
	app := newEditor("127.0.0.1:8080")
	s := testSave(t)
	s.players = 2
	s.put16(oGame, s.players)
	if err := s.setName(s.wizard(0)+1, 20, "Merlin"); err != nil {
		t.Fatal(err)
	}
	s.put16(s.wizard(0)+0x356, 100)
	s.put16(s.wizard(1)+0x356, 200)
	app.current, app.downloaded = s, s

	for _, tc := range []struct{ index, gold string }{{"0", "100"}, {"1", "200"}} {
		r := httptest.NewRequest(http.MethodGet, "http://"+app.host+"/?tab=wizards&i="+tc.index, nil)
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		body := w.Body.String()
		if w.Code != http.StatusOK || !strings.Contains(body, `name="gold" value="`+tc.gold+`"`) {
			t.Fatalf("wizard %s properties not rendered (status %d)", tc.index, w.Code)
		}
		if strings.Count(body, `<button type="submit" name="i"`) != 2 ||
			!strings.Contains(body, `name="i" value="`+tc.index+`" aria-current="true"`) ||
			!strings.Contains(body, `>Merlin (Human)</button>`) || strings.Count(body, " (Human)</button>") != 1 ||
			strings.Contains(body, `<select name="i">`) || strings.Contains(body, "Show Wizard") {
			t.Fatalf("wizard %s selection buttons not rendered correctly", tc.index)
		}
	}
}

func TestEditorHTTP(t *testing.T) {
	app := newEditor("127.0.0.1:8080")
	do := func(method, path, kind string, body io.Reader) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "http://"+app.host+path, body)
		r.Header.Set("Content-Type", kind)
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		return w
	}
	post := func(action, returnTo string, fields url.Values) *httptest.ResponseRecorder {
		if fields == nil {
			fields = make(url.Values)
		}
		fields.Set("action", action)
		fields.Set("return", returnTo)
		fields.Set("token", app.token)
		fields.Set("version", strconv.FormatUint(app.version, 10))
		return do(http.MethodPost, "/", "application/x-www-form-urlencoded", strings.NewReader(fields.Encode()))
	}
	fixture := dosFixture(t)
	var upload bytes.Buffer
	form := multipart.NewWriter(&upload)
	for k, v := range map[string]string{"token": app.token, "version": "0", "action": "open"} {
		if err := form.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	file, err := form.CreateFormFile("savefile", "SAVE1.GAM")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(fixture); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	if w := do(http.MethodPost, "/", form.FormDataContentType(), &upload); w.Code != http.StatusSeeOther {
		t.Fatalf("open: %d %s", w.Code, w.Body)
	}
	for _, tab := range sections {
		w := do(http.MethodGet, "/?tab="+tab.ID, "", nil)
		body := strings.Replace(w.Body.String(), `<script src="/shift-hover.js" defer></script>`, "", 1)
		if w.Code != http.StatusOK || strings.Contains(body, "<script") {
			t.Fatalf("render %s: %d", tab.ID, w.Code)
		}
		if tab.ID == "map" && (!strings.Contains(w.Body.String(), "<svg class=\"world\"") || strings.Contains(w.Body.String(), "ZgotmplZ")) {
			t.Fatal("map did not render safely")
		}
	}
	w := post("download", "/", nil)
	if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), fixture) || !strings.Contains(w.Header().Get("Content-Disposition"), "SAVE1-edited.GAM") {
		t.Fatal("untouched download differs from the DOS save")
	}

	wizard := makePage(app.current, selection{Tab: "wizards"}, false).Forms[0]
	values := make(url.Values)
	for _, group := range wizard.Groups {
		for _, f := range group.Fields {
			switch f.Kind {
			case "text":
				values.Set(f.Name, f.Text)
			case "check":
				if f.Number != 0 {
					values.Set(f.Name, "1")
				}
			default:
				values.Set(f.Name, strconv.Itoa(f.Number))
			}
		}
	}
	values.Set("gold", "10001")
	if w = post("wizard", "/?tab=wizards&i=0", values); w.Code != http.StatusSeeOther {
		t.Fatalf("edit: %d %s", w.Code, w.Body)
	}
	w = post("download", "/", nil)
	if w.Code != http.StatusOK || w.Body.Len() != saveSize || binary.LittleEndian.Uint16(w.Body.Bytes()[2536+0x356:]) != 10001 {
		t.Fatal("edited data not downloaded")
	}
	if w = post("undo", "/", nil); w.Code != http.StatusSeeOther || !bytes.Equal(app.current.data, fixture) {
		t.Fatal("undo did not restore the original")
	}
	if w = post("redo", "/", nil); w.Code != http.StatusSeeOther || app.current.i16(2536+0x356) != 10001 {
		t.Fatal("redo did not restore the edit")
	}
	if w := do(http.MethodPost, "/", "application/x-www-form-urlencoded", strings.NewReader("action=undo")); w.Code != http.StatusForbidden {
		t.Fatal("missing form token accepted")
	}
}
