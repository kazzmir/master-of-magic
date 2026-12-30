package main

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
)

type section struct{ ID, Title string }

var sections = []section{{"map", "World map"}, {"wizards", "Wizards"}, {"cities", "Cities"}, {"armies", "Armies"}, {"heroes", "Heroes"}}

type selection struct {
	Tab      string
	Index    int
	Tile     point
	Owner    int
	HasOwner bool
}

func pageURL(sel selection) string {
	q := url.Values{"tab": {sel.Tab}}
	if sel.Tab == "map" {
		q.Set("plane", fmt.Sprint(sel.Tile.Plane))
		q.Set("x", fmt.Sprint(sel.Tile.X))
		q.Set("y", fmt.Sprint(sel.Tile.Y))
	} else {
		if sel.Index >= 0 {
			q.Set("i", fmt.Sprint(sel.Index))
		}
		if sel.HasOwner {
			q.Set("owner", fmt.Sprint(sel.Owner))
		}
	}
	return "/?" + q.Encode()
}

type link struct{ Label, URL string }
type ownedRecord struct {
	Index, Owner int
	Label        string
}
type recordLink struct {
	link
	Current bool
}
type picker struct {
	Label    string
	Selected int
	Choices  []option
}
type field struct {
	Label, Name, Kind, Text string
	Number, Min, Max        int
	Choices                 []option
}
type group struct {
	Title, Hint string
	Fields      []field
}
type editForm struct {
	Action, Button string
	Groups         []group
	apply          func(*save, inputs) error
}
type inputs struct {
	nums  map[string]int
	texts map[string]string
}

func integer(label, name string, n, min, max int) field {
	return field{Label: label, Name: name, Kind: "number", Number: n, Min: min, Max: max}
}
func textField(label, name, value string, maxLen int) field {
	return field{Label: label, Name: name, Kind: "text", Text: value, Max: maxLen}
}
func checkbox(label, name string, checked bool) field {
	n := 0
	if checked {
		n = 1
	}
	return field{Label: label, Name: name, Kind: "check", Number: n}
}
func dropdown(label, name string, value int, opts []option) field {
	if !slices.ContainsFunc(opts, func(o option) bool { return o.Value == value }) {
		opts = append([]option{{value, fmt.Sprintf("Stored value (%d)", value)}}, opts...)
	}
	return field{Label: label, Name: name, Kind: "select", Number: value, Choices: opts}
}
func indexedOptions(labels []string) []option {
	items := make([]option, len(labels))
	for i, label := range labels {
		items[i] = option{i, label}
	}
	return items
}

func (f editForm) applyTo(draft *save, data url.Values) error {
	in := inputs{nums: map[string]int{}, texts: map[string]string{}}
	for _, g := range f.Groups {
		for _, field := range g.Fields {
			v := data.Get(field.Name)
			switch field.Kind {
			case "text":
				if !data.Has(field.Name) {
					return fmt.Errorf("missing field %s", field.Label)
				}
				in.texts[field.Name] = v
			case "check":
				if v == "1" {
					in.nums[field.Name] = 1
				}
			default:
				n, err := strconv.Atoi(v)
				if err != nil {
					return fmt.Errorf("%s: enter a whole number", field.Label)
				}
				if field.Kind == "number" && n != field.Number && (n < field.Min || n > field.Max) {
					return fmt.Errorf("%s: enter a value from %d to %d", field.Label, field.Min, field.Max)
				}
				if field.Kind == "select" && !slices.ContainsFunc(field.Choices, func(o option) bool { return o.Value == n }) {
					return fmt.Errorf("invalid selection for %s", field.Label)
				}
				in.nums[field.Name] = n
			}
		}
	}
	return f.apply(draft, in)
}

const tilePixels = 12

type square struct {
	X, Y               int // SVG coordinates
	Column, Row, Plane int
	Color, City, Army  string
	Resource, Road     bool
}
type legendEntry struct{ Name, Color string }
type page struct {
	Selection           selection
	Title, Detail, Hint string
	WizardChoices       []option
	OwnerChoices        []option
	Records             []recordLink
	Pickers             []picker
	Links               []link
	Forms               []editForm
	Squares             []square
	Legend              []legendEntry
}

