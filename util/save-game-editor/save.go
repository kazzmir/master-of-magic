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
	s := &save{data: bytes.Clone(data)}
	s.players, s.cities, s.units, s.turn = s.u16(oGame), s.u16(oGame+8), s.u16(oGame+10), s.u16(oGame+12)
	if s.players < 1 || s.players > 5 || s.cities > 100 || s.units > 1009 {
		return nil, fmt.Errorf("invalid wizard, city, or unit count in DOS save")
	}
	return s, nil
}

func (s *save) clone() *save          { next := *s; next.data = bytes.Clone(s.data); return &next }
func (s *save) u8(a int) int          { return int(s.data[a]) }
func (s *save) i8(a int) int          { return int(int8(s.data[a])) }
func (s *save) u16(a int) int         { return int(binary.LittleEndian.Uint16(s.data[a:])) }
func (s *save) i16(a int) int         { return int(int16(s.u16(a))) }
func (s *save) u32(a int) uint32      { return binary.LittleEndian.Uint32(s.data[a:]) }
func (s *save) put8(a, n int)         { s.data[a] = byte(n) }
func (s *save) put16(a, n int)        { binary.LittleEndian.PutUint16(s.data[a:], uint16(n)) }
func (s *save) put32(a int, n uint32) { binary.LittleEndian.PutUint32(s.data[a:], n) }
func (s *save) wizard(i int) int      { return oWizard + i*1224 }
func (s *save) city(i int) int        { return oCity + i*114 }
func (s *save) unit(i int) int        { return oUnit + i*32 }

func (s *save) name(a, length int) string {
	var out strings.Builder
	for _, ch := range s.data[a : a+length] {
		switch {
		case ch == 0:
			return out.String()
		case ch >= 128:
			out.WriteRune(cp437[int(ch)-128])
		case ch >= 32 && ch < 127:
			out.WriteByte(ch)
		default:
			out.WriteRune('�')
		}
	}
	return out.String()
}

func (s *save) setName(a, length int, name string) error {
	if s.name(a, length) == name {
		return nil
	}
	var data []byte
	for _, ch := range name {
		if ch >= 32 && ch < 127 {
			data = append(data, byte(ch))
			continue
		}
		i := slices.Index(cp437, ch)
		if i < 0 {
			return fmt.Errorf("names must use DOS code page 437 characters")
		}
		data = append(data, byte(i+128))
	}
	if len(data) >= length || strings.TrimSpace(name) == "" {
		return fmt.Errorf("enter a name of 1–%d DOS characters", length-1)
	}
	copy(s.data[a:], data)
	s.data[a+len(data)] = 0
	return nil
}

func (s *save) wizardName(i int) string {
	if i == 5 {
		return "Neutral"
	}
	if i >= 0 && i < 5 {
		if name := s.name(s.wizard(i)+1, 20); name != "" {
			return name
		}
	}
	return fmt.Sprintf("Wizard %d", i)
}

func (s *save) cityName(i int) string {
	if name := s.name(s.city(i), 14); name != "" {
		return name
	}
	return fmt.Sprintf("City %d", i)
}

type point struct{ Plane, X, Y int }

func (p point) valid() bool {
	return p.Plane >= 0 && p.Plane < 2 && p.X >= 0 && p.X < width && p.Y >= 0 && p.Y < height
}
func (p point) index() int { return p.Plane*area + p.Y*width + p.X }
func (p point) String() string {
	return fmt.Sprintf("%s · (%d, %d)", lookup(planes, p.Plane, "Unknown plane"), p.X, p.Y)
}
func (s *save) position(a int) point { return point{s.u8(a + 2), s.u8(a), s.u8(a + 1)} }

type tile struct{ ID, Bonus, Flags int }

func (s *save) tile(p point) tile {
	i := p.index()
	return tile{s.u16(oTerrain + 2*i), s.u8(oBonus + i), s.u8(oFlags + i)}
}

func (s *save) setTile(p point, id, bonus int, corrupted bool) error {
	if !p.valid() {
		return fmt.Errorf("invalid tile coordinates")
	}
	i, old := p.index(), s.tile(p)
	if id != old.ID {
		idx := slices.IndexFunc(paints, func(t paint) bool { return t.id == id })
		if idx < 0 || !paintable(old.ID) {
			return fmt.Errorf("only ordinary land terrain can be repainted")
		}
		s.put16(oTerrain+2*i, id)
		if old.Flags&0x18 == 0 {
			start := oCosts + p.Plane*6*area + i%area
			for mode, cost := range paints[idx].costs {
				s.put8(start+mode*area, cost)
			}
		}
	}
	if bonus != old.Bonus {
		if !slices.ContainsFunc(resources, func(o option) bool { return o.Value == bonus }) {
			return fmt.Errorf("unknown resource")
		}
		s.put8(oBonus+i, bonus)
	}
	flags := old.Flags &^ 0x20
	if corrupted {
		flags |= 0x20
	}
	s.put8(oFlags+i, flags)
	return nil
}

