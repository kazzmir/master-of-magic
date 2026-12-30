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

func dosFixture(test *testing.T) []byte {
	test.Helper()
	file, err := os.Open("../../game/magic/load/files/save1.gam.gz")
	if err != nil {
		test.Fatal(err)
	}
	defer file.Close()
	reader, err := gzip.NewReader(file)
	if err != nil {
		test.Fatal(err)
	}
	defer reader.Close()
	data, err := io.ReadAll(reader)
	if err != nil {
		test.Fatal(err)
	}
	return data
}

func testSave(test *testing.T) *save {
	test.Helper()
	game, err := loadSave(dosFixture(test))
	if err != nil {
		test.Fatal(err)
	}
	return game
}

func TestLoadAndNames(test *testing.T) {
	data := dosFixture(test)
	game, err := loadSave(data)
	if err != nil {
		test.Fatal(err)
	}
	if !bytes.Equal(game.data, data) || game.players < 1 || game.cities < 1 || game.units < 1 {
		test.Fatal("bad DOS fixture round trip")
	}
	offset := game.wizard(0) + 1
	if err := game.setName(offset, 20, "Éric"); err != nil {
		test.Fatal(err)
	}
	if game.name(offset, 20) != "Éric" || game.data[offset] != 144 || !bytes.Equal(game.data[offset+5:], data[offset+5:]) {
		test.Fatal("name encoding or padding changed")
	}
	if err := game.setName(offset, 20, "🧙"); err == nil {
		test.Fatal("unsupported name accepted")
	}
	if _, err := loadSave(data[:len(data)-1]); err == nil {
		test.Fatal("truncated save accepted")
	}
	binary.LittleEndian.PutUint16(data[2528:], 101)
	if _, err := loadSave(data); err == nil {
		test.Fatal("invalid city count accepted")
	}
}

func TestEditMyrrorTile(test *testing.T) {
	game := testSave(test)
	var position point
	found := false
	for i := range area {
		position = point{1, i % width, i / width}
		old := game.tile(position)
		if old.ID != 0xa3 && paintable(old.ID) && old.Flags&0x18 == 0 {
			found = true
			break
		}
	}
	if !found {
		test.Fatal("missing paintable fixture tile")
	}
	before := game.clone()
	old := game.tile(position)
	if err := game.setTile(position, 0xa3, 9, old.Flags&0x20 == 0); err != nil {
		test.Fatal(err)
	}
	if got := game.tile(position); got != (tile{0xa3, 9, old.Flags ^ 0x20}) {
		test.Fatalf("tile after editing: %+v", got)
	}
	index := position.index()
	changed := map[int]bool{9880 + 2*index: true, 9881 + 2*index: true, 79188 + index: true, 117688 + index: true}
	for mode, cost := range []int{4, 4, 2, 4, 4, 255} {
		offset := 88788 + (6+mode)*2400 + index%2400
		if game.u8(offset) != cost {
			test.Fatalf("mode %d got %d, want %d", mode, game.u8(offset), cost)
		}
		changed[offset] = true
	}
	for i, value := range game.data {
		if value != before.data[i] && !changed[i] {
			test.Fatalf("unexpected change at %d", i)
		}
	}
	if err := game.setTile(position, 0, 9, false); err == nil {
		test.Fatal("land changed to ocean")
	}
}

func TestCityFields(test *testing.T) {
	game := testSave(test)
	offset := game.city(0)
	copy(game.data[offset+19:], []byte{5, 19, 15})
	if err := game.setPopulation(0, 9, 30, 15); err != nil {
		test.Fatal(err)
	}
	if !bytes.Equal(game.data[offset+19:offset+22], []byte{3, 9, 9}) || game.i16(offset+24) != 30 {
		test.Fatal("population dependencies not updated")
	}
	if err := game.setPopulation(0, 0, 0, 0); err == nil {
		test.Fatal("converted a city to an outpost")
	}
	const granary = 29
	game.put8(offset+31+granary, -1)
	game.put8(offset+30, 5)
	game.put8(offset+97, 8)
	game.put16(offset+28, granary)
	game.put16(offset+94, 5)
	var states [36]int
	for id := range states {
		states[id] = game.i8(offset + 31 + id)
	}
	states[granary] = 1
	if err := game.setBuildings(0, states); err != nil {
		test.Fatal(err)
	}
	if game.u8(offset+30) != 6 || game.u8(offset+97) != 9 || game.i16(offset+28) != 1 || game.i16(offset+94) != 0 {
		test.Fatal("building dependencies not updated")
	}
	states[granary] = -1
	if err := game.setBuildings(0, states); err != nil {
		test.Fatal(err)
	}
	if game.u8(offset+30) != 5 || game.u8(offset+97) != 8 {
		test.Fatal("building removal dependencies not updated")
	}
}