func (p page) TileTransform() string {
	return fmt.Sprintf("translate(%d %d)", tilePixels*p.Selection.Tile.X, tilePixels*p.Selection.Tile.Y)
}

func (s *save) wizardLabel(i int) string {
	label := s.wizardName(i)
	if i == 0 {
		// The original DOS format reserves player slot zero for the human.
		label += " (Human)"
	}
	return label
}

// Keep the chosen owner in links and forms. A link directly to a record (for
// example from the map) can omit the filter and follow that record's owner.
func (p *page) filterRecords(s *save, records []ownedRecord, selected int) int {
	owners := make(map[int]bool)
	for i := range s.players {
		owners[i] = true
	}
	owner := 0
	for _, r := range records {
		owners[r.Owner] = true
		if r.Index == selected {
			owner = r.Owner
		}
	}
	if p.Selection.HasOwner && owners[p.Selection.Owner] {
		owner = p.Selection.Owner
	}
	p.Selection.Owner, p.Selection.HasOwner = owner, true
	for i := range owners {
		p.OwnerChoices = append(p.OwnerChoices, option{i, s.wizardLabel(i)})
	}
	slices.SortFunc(p.OwnerChoices, func(a, b option) int { return a.Value - b.Value })

	first, current := -1, -1
	for _, r := range records {
		if r.Owner != owner {
			continue
		}
		if first == -1 {
			first = r.Index
		}
		if r.Index == selected {
			current = selected
		}
		url := pageURL(selection{Tab: p.Selection.Tab, Index: r.Index, Owner: owner, HasOwner: true})
		p.Records = append(p.Records, recordLink{link: link{r.Label, url}, Current: r.Index == selected})
	}
	if current == -1 && first != -1 {
		current = first
		p.Records[0].Current = true
	}
	return current
}

func firstPoint(s *save) point {
	if s.cities > 0 {
		if p := s.position(s.city(0) + 15); p.valid() {
			return p
		}
	}
	return point{}
}

func makePage(s *save, sel selection, drawMap bool) page {
	p := page{Selection: sel}
	switch sel.Tab {
	case "wizards":
		p.wizards(s)
	case "cities":
		p.cities(s)
	case "armies":
		p.armies(s)
	case "heroes":
		p.heroes(s)
	default:
		p.Selection.Tab = "map"
		if !p.Selection.Tile.valid() {
			p.Selection.Tile = firstPoint(s)
		}
		p.world(s, drawMap)
	}
	return p
}

func (p *page) world(s *save, drawMap bool) {
	pos := p.Selection.Tile
	old := s.tile(pos)
	t := terrainAt(old.ID)
	p.Title, p.Detail = pos.String(), fmt.Sprintf("%s · Tile 0x%02X", t.name, old.ID)
	if old.Flags&0x18 != 0 {
		p.Detail += " · Road"
	}
	choices := []option{{old.ID, fmt.Sprintf("Keep current (0x%02X)", old.ID)}}
	if paintable(old.ID) {
		for _, terrain := range paints {
			if terrain.id != old.ID {
				choices = append(choices, option{terrain.id, terrain.name})
			}
		}
	} else {
		p.Hint = "Water, river, node and special terrain cannot be repainted."
	}
	p.Forms = []editForm{{"tile", "Apply tile", []group{{Fields: []field{
		dropdown("Terrain", "terrain", old.ID, choices), dropdown("Resource", "bonus", old.Bonus, resources),
		checkbox("Corrupted", "corrupted", old.Flags&0x20 != 0),
	}}}, func(draft *save, in inputs) error {
		return draft.setTile(pos, in.nums["terrain"], in.nums["bonus"], in.nums["corrupted"] != 0)
	}}}
	ownerColor := func(owner int) string {
		if owner < 5 {
			return lookup(colors, s.u8(s.wizard(owner)+22), "#ffffff")
		}
		return colors[5]
	}
	cities, armies := map[point]string{}, map[point]string{}
	for i := range s.cities {
		a := s.city(i)
		at := s.position(a + 15)
		cities[at] = ownerColor(s.u8(a + 18))
		if at == pos {
			p.Links = append(p.Links, link{"City: " + s.cityName(i), pageURL(selection{Tab: "cities", Index: i})})
		}
	}
	for _, g := range s.stacks() {
		armies[g.point] = ownerColor(g.Owner)
		if g.point == pos {
			p.Links = append(p.Links, link{fmt.Sprintf("Army: %s (%d)", s.wizardName(g.Owner), len(g.Units)), pageURL(selection{Tab: "armies", Index: g.Units[0]})})
		}
	}
	if !drawMap {
		return
	}
	legend := map[string]string{}
	p.Squares = make([]square, 0, area)
	for row := range height {
		for col := range width {
			at := point{pos.Plane, col, row}
			tile := s.tile(at)
			t := terrainAt(tile.ID)
			legend[t.name] = t.color
			p.Squares = append(p.Squares, square{tilePixels * col, tilePixels * row, col, row, pos.Plane, t.color, cities[at], armies[at], tile.Bonus != 0, tile.Flags&0x18 != 0})
		}
	}
	for name, color := range legend {
		p.Legend = append(p.Legend, legendEntry{name, color})
	}
	slices.SortFunc(p.Legend, func(a, b legendEntry) int {
		if a.Name < b.Name {
			return -1
		}
		if a.Name > b.Name {
			return 1
		}
		return 0
	})
}

