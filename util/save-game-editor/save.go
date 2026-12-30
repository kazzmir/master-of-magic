package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
)

// Fixed DOS layout. The editor patches a copy of the input rather than
// serializing records, so padding and unrecognized data survive unchanged.
const (
	saveSize = 123300
	width    = 60
	height   = 40
	area     = width * height
	oGame    = 2520
	oWizard  = 2536
	oTerrain = 9880
	oCity    = 35500
	oUnit    = 46900
	oBonus   = 79188
	oCosts   = 88788
	oFlags   = 117688
)

var cp437 = []rune("ÇüéâäàåçêëèïîìÄÅÉæÆôöòûùÿÖÜ¢£¥₧ƒáíóúñÑªº¿⌐¬½¼¡«»░▒▓│┤╡╢╖╕╣║╗╝╜╛┐└┴┬├─┼╞╟╚╔╩╦╠═╬╧╨╤╥╙╘╒╓╫╪┘┌█▄▌▐▀αßΓπΣσµτΦΘΩδ∞φε∩≡±≥≤⌠⌡÷≈°∙·√ⁿ²■ ")
var xp = [...]int{0, 20, 60, 120, 200, 300, 450, 600, 1000}
var upkeep = [...]int{0, 0, 0, 0, 2, 3, 4, 5, 1, 2, 5, 6, 1, 2, 4, 2, 1, 2, 4, 3, 3, 5, 1, 2, 3, 4, 1, 3, 5, 1, 2, 2, 1, 5, 3, 2}

type save struct {
	data                         []byte
	players, cities, units, turn int
}

func loadSave(data []byte) (*save, error) {
	if len(data) != saveSize {
		return nil, fmt.Errorf("expected an uncompressed 123,300-byte DOS .GAM file; got %d bytes", len(data))
	}
	game := &save{data: bytes.Clone(data)}
	game.players, game.cities, game.units, game.turn = game.u16(oGame), game.u16(oGame+8), game.u16(oGame+10), game.u16(oGame+12)
	if game.players < 1 || game.players > 5 || game.cities > 100 || game.units > 1009 {
		return nil, fmt.Errorf("invalid wizard, city, or unit count in DOS save")
	}
	return game, nil
}

func (game *save) clone() *save {
	next := *game
	next.data = bytes.Clone(game.data)
	return &next
}

func (game *save) u8(offset int) int      { return int(game.data[offset]) }
func (game *save) i8(offset int) int      { return int(int8(game.data[offset])) }
func (game *save) u16(offset int) int     { return int(binary.LittleEndian.Uint16(game.data[offset:])) }
func (game *save) i16(offset int) int     { return int(int16(game.u16(offset))) }
func (game *save) u32(offset int) uint32  { return binary.LittleEndian.Uint32(game.data[offset:]) }
func (game *save) put8(offset, value int) { game.data[offset] = byte(value) }
func (game *save) put16(offset, value int) {
	binary.LittleEndian.PutUint16(game.data[offset:], uint16(value))
}
func (game *save) put32(offset int, value uint32) {
	binary.LittleEndian.PutUint32(game.data[offset:], value)
}
func (game *save) wizard(index int) int { return oWizard + index*1224 }
func (game *save) city(index int) int   { return oCity + index*114 }
func (game *save) unit(index int) int   { return oUnit + index*32 }

func (game *save) name(offset, length int) string {
	var out strings.Builder
	for _, character := range game.data[offset : offset+length] {
		switch {
		case character == 0:
			return out.String()
		case character >= 128:
			out.WriteRune(cp437[int(character)-128])
		case character >= 32 && character < 127:
			out.WriteByte(character)
		default:
			out.WriteRune('�')
		}
	}
	return out.String()
}

func (game *save) setName(offset, length int, name string) error {
	if game.name(offset, length) == name {
		return nil
	}
	var data []byte
	for _, character := range name {
		if character >= 32 && character < 127 {
			data = append(data, byte(character))
			continue
		}
		index := slices.Index(cp437, character)
		if index < 0 {
			return fmt.Errorf("names must use DOS code page 437 characters")
		}
		data = append(data, byte(index+128))
	}
	if len(data) >= length || strings.TrimSpace(name) == "" {
		return fmt.Errorf("enter a name of 1–%d DOS characters", length-1)
	}
	copy(game.data[offset:], data)
	game.data[offset+len(data)] = 0
	return nil
}

