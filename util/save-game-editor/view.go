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

func pageURL(selected selection) string {
	query := url.Values{"tab": {selected.Tab}}
	if selected.Tab == "map" {
		query.Set("plane", fmt.Sprint(selected.Tile.Plane))
		query.Set("x", fmt.Sprint(selected.Tile.X))
		query.Set("y", fmt.Sprint(selected.Tile.Y))
	} else {
		if selected.Index >= 0 {
			query.Set("i", fmt.Sprint(selected.Index))
		}
		if selected.HasOwner {
			query.Set("owner", fmt.Sprint(selected.Owner))
		}
	}
	return "/?" + query.Encode()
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

func integer(label, name string, number, min, max int) field {
	return field{Label: label, Name: name, Kind: "number", Number: number, Min: min, Max: max}
}
func textField(label, name, value string, maxLen int) field {
	return field{Label: label, Name: name, Kind: "text", Text: value, Max: maxLen}
}
func checkbox(label, name string, checked bool) field {
	number := 0
	if checked {
		number = 1
	}
	return field{Label: label, Name: name, Kind: "check", Number: number}
}
func dropdown(label, name string, value int, choices []option) field {
	if !slices.ContainsFunc(choices, func(choice option) bool { return choice.Value == value }) {
		choices = append([]option{{value, fmt.Sprintf("Stored value (%d)", value)}}, choices...)
	}
	return field{Label: label, Name: name, Kind: "select", Number: value, Choices: choices}
}
func indexedOptions(labels []string) []option {
	items := make([]option, len(labels))
	for i, label := range labels {
		items[i] = option{i, label}
	}
	return items
}

func (form editForm) applyTo(draft *save, data url.Values) error {
	values := inputs{nums: map[string]int{}, texts: map[string]string{}}
	for _, group := range form.Groups {
		for _, field := range group.Fields {
			raw := data.Get(field.Name)
			switch field.Kind {
			case "text":
				if !data.Has(field.Name) {
					return fmt.Errorf("missing field %s", field.Label)
				}
				values.texts[field.Name] = raw
			case "check":
				if raw == "1" {
					values.nums[field.Name] = 1
				}
			default:
				number, err := strconv.Atoi(raw)
				if err != nil {
					return fmt.Errorf("%s: enter a whole number", field.Label)
				}
				if field.Kind == "number" && number != field.Number && (number < field.Min || number > field.Max) {
					return fmt.Errorf("%s: enter a value from %d to %d", field.Label, field.Min, field.Max)
				}
				if field.Kind == "select" && !slices.ContainsFunc(field.Choices, func(choice option) bool { return choice.Value == number }) {
					return fmt.Errorf("invalid selection for %s", field.Label)
				}
				values.nums[field.Name] = number
			}
		}
	}
	return form.apply(draft, values)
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

func (view page) TileTransform() string {
	return fmt.Sprintf("translate(%d %d)", tilePixels*view.Selection.Tile.X, tilePixels*view.Selection.Tile.Y)
}

func (game *save) wizardLabel(wizardIndex int) string {
	label := game.wizardName(wizardIndex)
	if wizardIndex == 0 {
		// The original DOS format reserves player slot zero for the human.
		label += " (Human)"
	}
	return label
}

// Keep the chosen owner in links and forms. A link directly to a record (for
// example from the map) can omit the filter and follow that record's owner.
func (view *page) filterRecords(game *save, records []ownedRecord, selected int) int {
	owners := make(map[int]bool)
	for i := range game.players {
		owners[i] = true
	}
	owner := 0
	for _, record := range records {
		owners[record.Owner] = true
		if record.Index == selected {
			owner = record.Owner
		}
	}
	if view.Selection.HasOwner && owners[view.Selection.Owner] {
		owner = view.Selection.Owner
	}
	view.Selection.Owner, view.Selection.HasOwner = owner, true
	for i := range owners {
		view.OwnerChoices = append(view.OwnerChoices, option{i, game.wizardLabel(i)})
	}
	slices.SortFunc(view.OwnerChoices, func(left, right option) int { return left.Value - right.Value })

	first, current := -1, -1
	for _, record := range records {
		if record.Owner != owner {
			continue
		}
		if first == -1 {
			first = record.Index
		}
		if record.Index == selected {
			current = selected
		}
		url := pageURL(selection{Tab: view.Selection.Tab, Index: record.Index, Owner: owner, HasOwner: true})
		view.Records = append(view.Records, recordLink{link: link{record.Label, url}, Current: record.Index == selected})
	}
	if current == -1 && first != -1 {
		current = first
		view.Records[0].Current = true
	}
	return current
}

func firstPoint(game *save) point {
	if game.cities > 0 {
		if position := game.position(game.city(0) + 15); position.valid() {
			return position
		}
	}
	return point{}
}

func makePage(game *save, selected selection, drawMap bool) page {
	view := page{Selection: selected}
	switch selected.Tab {
	case "wizards":
		view.wizards(game)
	case "cities":
		view.cities(game)
	case "armies":
		view.armies(game)
	case "heroes":
		view.heroes(game)
	default:
		view.Selection.Tab = "map"
		if !view.Selection.Tile.valid() {
			view.Selection.Tile = firstPoint(game)
		}
		view.world(game, drawMap)
	}
	return view
}

func (view *page) world(game *save, drawMap bool) {
	position := view.Selection.Tile
	old := game.tile(position)
	kind := terrainAt(old.ID)
	view.Title, view.Detail = position.String(), fmt.Sprintf("%s · Tile 0x%02X", kind.name, old.ID)
	if old.Flags&0x18 != 0 {
		view.Detail += " · Road"
	}
	choices := []option{{old.ID, fmt.Sprintf("Keep current (0x%02X)", old.ID)}}
	if paintable(old.ID) {
		for _, terrain := range paints {
			if terrain.id != old.ID {
				choices = append(choices, option{terrain.id, terrain.name})
			}
		}
	} else {
		view.Hint = "Water, river, node and special terrain cannot be repainted."
	}
	view.Forms = []editForm{{"tile", "Apply tile", []group{{Fields: []field{
		dropdown("Terrain", "terrain", old.ID, choices), dropdown("Resource", "bonus", old.Bonus, resources),
		checkbox("Corrupted", "corrupted", old.Flags&0x20 != 0),
	}}}, func(draft *save, values inputs) error {
		return draft.setTile(position, values.nums["terrain"], values.nums["bonus"], values.nums["corrupted"] != 0)
	}}}
	ownerColor := func(owner int) string {
		if owner < 5 {
			return lookup(colors, game.u8(game.wizard(owner)+22), "#ffffff")
		}
		return colors[5]
	}
	cities, armies := map[point]string{}, map[point]string{}
	for i := range game.cities {
		offset := game.city(i)
		at := game.position(offset + 15)
		cities[at] = ownerColor(game.u8(offset + 18))
		if at == position {
			view.Links = append(view.Links, link{"City: " + game.cityName(i), pageURL(selection{Tab: "cities", Index: i})})
		}
	}
	for _, army := range game.stacks() {
		armies[army.point] = ownerColor(army.Owner)
		if army.point == position {
			view.Links = append(view.Links, link{fmt.Sprintf("Army: %s (%d)", game.wizardName(army.Owner), len(army.Units)), pageURL(selection{Tab: "armies", Index: army.Units[0]})})
		}
	}
	if !drawMap {
		return
	}
	legend := map[string]string{}
	view.Squares = make([]square, 0, area)
	for row := range height {
		for col := range width {
			at := point{position.Plane, col, row}
			tile := game.tile(at)
			kind := terrainAt(tile.ID)
			legend[kind.name] = kind.color
			view.Squares = append(view.Squares, square{tilePixels * col, tilePixels * row, col, row, position.Plane, kind.color, cities[at], armies[at], tile.Bonus != 0, tile.Flags&0x18 != 0})
		}
	}
	for name, color := range legend {
		view.Legend = append(view.Legend, legendEntry{name, color})
	}
	slices.SortFunc(view.Legend, func(left, right legendEntry) int {
		if left.Name < right.Name {
			return -1
		}
		if left.Name > right.Name {
			return 1
		}
		return 0
	})
}

func (view *page) wizards(game *save) {
	view.Title = "Wizards"
	wizardIndex := min(max(view.Selection.Index, 0), game.players-1)
	view.Selection.Index = wizardIndex
	wizardOffset := game.wizard(wizardIndex)
	for j := range game.players {
		view.WizardChoices = append(view.WizardChoices, option{j, game.wizardLabel(j)})
	}
	books := []string{"Nature", "Sorcery", "Chaos", "Life", "Death"}
	basics := []field{
		textField("Name", "name", game.name(wizardOffset+1, 20), 19),
		integer("Gold reserve", "gold", game.i16(wizardOffset+0x356), 0, 32767),
		integer("Mana reserve", "mana", game.i16(wizardOffset+0x25c), 0, 32767),
		integer("Fame", "fame", game.u16(wizardOffset+0x24), 0, 32767),
		integer("Casting skill left this turn", "skill", game.u16(wizardOffset+0x54), 0, 32767),
		dropdown("Banner", "banner", game.u8(wizardOffset+22), indexedOptions(banners)),
	}
	bookFields := group{Title: "Spellbooks", Hint: "Changing books does not add or remove spells from the wizard’s spell library."}
	for j, name := range books {
		bookFields.Fields = append(bookFields.Fields, integer(name, name, game.i16(wizardOffset+0x5a+2*j), 0, 11))
	}
	traits := group{Title: "Retorts"}
	for j, name := range retorts {
		traits.Fields = append(traits.Fields, checkbox(name, name, game.i8(wizardOffset+0x64+j) > 0))
	}
	view.Forms = []editForm{{"wizard", "Apply wizard", []group{{Fields: basics}, bookFields, traits}, func(draft *save, values inputs) error {
		if err := draft.setName(wizardOffset+1, 20, values.texts["name"]); err != nil {
			return err
		}
		for key, relativeOffset := range map[string]int{"gold": 0x356, "mana": 0x25c, "fame": 0x24, "skill": 0x54} {
			draft.put16(wizardOffset+relativeOffset, values.nums[key])
		}
		draft.put8(wizardOffset+22, values.nums["banner"])
		if life, death := values.nums["Life"], values.nums["Death"]; life > 0 && death > 0 && (life != game.i16(wizardOffset+0x60) || death != game.i16(wizardOffset+0x62)) {
			return fmt.Errorf("a wizard cannot use both Life and Death books")
		}
		for j, name := range books {
			draft.put16(wizardOffset+0x5a+2*j, values.nums[name])
		}
		for j, name := range retorts {
			if (values.nums[name] != 0) != (game.i8(wizardOffset+0x64+j) > 0) {
				draft.put8(wizardOffset+0x64+j, values.nums[name])
			}
		}
		return nil
	}}}
	view.Forms = append(view.Forms, spellForm(game, wizardIndex))
}

func spellForm(game *save, wizard int) editForm {
	groups := make([]group, len(spellRealms))
	for i, name := range spellRealms {
		groups[i].Title = name
	}
	fieldName := func(index int) string { return "spell-" + strconv.Itoa(index+1) }
	for index, name := range spellNames {
		realm := index / spellsPerRealm
		groups[realm].Fields = append(groups[realm].Fields, checkbox(name, fieldName(index), game.knowsSpell(wizard, index)))
	}
	return editForm{"spells", "Apply spells", groups, func(draft *save, values inputs) error {
		var known knownSpells
		for index := range known {
			known[index] = values.nums[fieldName(index)] != 0
		}
		draft.setKnownSpells(wizard, known)
		return nil
	}}
}

func (view *page) cities(game *save) {
	view.Title = "Cities"
	records := make([]ownedRecord, 0, game.cities)
	for j := range game.cities {
		offset := game.city(j)
		records = append(records, ownedRecord{j, game.u8(offset + 18), fmt.Sprintf("%s · %s · #%d", game.cityName(j), game.position(offset+15), j)})
	}
	cityIndex := view.filterRecords(game, records, view.Selection.Index)
	view.Selection.Index = cityIndex
	if cityIndex < 0 {
		view.Hint = "No cities for " + game.wizardName(view.Selection.Owner) + "."
		return
	}
	offset := game.city(cityIndex)
	if position := game.position(offset + 15); position.valid() {
		view.Links = []link{{"Show on map", pageURL(selection{Tab: "map", Tile: position})}}
	}
	population, farmers := game.u8(offset+20), game.u8(offset+21)
	view.Detail = lookup(races, game.u8(offset+14), "Unknown race")
	basics := group{Fields: []field{textField("Name", "name", game.name(offset, 14), 13)}}
	if population > 0 {
		view.Detail += " · City"
		basics.Fields = append(basics.Fields, integer("Population (thousands)", "pop", population, 1, 25), integer("Growth progress (×10)", "growth", game.i16(offset+24), -99, 99), integer("Farmers", "farmers", farmers, 0, 25))
		basics.Hint = "Lowering population reduces the farmer count if needed. The game recalculates city yields as it runs."
	} else {
		view.Detail += " · Outpost"
		basics.Fields = append(basics.Fields, integer("Outpost progress", "growth", game.i16(offset+24), 1, 9))
	}
	groups := []group{basics}
	if population > 0 {
		buildingGroup := group{Title: "Buildings", Hint: "Replaced means an upgrade superseded this building. Prerequisites and race restrictions are not enforced."}
		choices := []option{{-1, "Not built"}, {1, "Built"}, {0, "Replaced"}, {2, "Sold / destroyed"}}
		for id := 3; id < len(buildings); id++ {
			buildingGroup.Fields = append(buildingGroup.Fields, dropdown(buildings[id], fmt.Sprintf("b%d", id), game.i8(offset+31+id), choices))
		}
		groups = append(groups, buildingGroup)
	}
	view.Forms = []editForm{{"city", "Apply city", groups, func(draft *save, values inputs) error {
		if err := draft.setName(offset, 14, values.texts["name"]); err != nil {
			return err
		}
		if population != 0 {
			population, farmers = values.nums["pop"], values.nums["farmers"]
		}
		if err := draft.setPopulation(cityIndex, population, values.nums["growth"], farmers); err != nil {
			return err
		}
		if game.u8(offset+20) == 0 {
			return nil
		}
		var states [36]int
		for id := 3; id < len(states); id++ {
			states[id] = values.nums[fmt.Sprintf("b%d", id)]
		}
		return draft.setBuildings(cityIndex, states)
	}}}
}

func (game *save) unitLabel(unitIndex int) string {
	kind := game.u8(game.unit(unitIndex) + 5)
	name := lookup(units, kind, fmt.Sprintf("Unit type %d", kind))
	if hired, ok := game.hero(unitIndex); ok {
		if custom := game.name(hired.Roster+2, 14); custom != "" && name != custom {
			name = fmt.Sprintf("%s (%s)", custom, name)
		}
	}
	return fmt.Sprintf("%s · #%d", name, unitIndex)
}

func xpField(game *save, unitIndex int) (field, bool) {
	offset := game.unit(unitIndex)
	kind := game.u8(offset + 5)
	if kind >= 154 {
		return field{}, false
	}
	cap := xp[3]
	if kind < 35 {
		cap = xp[8]
	}
	return integer("Experience", "xp", game.i16(offset+14), 0, cap), true
}

func (view *page) armies(game *save) {
	view.Title = "Armies"
	stacks := game.stacks()
	records := make([]ownedRecord, 0, len(stacks))
	unitIndex, selected := view.Selection.Index, -1
	for _, army := range stacks {
		lead := army.Units[0]
		if slices.Contains(army.Units, unitIndex) {
			selected = lead
		}
		label := fmt.Sprintf("%s · %d units", army.point, len(army.Units))
		if len(army.Units) == 1 {
			label = fmt.Sprintf("%s · 1 unit", army.point)
		}
		records = append(records, ownedRecord{lead, army.Owner, label})
	}
	lead := view.filterRecords(game, records, selected)
	if lead < 0 {
		view.Selection.Index = -1
		view.Hint = "No on-map armies for " + game.wizardName(view.Selection.Owner) + "."
		return
	}
	army := stacks[slices.IndexFunc(stacks, func(army stack) bool { return army.Units[0] == lead })]
	if lead != selected {
		unitIndex = lead
	}
	view.Selection.Index = unitIndex
	unitChoices := make([]option, 0, len(army.Units))
	for _, i := range army.Units {
		unitChoices = append(unitChoices, option{i, game.unitLabel(i)})
	}
	view.Pickers = []picker{{"Unit", unitIndex, unitChoices}}
	view.Links = []link{{"Show on map", pageURL(selection{Tab: "map", Tile: army.point})}}
	if _, ok := game.hero(unitIndex); ok {
		view.Links = append(view.Links, link{"Edit hero", pageURL(selection{Tab: "heroes", Index: unitIndex})})
	}
	offset := game.unit(unitIndex)
	view.Detail = fmt.Sprintf("%s · Level %d", game.unitLabel(unitIndex), game.i8(offset+12))
	location := group{Title: "Stack destination", Hint: "Relocates all units and clears their current orders. Friendly stacks at the destination merge up to nine units.", Fields: []field{
		dropdown("Destination plane", "plane", army.Plane, indexedOptions(planes)), integer("Destination X", "x", army.X, 0, width-1), integer("Destination Y", "y", army.Y, 0, height-1),
	}}
	moves := max(0, game.i8(offset+4))
	detail := group{Title: "Unit details", Hint: fmt.Sprintf("Maximum movement in this save: %d half points.", moves)}
	experience, allowXP := xpField(game, unitIndex)
	if allowXP {
		detail.Fields = append(detail.Fields, experience)
	}
	detail.Fields = append(detail.Fields, integer("Damage taken", "damage", game.i8(offset+17), 0, 127), integer("Movement left (half points)", "moves", game.i8(offset+8), 0, moves))
	view.Forms = []editForm{
		{"stack", "Relocate stack", []group{location}, func(draft *save, values inputs) error {
			return draft.moveStack(unitIndex, point{values.nums["plane"], values.nums["x"], values.nums["y"]})
		}},
		{"unit", "Apply unit", []group{detail}, func(draft *save, values inputs) error {
			draft.put8(offset+17, values.nums["damage"])
			draft.put8(offset+8, values.nums["moves"])
			if allowXP {
				return draft.setExperience(unitIndex, values.nums["xp"])
			}
			return nil
		}},
	}
}

func (view *page) heroes(game *save) {
	view.Title = "Active heroes"
	var records []ownedRecord
	for i := range game.units {
		if hired, ok := game.hero(i); ok {
			records = append(records, ownedRecord{i, hired.Owner, game.unitLabel(i)})
		}
	}
	unitIndex := view.filterRecords(game, records, view.Selection.Index)
	view.Selection.Index = unitIndex
	if unitIndex < 0 {
		view.Hint = "No hired heroes with a linked unit for " + game.wizardName(view.Selection.Owner) + "."
		return
	}
	hired, _ := game.hero(unitIndex)
	view.Links = []link{{"Show in army", pageURL(selection{Tab: "armies", Index: unitIndex})}}
	experience, _ := xpField(game, unitIndex)
	basic := group{Fields: []field{textField("Name", "name", game.name(hired.Roster+2, 14), 13), experience, integer("Casting skill", "skill", game.i8(hired.Stats+6), 0, 127)}}
	traits := group{Title: "Abilities"}
	before := game.u32(hired.Stats + 2)
	for _, choice := range abilities {
		traits.Fields = append(traits.Fields, checkbox(choice.Label, choice.Label, before&(uint32(1)<<choice.Value) != 0))
	}
	view.Forms = []editForm{{"hero", "Apply hero", []group{basic, traits}, func(draft *save, values inputs) error {
		if err := draft.setName(hired.Roster+2, 14, values.texts["name"]); err != nil {
			return err
		}
		if err := draft.setExperience(unitIndex, values.nums["xp"]); err != nil {
			return err
		}
		draft.put8(hired.Stats+6, values.nums["skill"])
		bits := before
		for _, choice := range abilities {
			mask := uint32(1) << choice.Value
			if values.nums[choice.Label] != 0 {
				bits |= mask
			} else {
				bits &^= mask
			}
		}
		draft.put32(hired.Stats+2, bits)
		return nil
	}}}
}