func (p *page) wizards(s *save) {
	p.Title = "Wizards"
	i := min(max(p.Selection.Index, 0), s.players-1)
	p.Selection.Index = i
	a := s.wizard(i)
	for j := range s.players {
		p.WizardChoices = append(p.WizardChoices, option{j, s.wizardLabel(j)})
	}
	books := []string{"Nature", "Sorcery", "Chaos", "Life", "Death"}
	basics := []field{
		textField("Name", "name", s.name(a+1, 20), 19),
		integer("Gold reserve", "gold", s.i16(a+0x356), 0, 32767),
		integer("Mana reserve", "mana", s.i16(a+0x25c), 0, 32767),
		integer("Fame", "fame", s.u16(a+0x24), 0, 32767),
		integer("Casting skill left this turn", "skill", s.u16(a+0x54), 0, 32767),
		dropdown("Banner", "banner", s.u8(a+22), indexedOptions(banners)),
	}
	bookFields := group{Title: "Spellbooks", Hint: "Changing books does not add or remove spells from the wizard’s spell library."}
	for j, name := range books {
		bookFields.Fields = append(bookFields.Fields, integer(name, name, s.i16(a+0x5a+2*j), 0, 11))
	}
	traits := group{Title: "Retorts"}
	for j, name := range retorts {
		traits.Fields = append(traits.Fields, checkbox(name, name, s.i8(a+0x64+j) > 0))
	}
	p.Forms = []editForm{{"wizard", "Apply wizard", []group{{Fields: basics}, bookFields, traits}, func(draft *save, in inputs) error {
		if err := draft.setName(a+1, 20, in.texts["name"]); err != nil {
			return err
		}
		for key, off := range map[string]int{"gold": 0x356, "mana": 0x25c, "fame": 0x24, "skill": 0x54} {
			draft.put16(a+off, in.nums[key])
		}
		draft.put8(a+22, in.nums["banner"])
		if life, death := in.nums["Life"], in.nums["Death"]; life > 0 && death > 0 && (life != s.i16(a+0x60) || death != s.i16(a+0x62)) {
			return fmt.Errorf("a wizard cannot use both Life and Death books")
		}
		for j, name := range books {
			draft.put16(a+0x5a+2*j, in.nums[name])
		}
		for j, name := range retorts {
			if (in.nums[name] != 0) != (s.i8(a+0x64+j) > 0) {
				draft.put8(a+0x64+j, in.nums[name])
			}
		}
		return nil
	}}}
	p.Forms = append(p.Forms, spellForm(s, i))
}

func spellForm(s *save, wizard int) editForm {
	groups := make([]group, len(spellRealms))
	for i, name := range spellRealms {
		groups[i].Title = name
	}
	fieldName := func(index int) string { return "spell-" + strconv.Itoa(index+1) }
	for index, name := range spellNames {
		realm := index / spellsPerRealm
		groups[realm].Fields = append(groups[realm].Fields, checkbox(name, fieldName(index), s.knowsSpell(wizard, index)))
	}
	return editForm{"spells", "Apply spells", groups, func(draft *save, in inputs) error {
		var known knownSpells
		for index := range known {
			known[index] = in.nums[fieldName(index)] != 0
		}
		draft.setKnownSpells(wizard, known)
		return nil
	}}
}