func (game *save) wizardName(wizardIndex int) string {
	if wizardIndex == 5 {
		return "Neutral"
	}
	if wizardIndex >= 0 && wizardIndex < 5 {
		if name := game.name(game.wizard(wizardIndex)+1, 20); name != "" {
			return name
		}
	}
	return fmt.Sprintf("Wizard %d", wizardIndex)
}

func (game *save) cityName(cityIndex int) string {
	if name := game.name(game.city(cityIndex), 14); name != "" {
		return name
	}
	return fmt.Sprintf("City %d", cityIndex)
}

type point struct{ Plane, X, Y int }

func (location point) valid() bool {
	return location.Plane >= 0 && location.Plane < 2 && location.X >= 0 && location.X < width && location.Y >= 0 && location.Y < height
}
func (location point) index() int { return location.Plane*area + location.Y*width + location.X }
func (location point) String() string {
	return fmt.Sprintf("%s · (%d, %d)", lookup(planes, location.Plane, "Unknown plane"), location.X, location.Y)
}
func (game *save) position(offset int) point {
	return point{game.u8(offset + 2), game.u8(offset), game.u8(offset + 1)}
}

type tile struct{ ID, Bonus, Flags int }

func (game *save) tile(location point) tile {
	index := location.index()
	return tile{game.u16(oTerrain + 2*index), game.u8(oBonus + index), game.u8(oFlags + index)}
}

func (game *save) setTile(location point, id, bonus int, corrupted bool) error {
	if !location.valid() {
		return fmt.Errorf("invalid tile coordinates")
	}
	index, old := location.index(), game.tile(location)
	if id != old.ID {
		variantIndex := slices.IndexFunc(paints, func(variant paint) bool { return variant.id == id })
		if variantIndex < 0 || !paintable(old.ID) {
			return fmt.Errorf("only ordinary land terrain can be repainted")
		}
		game.put16(oTerrain+2*index, id)
		if old.Flags&0x18 == 0 {
			start := oCosts + location.Plane*6*area + index%area
			for mode, cost := range paints[variantIndex].costs {
				game.put8(start+mode*area, cost)
			}
		}
	}
	if bonus != old.Bonus {
		if !slices.ContainsFunc(resources, func(resource option) bool { return resource.Value == bonus }) {
			return fmt.Errorf("unknown resource")
		}
		game.put8(oBonus+index, bonus)
	}
	flags := old.Flags &^ 0x20
	if corrupted {
		flags |= 0x20
	}
	game.put8(oFlags+index, flags)
	return nil
}

func (game *save) setPopulation(cityIndex, population, growth, farmers int) error {
	offset := game.city(cityIndex)
	old, oldFarmers := game.u8(offset+20), game.u8(offset+21)
	if population != old {
		if old == 0 || population < 1 || population > 25 {
			return fmt.Errorf("city population must be 1–25 thousands; converting outposts is not supported")
		}
		game.put8(offset+20, population)
		game.put8(offset+19, min(5, (population+3)/4))
	}
	if growth != game.i16(offset+24) {
		if (old == 0 && (growth < 1 || growth > 9)) || (old != 0 && (growth < -99 || growth > 99)) {
			return fmt.Errorf("invalid growth progress")
		}
		game.put16(offset+24, growth)
	}
	if population != old || farmers != oldFarmers {
		if population < old && farmers == oldFarmers {
			farmers = min(population, farmers)
		}
		if farmers < 0 || farmers > population {
			return fmt.Errorf("farmer count cannot exceed population")
		}
		game.put8(offset+21, farmers)
	}
	return nil
}

func (game *save) setBuildings(cityIndex int, states [36]int) error {
	offset, count, maintenance := game.city(cityIndex), 0, 0
	present := func(state int) int {
		if state == 0 || state == 1 {
			return 1
		}
		return 0
	}
	for id := 3; id < len(states); id++ {
		old, state := game.i8(offset+31+id), states[id]
		if old == state {
			continue
		}
		if state < -1 || state > 2 || game.u8(offset+20) == 0 {
			return fmt.Errorf("invalid building state for this city")
		}
		delta := present(state) - present(old)
		count += delta
		maintenance += delta * upkeep[id]
		game.put8(offset+31+id, state)
		if delta > 0 && game.i16(offset+28) == id {
			game.put16(offset+28, 1) // Trade Goods
			game.put16(offset+94, 0)
		}
	}
	if count != 0 {
		game.put8(offset+30, min(33, max(0, game.u8(offset+30)+count)))
	}
	if maintenance != 0 {
		game.put8(offset+97, min(255, max(0, game.u8(offset+97)+maintenance)))
	}
	return nil
}