func (s *save) setPopulation(i, pop, growth, farmers int) error {
	a := s.city(i)
	old, oldFarmers := s.u8(a+20), s.u8(a+21)
	if pop != old {
		if old == 0 || pop < 1 || pop > 25 {
			return fmt.Errorf("city population must be 1–25 thousands; converting outposts is not supported")
		}
		s.put8(a+20, pop)
		s.put8(a+19, min(5, (pop+3)/4))
	}
	if growth != s.i16(a+24) {
		if (old == 0 && (growth < 1 || growth > 9)) || (old != 0 && (growth < -99 || growth > 99)) {
			return fmt.Errorf("invalid growth progress")
		}
		s.put16(a+24, growth)
	}
	if pop != old || farmers != oldFarmers {
		if pop < old && farmers == oldFarmers {
			farmers = min(pop, farmers)
		}
		if farmers < 0 || farmers > pop {
			return fmt.Errorf("farmer count cannot exceed population")
		}
		s.put8(a+21, farmers)
	}
	return nil
}

func (s *save) setBuildings(i int, states [36]int) error {
	a, count, maintenance := s.city(i), 0, 0
	present := func(state int) int {
		if state == 0 || state == 1 {
			return 1
		}
		return 0
	}
	for id := 3; id < len(states); id++ {
		old, state := s.i8(a+31+id), states[id]
		if old == state {
			continue
		}
		if state < -1 || state > 2 || s.u8(a+20) == 0 {
			return fmt.Errorf("invalid building state for this city")
		}
		delta := present(state) - present(old)
		count += delta
		maintenance += delta * upkeep[id]
		s.put8(a+31+id, state)
		if delta > 0 && s.i16(a+28) == id {
			s.put16(a+28, 1) // Trade Goods
			s.put16(a+94, 0)
		}
	}
	if count != 0 {
		s.put8(a+30, min(33, max(0, s.u8(a+30)+count)))
	}
	if maintenance != 0 {
		s.put8(a+97, min(255, max(0, s.u8(a+97)+maintenance)))
	}
	return nil
}

type stack struct {
	point
	Owner int
	Units []int
}

func (s *save) stacks() []stack {
	type key struct {
		point
		owner int
	}
	lookup := make(map[key]int)
	var stacks []stack
	for i := range s.units {
		a := s.unit(i)
		p, owner := s.position(a), s.u8(a+3)
		if !p.valid() || owner > 5 {
			continue
		}
		k := key{p, owner}
		j, ok := lookup[k]
		if !ok {
			j = len(stacks)
			lookup[k] = j
			stacks = append(stacks, stack{point: p, Owner: owner})
		}
		stacks[j].Units = append(stacks[j].Units, i)
	}
	return stacks
}

func (s *save) moveStack(selected int, to point) error {
	if !to.valid() {
		return fmt.Errorf("invalid destination coordinates")
	}
	stacks := s.stacks()
	i := slices.IndexFunc(stacks, func(g stack) bool { return slices.Contains(g.Units, selected) })
	if i < 0 {
		return fmt.Errorf("stack not found")
	}
	g := stacks[i]
	if g.point == to {
		return nil
	}
	for _, i := range g.Units {
		if s.i16(s.unit(i)+20) != 0 {
			return fmt.Errorf("move this stack out of its plane tower in the game first")
		}
	}
	fromTerrain, toTerrain := terrainAt(s.tile(g.point).ID), terrainAt(s.tile(to).ID)
	if fromTerrain.name == "Unknown" || toTerrain.name == "Unknown" || fromTerrain.water != toTerrain.water {
		return fmt.Errorf("relocate a stack to the same surface (land or water)")
	}
	count := len(g.Units)
	for _, other := range stacks {
		if other.point != to {
			continue
		}
		if other.Owner != g.Owner {
			return fmt.Errorf("destination has a hostile stack")
		}
		count += len(other.Units)
	}
	if count > 9 {
		return fmt.Errorf("a stack cannot contain more than nine units")
	}
	for i := range s.cities {
		a := s.city(i)
		if s.position(a+15) == to && s.u8(a+18) != g.Owner {
			return fmt.Errorf("destination has a hostile city")
		}
	}
	for _, i := range g.Units {
		a := s.unit(i)
		copy(s.data[a:], []byte{byte(to.X), byte(to.Y), byte(to.Plane)})
		clear(s.data[a+9 : a+12]) // destination coordinates and current order
		s.put8(a+7, 0)            // finished
		s.put8(a+16, 0)           // move failed
	}
	return nil
}

type hero struct{ Owner, Type, Roster, Stats int }

func (s *save) hero(i int) (hero, bool) {
	a := s.unit(i)
	owner, kind, slot := s.u8(a+3), s.u8(a+5), s.i8(a+6)
	if owner > 5 || kind >= 35 || slot < 0 || slot >= 6 {
		return hero{}, false
	}
	roster := s.wizard(owner) + 118 + slot*28
	return hero{owner, kind, roster, (owner*35 + kind) * 12}, s.i16(roster) == i
}

func (s *save) setExperience(i, value int) error {
	a := s.unit(i)
	if value == s.i16(a+14) {
		return nil
	}
	kind, owner := s.u8(a+5), s.u8(a+3)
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
	s.put16(a+14, value)
	rank := 0
	for i, threshold := range xp {
		if value >= threshold {
			rank = i
		}
	}
	enchantment := s.u32(a + 24)
	if enchantment&0x01000000 != 0 {
		if rank >= 3 {
			s.put32(a+24, enchantment&^0x01000000)
		} else {
			rank = 3
		}
	}
	w := s.wizard(owner)
	if s.i8(w+0x65) > 0 {
		rank++
	}
	if s.u8(w+0x482+0x11) != 0 && s.u8(a+23)&0x20 == 0 {
		rank++
	}
	s.put8(a+12, min(8, rank))
	return nil
}