func (p *page) cities(s *save) {
	p.Title = "Cities"
	records := make([]ownedRecord, 0, s.cities)
	for j := range s.cities {
		a := s.city(j)
		records = append(records, ownedRecord{j, s.u8(a + 18), fmt.Sprintf("%s · %s · #%d", s.cityName(j), s.position(a+15), j)})
	}
	i := p.filterRecords(s, records, p.Selection.Index)
	p.Selection.Index = i
	if i < 0 {
		p.Hint = "No cities for " + s.wizardName(p.Selection.Owner) + "."
		return
	}
	a := s.city(i)
	if pos := s.position(a + 15); pos.valid() {
		p.Links = []link{{"Show on map", pageURL(selection{Tab: "map", Tile: pos})}}
	}
	pop, farmers := s.u8(a+20), s.u8(a+21)
	p.Detail = lookup(races, s.u8(a+14), "Unknown race")
	basics := group{Fields: []field{textField("Name", "name", s.name(a, 14), 13)}}
	if pop > 0 {
		p.Detail += " · City"
		basics.Fields = append(basics.Fields, integer("Population (thousands)", "pop", pop, 1, 25), integer("Growth progress (×10)", "growth", s.i16(a+24), -99, 99), integer("Farmers", "farmers", farmers, 0, 25))
		basics.Hint = "Lowering population reduces the farmer count if needed. The game recalculates city yields as it runs."
	} else {
		p.Detail += " · Outpost"
		basics.Fields = append(basics.Fields, integer("Outpost progress", "growth", s.i16(a+24), 1, 9))
	}
	groups := []group{basics}
	if pop > 0 {
		g := group{Title: "Buildings", Hint: "Replaced means an upgrade superseded this building. Prerequisites and race restrictions are not enforced."}
		opts := []option{{-1, "Not built"}, {1, "Built"}, {0, "Replaced"}, {2, "Sold / destroyed"}}
		for id := 3; id < len(buildings); id++ {
			g.Fields = append(g.Fields, dropdown(buildings[id], fmt.Sprintf("b%d", id), s.i8(a+31+id), opts))
		}
		groups = append(groups, g)
	}
	p.Forms = []editForm{{"city", "Apply city", groups, func(draft *save, in inputs) error {
		if err := draft.setName(a, 14, in.texts["name"]); err != nil {
			return err
		}
		if pop != 0 {
			pop, farmers = in.nums["pop"], in.nums["farmers"]
		}
		if err := draft.setPopulation(i, pop, in.nums["growth"], farmers); err != nil {
			return err
		}
		if s.u8(a+20) == 0 {
			return nil
		}
		var states [36]int
		for id := 3; id < len(states); id++ {
			states[id] = in.nums[fmt.Sprintf("b%d", id)]
		}
		return draft.setBuildings(i, states)
	}}}
}

func (s *save) unitLabel(i int) string {
	kind := s.u8(s.unit(i) + 5)
	name := lookup(units, kind, fmt.Sprintf("Unit type %d", kind))
	if h, ok := s.hero(i); ok {
		if custom := s.name(h.Roster+2, 14); custom != "" && name != custom {
			name = fmt.Sprintf("%s (%s)", custom, name)
		}
	}
	return fmt.Sprintf("%s · #%d", name, i)
}

func xpField(s *save, i int) (field, bool) {
	a := s.unit(i)
	kind := s.u8(a + 5)
	if kind >= 154 {
		return field{}, false
	}
	cap := xp[3]
	if kind < 35 {
		cap = xp[8]
	}
	return integer("Experience", "xp", s.i16(a+14), 0, cap), true
}