func TestRelocateStackAndFindHero(test *testing.T) {
	game := testSave(test)
	game.cities, game.units = 0, 11
	for i := range game.units {
		offset := game.unit(i)
		clear(game.data[offset : offset+32])
		game.put8(offset, 2)
		if i < 2 {
			game.put8(offset, 1)
		}
		copy(game.data[offset+9:], []byte{1, 2, 3})
	}
	for _, x := range []int{1, 2, 3} {
		game.put16(9880+2*x, 0xac)
	}
	game.put16(9880+2*4, 0)
	if err := game.moveStack(0, point{0, 2, 0}); err == nil {
		test.Fatal("oversized merge accepted")
	}
	game.put8(game.unit(2)+3, 1)
	if err := game.moveStack(0, point{0, 2, 0}); err == nil {
		test.Fatal("enemy merge accepted")
	}
	if err := game.moveStack(0, point{0, 4, 0}); err == nil {
		test.Fatal("land-to-ocean relocation accepted")
	}
	if err := game.moveStack(0, point{0, 3, 0}); err != nil {
		test.Fatal(err)
	}
	for i := range 2 {
		offset := game.unit(i)
		if game.position(offset) != (point{0, 3, 0}) || !bytes.Equal(game.data[offset+9:offset+12], []byte{0, 0, 0}) {
			test.Fatal("wrong stack location or orders")
		}
	}
	offset, wizardOffset := game.unit(0), game.wizard(0)
	copy(game.data[offset+3:], []byte{0, 4, 0, 1})
	game.put16(wizardOffset+146, -1)
	if _, ok := game.hero(0); ok {
		test.Fatal("accepted invalid roster link")
	}
	game.put16(wizardOffset+146, 0)
	if hired, ok := game.hero(0); !ok || hired.Roster != wizardOffset+146 || hired.Stats != 0 {
		test.Fatal("wrong hero roster or stats")
	}
	game.put32(offset+24, 0x01000000)
	game.put8(wizardOffset+0x65, 1)
	game.put8(wizardOffset+0x482+0x11, 0)
	if err := game.setExperience(0, 200); err != nil {
		test.Fatal(err)
	}
	if game.i16(offset+14) != 200 || game.u32(offset+24) != 0 || game.i8(offset+12) != 5 {
		test.Fatal("experience dependencies not updated")
	}
}

func TestEditorHost(test *testing.T) {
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
		test.Run(tc.host, func(test *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "http://"+tc.host+"/", nil)
			response := httptest.NewRecorder()
			app.ServeHTTP(response, request)
			if response.Code != tc.want {
				test.Fatalf("status = %d, want %d", response.Code, tc.want)
			}
		})
	}
}

func TestTileSelectionRendersOnlyThePanel(test *testing.T) {
	app := newEditor("127.0.0.1:8080")
	app.current = testSave(test)
	app.downloaded = app.current
	get := func(path string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		app.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "http://"+app.host+path, nil))
		if response.Code != http.StatusOK {
			test.Fatalf("GET %s: %d", path, response.Code)
		}
		return response
	}
	world := get("/?tab=map&plane=0&x=8&y=10")
	if body := world.Body.String(); !strings.Contains(body, `name="tile-details"`) || !strings.Contains(body, `href="/tile?plane=`) || !strings.Contains(body, `target="tile-details"`) {
		test.Fatal("map links do not target the tile details frame")
	}
	body := get("/?tab=map&plane=1").Body.String()
	if !strings.Contains(body, `name="plane" value="0"`) ||
		!strings.Contains(body, `name="plane" value="1" aria-current="true"`) ||
		strings.Contains(body, "Show plane") || strings.Contains(body, `<select name="plane">`) {
		test.Fatal("plane selection should use direct buttons and highlight the current plane")
	}
	if asset := get("/shift-hover.js"); !strings.HasPrefix(asset.Header().Get("Content-Type"), "text/javascript") {
		test.Fatal("Shift-hover input handler is not served as JavaScript")
	}
	if !strings.Contains(world.Body.String(), `class="tile-outline" transform="translate(96 120)"`) {
		test.Fatal("map outline is not on the initial tile")
	}
	for _, tc := range []struct{ url, title, returnURL, transform string }{
		{"/tile?plane=0&x=8&y=10", "Arcanus · (8, 10)", "/?plane=0&amp;tab=map&amp;x=8&amp;y=10", "translate(96 120)"},
		{"/tile?plane=1&x=32&y=27", "Myrror · (32, 27)", "/?plane=1&amp;tab=map&amp;x=32&amp;y=27", "translate(384 324)"},
	} {
		panel := get(tc.url)
		body := panel.Body.String()
		if strings.Contains(body, `class="masthead"`) || strings.Contains(body, `class="world"`) {
			test.Fatal("tile response included the full editor")
		}
		if !strings.Contains(body, tc.title) || !strings.Contains(body, tc.returnURL) || !strings.Contains(body, `target="_top"`) ||
			!strings.Contains(body, `data-tile-transform="`+tc.transform+`"`) {
			test.Fatal("tile response did not render the selected tile and its form")
		}
		if !strings.Contains(panel.Header().Get("Content-Security-Policy"), "frame-ancestors 'self'") {
			test.Fatal("tile response cannot be embedded in the editor")
		}
	}
}