type stack struct {
	point
	Owner int
	Units []int
}

func (game *save) stacks() []stack {
	type key struct {
		point
		owner int
	}
	stackIndexes := make(map[key]int)
	var stacks []stack
	for i := range game.units {
		offset := game.unit(i)
		location, owner := game.position(offset), game.u8(offset+3)
		if !location.valid() || owner > 5 {
			continue
		}
		stackKey := key{location, owner}
		stackIndex, ok := stackIndexes[stackKey]
		if !ok {
			stackIndex = len(stacks)
			stackIndexes[stackKey] = stackIndex
			stacks = append(stacks, stack{point: location, Owner: owner})
		}
		stacks[stackIndex].Units = append(stacks[stackIndex].Units, i)
	}
	return stacks
}

func (game *save) moveStack(selected int, to point) error {
	if !to.valid() {
		return fmt.Errorf("invalid destination coordinates")
	}
	stacks := game.stacks()
	stackIndex := slices.IndexFunc(stacks, func(candidate stack) bool { return slices.Contains(candidate.Units, selected) })
	if stackIndex < 0 {
		return fmt.Errorf("stack not found")
	}
	army := stacks[stackIndex]
	if army.point == to {
		return nil
	}
	for _, i := range army.Units {
		if game.i16(game.unit(i)+20) != 0 {
			return fmt.Errorf("move this stack out of its plane tower in the game first")
		}
	}
	fromTerrain, toTerrain := terrainAt(game.tile(army.point).ID), terrainAt(game.tile(to).ID)
	if fromTerrain.name == "Unknown" || toTerrain.name == "Unknown" || fromTerrain.water != toTerrain.water {
		return fmt.Errorf("relocate a stack to the same surface (land or water)")
	}
	count := len(army.Units)
	for _, other := range stacks {
		if other.point != to {
			continue
		}
		if other.Owner != army.Owner {
			return fmt.Errorf("destination has a hostile stack")
		}
		count += len(other.Units)
	}
	if count > 9 {
		return fmt.Errorf("a stack cannot contain more than nine units")
	}
	for i := range game.cities {
		offset := game.city(i)
		if game.position(offset+15) == to && game.u8(offset+18) != army.Owner {
			return fmt.Errorf("destination has a hostile city")
		}
	}
	for _, i := range army.Units {
		offset := game.unit(i)
		copy(game.data[offset:], []byte{byte(to.X), byte(to.Y), byte(to.Plane)})
		clear(game.data[offset+9 : offset+12]) // destination coordinates and current order
		game.put8(offset+7, 0)                 // finished
		game.put8(offset+16, 0)                // move failed
	}
	return nil
}

type hero struct{ Owner, Type, Roster, Stats int }

func (game *save) hero(unitIndex int) (hero, bool) {
	offset := game.unit(unitIndex)
	owner, kind, slot := game.u8(offset+3), game.u8(offset+5), game.i8(offset+6)
	if owner > 5 || kind >= 35 || slot < 0 || slot >= 6 {
		return hero{}, false
	}
	roster := game.wizard(owner) + 118 + slot*28
	return hero{owner, kind, roster, (owner*35 + kind) * 12}, game.i16(roster) == unitIndex
}

func (game *save) setExperience(unitIndex, value int) error {
	offset := game.unit(unitIndex)
	if value == game.i16(offset+14) {
		return nil
	}
	kind, owner := game.u8(offset+5), game.u8(offset+3)
	if kind >= 154 || owner > 5 {
		return fmt.Errorf("this unit does not gain experience")
	}
	cap := xp[3]
	if kind < 35 {
		cap = xp[8]
	}
	if value < 0 || value > cap {
		return fmt.Errorf("experience must be between 0 and %d", cap)
	}
	game.put16(offset+14, value)
	rank := 0
	for i, threshold := range xp {
		if value >= threshold {
			rank = i
		}
	}
	enchantment := game.u32(offset + 24)
	if enchantment&0x01000000 != 0 {
		if rank >= 3 {
			game.put32(offset+24, enchantment&^0x01000000)
		} else {
			rank = 3
		}
	}
	wizardOffset := game.wizard(owner)
	if game.i8(wizardOffset+0x65) > 0 {
		rank++
	}
	if game.u8(wizardOffset+0x482+0x11) != 0 && game.u8(offset+23)&0x20 == 0 {
		rank++
	}
	game.put8(offset+12, min(8, rank))
	return nil
}