func (p *page) armies(s *save) {
	p.Title = "Armies"
	stacks := s.stacks()
	records := make([]ownedRecord, 0, len(stacks))
	i, selected := p.Selection.Index, -1
	for _, g := range stacks {
		lead := g.Units[0]
		if slices.Contains(g.Units, i) {
			selected = lead
		}
		label := fmt.Sprintf("%s · %d units", g.point, len(g.Units))
		if len(g.Units) == 1 {
			label = fmt.Sprintf("%s · 1 unit", g.point)
		}
		records = append(records, ownedRecord{lead, g.Owner, label})
	}
	lead := p.filterRecords(s, records, selected)
	if lead < 0 {
		p.Selection.Index = -1
		p.Hint = "No on-map armies for " + s.wizardName(p.Selection.Owner) + "."
		return
	}
	g := stacks[slices.IndexFunc(stacks, func(g stack) bool { return g.Units[0] == lead })]
	if lead != selected {
		i = lead
	}
	p.Selection.Index = i
	unitOpts := make([]option, 0, len(g.Units))
	for _, i := range g.Units {
		unitOpts = append(unitOpts, option{i, s.unitLabel(i)})
	}
	p.Pickers = []picker{{"Unit", i, unitOpts}}
	p.Links = []link{{"Show on map", pageURL(selection{Tab: "map", Tile: g.point})}}
	if _, ok := s.hero(i); ok {
		p.Links = append(p.Links, link{"Edit hero", pageURL(selection{Tab: "heroes", Index: i})})
	}
	a := s.unit(i)
	p.Detail = fmt.Sprintf("%s · Level %d", s.unitLabel(i), s.i8(a+12))
	location := group{Title: "Stack destination", Hint: "Relocates all units and clears their current orders. Friendly stacks at the destination merge up to nine units.", Fields: []field{
		dropdown("Destination plane", "plane", g.Plane, indexedOptions(planes)), integer("Destination X", "x", g.X, 0, width-1), integer("Destination Y", "y", g.Y, 0, height-1),
	}}
	moves := max(0, s.i8(a+4))
	detail := group{Title: "Unit details", Hint: fmt.Sprintf("Maximum movement in this save: %d half points.", moves)}
	experience, allowXP := xpField(s, i)
	if allowXP {
		detail.Fields = append(detail.Fields, experience)
	}
	detail.Fields = append(detail.Fields, integer("Damage taken", "damage", s.i8(a+17), 0, 127), integer("Movement left (half points)", "moves", s.i8(a+8), 0, moves))
	p.Forms = []editForm{
		{"stack", "Relocate stack", []group{location}, func(draft *save, in inputs) error {
			return draft.moveStack(i, point{in.nums["plane"], in.nums["x"], in.nums["y"]})
		}},
		{"unit", "Apply unit", []group{detail}, func(draft *save, in inputs) error {
			draft.put8(a+17, in.nums["damage"])
			draft.put8(a+8, in.nums["moves"])
			if allowXP {
				return draft.setExperience(i, in.nums["xp"])
			}
			return nil
		}},
	}
}

func (p *page) heroes(s *save) {
	p.Title = "Active heroes"
	var records []ownedRecord
	for i := range s.units {
		if h, ok := s.hero(i); ok {
			records = append(records, ownedRecord{i, h.Owner, s.unitLabel(i)})
		}
	}
	i := p.filterRecords(s, records, p.Selection.Index)
	p.Selection.Index = i
	if i < 0 {
		p.Hint = "No hired heroes with a linked unit for " + s.wizardName(p.Selection.Owner) + "."
		return
	}
	h, _ := s.hero(i)
	p.Links = []link{{"Show in army", pageURL(selection{Tab: "armies", Index: i})}}
	experience, _ := xpField(s, i)
	basic := group{Fields: []field{textField("Name", "name", s.name(h.Roster+2, 14), 13), experience, integer("Casting skill", "skill", s.i8(h.Stats+6), 0, 127)}}
	traits := group{Title: "Abilities"}
	before := s.u32(h.Stats + 2)
	for _, o := range abilities {
		traits.Fields = append(traits.Fields, checkbox(o.Label, o.Label, before&(uint32(1)<<o.Value) != 0))
	}
	p.Forms = []editForm{{"hero", "Apply hero", []group{basic, traits}, func(draft *save, in inputs) error {
		if err := draft.setName(h.Roster+2, 14, in.texts["name"]); err != nil {
			return err
		}
		if err := draft.setExperience(i, in.nums["xp"]); err != nil {
			return err
		}
		draft.put8(h.Stats+6, in.nums["skill"])
		bits := before
		for _, o := range abilities {
			mask := uint32(1) << o.Value
			if in.nums[o.Label] != 0 {
				bits |= mask
			} else {
				bits &^= mask
			}
		}
		draft.put32(h.Stats+2, bits)
		return nil
	}}}
}