func TestWizardRecordFilters(test *testing.T) {
	game := testSave(test)
	game.players, game.cities, game.units = 3, 3, 4
	for i, owner := range []int{0, 1, 5} {
		offset := game.city(i)
		clear(game.data[offset : offset+114])
		game.put8(offset+18, owner)
	}
	for i, owner := range []int{0, 0, 1, 5} {
		offset := game.unit(i)
		clear(game.data[offset : offset+32])
		game.put8(offset, owner) // Put each owner's units at a different X coordinate.
		game.put8(offset+3, owner)
		game.put8(offset+5, 35)
		game.put8(offset+6, -1)
	}
	for i, owner := range map[int]int{1: 0, 2: 1} {
		offset := game.unit(i)
		game.put8(offset+5, i)
		game.put8(offset+6, 0)
		game.put16(game.wizard(owner)+118, i)
	}
	app := newEditor("127.0.0.1:8080")
	app.current, app.downloaded = game, game
	for _, tc := range []struct {
		tab                   string
		human, rival, neutral int
	}{
		{"cities", 0, 1, 2},
		{"armies", 0, 2, 3},
		{"heroes", 1, 2, -1},
	} {
		test.Run(tc.tab, func(test *testing.T) {
			check := func(query string, owner, record int) page {
				test.Helper()
				target, err := url.Parse("/?tab=" + tc.tab + query)
				if err != nil {
					test.Fatal(err)
				}
				view := makePage(game, parseSelection(target.Query(), point{}), false)
				if !view.Selection.HasOwner || view.Selection.Owner != owner || view.Selection.Index != record {
					test.Fatalf("%s: got selection %+v, want owner %d / record %d", query, view.Selection, owner, record)
				}
				if record < 0 {
					if len(view.Records) != 0 || len(view.Forms) != 0 || view.Hint == "" {
						test.Fatal("empty filter should display a message and no records or forms")
					}
				} else if len(view.Records) != 1 || !view.Records[0].Current || !strings.Contains(view.Records[0].URL, "owner="+strconv.Itoa(owner)) {
					test.Fatalf("expected only the selected wizard's record: %+v", view.Records)
				}
				return view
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
			response := httptest.NewRecorder()
			app.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "http://"+app.host+"/?tab="+tc.tab+"&owner=1", nil))
			if body := response.Body.String(); response.Code != http.StatusOK ||
				!strings.Contains(body, `name="owner" value="1" aria-current="true"`) ||
				!strings.Contains(body, `aria-label="Matching records"`) ||
				strings.Contains(body, "Show City") || strings.Contains(body, "Show Stack") || strings.Contains(body, "Show Hero") {
				test.Fatal("expected owner buttons and direct links in place of the unfiltered picker")
			}
		})
	}
}

func TestSpellCatalogMatchesDOSOrder(test *testing.T) {
	data, err := os.ReadFile("../../test/combat-run/spelldat.lbx")
	if err != nil {
		test.Fatal(err)
	}
	entry := int(binary.LittleEndian.Uint32(data[8:]))
	count := int(binary.LittleEndian.Uint16(data[entry:]))
	size := int(binary.LittleEndian.Uint16(data[entry+2:]))
	if count != len(spellNames)+1 || size != 36 {
		test.Fatalf("unexpected SPELLDAT entry count/size: %d/%d", count, size)
	}
	for index, label := range spellNames {
		offset := entry + 4 + (index+1)*size
		name, _, _ := bytes.Cut(data[offset:offset+19], []byte{0})
		if string(name) != label || int(data[offset+23]) != index/spellsPerRealm {
			test.Fatalf("spell ID %d: name or realm does not match SPELLDAT", index+1)
		}
	}
}

func TestSpellLibraryForm(test *testing.T) {
	game := testSave(test)
	wizard := game.players - 1
	offset := game.wizard(wizard)
	clear(game.data[offset+wizardSpellLibrary : offset+wizardSpellLibrary+240])
	game.put8(offset+wizardSpellLibrary, spellKnown) // Earth to Mud
	game.put8(offset+wizardSpellLibrary+1, 3)        // Resist Elements, option under research
	game.put8(offset+wizardSpellLibrary+2, 3)        // Wall of Stone, another candidate
	game.put8(offset+wizardSpellLibrary+3, spellKnowable)
	game.put8(offset+wizardSpellLibrary+239, 0x7e) // Unused slot must stay unchanged.
	clear(game.data[offset+wizardResearchSlots : offset+wizardResearchSlots+2*researchSlots])
	game.put16(offset+wizardResearchSlots, 2)
	game.put16(offset+wizardResearchSlots+2, 3)
	game.put16(offset+wizardResearchTarget, 2)
	game.put16(offset+wizardResearchLeft, 42)

	form := spellForm(game, wizard)
	original := game.clone()
	values := make(url.Values)
	count := 0
	for _, group := range form.Groups {
		for _, spell := range group.Fields {
			count++
			if spell.Kind != "check" {
				test.Fatal("expected spell checkboxes")
			}
			if spell.Number == 1 {
				values.Set(spell.Name, "1")
			}
		}
	}
	if count != 214 || len(values) != 1 || values.Get("spell-1") != "1" {
		test.Fatalf("expected a checkbox for all 214 spells and the known spell checked, got %d fields and %v", count, values)
	}
	if err := form.applyTo(game, values); err != nil || !bytes.Equal(game.data, original.data) {
		test.Fatal("submitting unchanged spells altered the save", err)
	}
	values.Del("spell-1")
	values.Set("spell-2", "1")
	values.Set("spell-214", "1")
	if err := form.applyTo(game, values); err != nil {
		test.Fatal(err)
	}
	if got := game.data[offset+wizardSpellLibrary : offset+wizardSpellLibrary+4]; !bytes.Equal(got, []byte{spellKnowable, spellKnown, 3, spellKnowable}) {
		test.Fatalf("wrong spell states: %v", got)
	}
	if !game.knowsSpell(wizard, 213) || game.u8(offset+wizardSpellLibrary+239) != 0x7e {
		test.Fatal("last real spell or unused library slots changed incorrectly")
	}
	if game.u16(offset+wizardResearchSlots) != 3 || game.u16(offset+wizardResearchSlots+2) != 0 || game.u16(offset+wizardResearchTarget) != 0 || game.u16(offset+wizardResearchLeft) != 0 {
		test.Fatal("newly learned spell was not removed from the current research and the candidates")
	}
	if !bytes.Equal(game.data[:offset], original.data[:offset]) || !bytes.Equal(game.data[offset+1224:], original.data[offset+1224:]) {
		test.Fatal("edited bytes outside the selected wizard")
	}
}

func TestWizardButtons(test *testing.T) {
	app := newEditor("127.0.0.1:8080")
	game := testSave(test)
	game.players = 2
	game.put16(oGame, game.players)
	if err := game.setName(game.wizard(0)+1, 20, "Merlin"); err != nil {
		test.Fatal(err)
	}
	game.put16(game.wizard(0)+0x356, 100)
	game.put16(game.wizard(1)+0x356, 200)
	app.current, app.downloaded = game, game

	for _, tc := range []struct{ index, gold string }{{"0", "100"}, {"1", "200"}} {
		request := httptest.NewRequest(http.MethodGet, "http://"+app.host+"/?tab=wizards&i="+tc.index, nil)
		response := httptest.NewRecorder()
		app.ServeHTTP(response, request)
		body := response.Body.String()
		if response.Code != http.StatusOK || !strings.Contains(body, `name="gold" value="`+tc.gold+`"`) {
			test.Fatalf("wizard %s properties not rendered (status %d)", tc.index, response.Code)
		}
		if strings.Count(body, `<button type="submit" name="i"`) != 2 ||
			!strings.Contains(body, `name="i" value="`+tc.index+`" aria-current="true"`) ||
			!strings.Contains(body, `>Merlin (Human)</button>`) || strings.Count(body, " (Human)</button>") != 1 ||
			strings.Contains(body, `<select name="i">`) || strings.Contains(body, "Show Wizard") {
			test.Fatalf("wizard %s selection buttons not rendered correctly", tc.index)
		}
	}
}

func TestEditorHTTP(test *testing.T) {
	app := newEditor("127.0.0.1:8080")
	do := func(method, path, kind string, body io.Reader) *httptest.ResponseRecorder {
		test.Helper()
		request := httptest.NewRequest(method, "http://"+app.host+path, body)
		request.Header.Set("Content-Type", kind)
		response := httptest.NewRecorder()
		app.ServeHTTP(response, request)
		return response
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
	fixture := dosFixture(test)
	var upload bytes.Buffer
	form := multipart.NewWriter(&upload)
	for key, value := range map[string]string{"token": app.token, "version": "0", "action": "open"} {
		if err := form.WriteField(key, value); err != nil {
			test.Fatal(err)
		}
	}
	file, err := form.CreateFormFile("savefile", "SAVE1.GAM")
	if err != nil {
		test.Fatal(err)
	}
	if _, err := file.Write(fixture); err != nil {
		test.Fatal(err)
	}
	if err := form.Close(); err != nil {
		test.Fatal(err)
	}
	if response := do(http.MethodPost, "/", form.FormDataContentType(), &upload); response.Code != http.StatusSeeOther {
		test.Fatalf("open: %d %s", response.Code, response.Body)
	}
	for _, tab := range sections {
		response := do(http.MethodGet, "/?tab="+tab.ID, "", nil)
		body := strings.Replace(response.Body.String(), `<script src="/shift-hover.js" defer></script>`, "", 1)
		if response.Code != http.StatusOK || strings.Contains(body, "<script") {
			test.Fatalf("render %s: %d", tab.ID, response.Code)
		}
		if tab.ID == "map" && (!strings.Contains(response.Body.String(), "<svg class=\"world\"") || strings.Contains(response.Body.String(), "ZgotmplZ")) {
			test.Fatal("map did not render safely")
		}
	}
	response := post("download", "/", nil)
	if response.Code != http.StatusOK || !bytes.Equal(response.Body.Bytes(), fixture) || !strings.Contains(response.Header().Get("Content-Disposition"), "SAVE1-edited.GAM") {
		test.Fatal("untouched download differs from the DOS save")
	}

	wizard := makePage(app.current, selection{Tab: "wizards"}, false).Forms[0]
	values := make(url.Values)
	for _, group := range wizard.Groups {
		for _, field := range group.Fields {
			switch field.Kind {
			case "text":
				values.Set(field.Name, field.Text)
			case "check":
				if field.Number != 0 {
					values.Set(field.Name, "1")
				}
			default:
				values.Set(field.Name, strconv.Itoa(field.Number))
			}
		}
	}
	values.Set("gold", "10001")
	if response = post("wizard", "/?tab=wizards&i=0", values); response.Code != http.StatusSeeOther {
		test.Fatalf("edit: %d %s", response.Code, response.Body)
	}
	response = post("download", "/", nil)
	if response.Code != http.StatusOK || response.Body.Len() != saveSize || binary.LittleEndian.Uint16(response.Body.Bytes()[2536+0x356:]) != 10001 {
		test.Fatal("edited data not downloaded")
	}
	if response = post("undo", "/", nil); response.Code != http.StatusSeeOther || !bytes.Equal(app.current.data, fixture) {
		test.Fatal("undo did not restore the original")
	}
	if response = post("redo", "/", nil); response.Code != http.StatusSeeOther || app.current.i16(2536+0x356) != 10001 {
		test.Fatal("redo did not restore the edit")
	}
	if response := do(http.MethodPost, "/", "application/x-www-form-urlencoded", strings.NewReader("action=undo")); response.Code != http.StatusForbidden {
		test.Fatal("missing form token accepted")
	}
}
