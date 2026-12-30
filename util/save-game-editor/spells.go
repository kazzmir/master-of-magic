package main

// DOS SPELLDAT.LBX spell IDs 1–214, in save-library order. ID zero (None)
// and the unused slots at the end of the 240-byte library are not spells.
var spellNames = [...]string{
	// Nature
	"Earth to Mud", "Resist Elements", "Wall of Stone", "Giant Strength", "Web",
	"War Bears", "Stone Skin", "Water Walking", "Sprites", "Earth Lore",
	"Cracks Call", "Nature's Eye", "Ice Bolt", "Giant Spiders", "Change Terrain",
	"Path Finding", "Cockatrices", "Transmute", "Nature's Cures", "Basilisk",
	"Elemental Armor", "Petrify", "Stone Giant", "Iron Skin", "Ice Storm",
	"Earthquake", "Gorgons", "Move Fortress", "Gaia's Blessing", "Earth Elemental",
	"Regeneration", "Behemoth", "Entangle", "Nature Awareness", "Call Lightning",
	"Colossus", "Earth Gate", "Herb Mastery", "Great Wyrm", "Nature's Wrath",
	// Sorcery
	"Resist Magic", "Dispel Magic True", "Floating Island", "Guardian Wind", "Phantom Warriors",
	"Confusion", "Word of Recall", "Counter Magic", "Nagas", "Psionic Blast",
	"Blur", "Disenchant True", "Vertigo", "Spell Lock", "Enchant Road",
	"Flight", "Wind Mastery", "Spell Blast", "Aura of Majesty", "Phantom Beast",
	"Disjunction True", "Invisiblity", "Wind Walking", "Banish", "Storm Giant",
	"Air Elemental", "Mind Storm", "Stasis", "Magic Immunity", "Haste",
	"Djinn", "Spell Ward", "Creature Binding", "Mass Invisibility", "Great Unsummoning",
	"Spell Binding", "Flying Fortress", "Sky Drake", "Suppress Magic", "Time Stop",
	// Chaos
	"Warp Wood", "Disrupt", "Fire Bolt", "Hell Hounds", "Corruption",
	"Eldritch Weapon", "Wall of Fire", "Shatter", "Warp Creature", "Fire Elemental",
	"Lightning Bolt", "Fire Giant", "Chaos Channels", "Flame Blade", "Gargoyles",
	"Fireball", "Doom Bat", "Raise Volcano", "Immolation", "Chimeras",
	"Warp Lightning", "Metal Fires", "Chaos Spawn", "Doom Bolt", "Magic Vortex",
	"Efreet", "Fire Storm", "Warp Reality", "Flame Strike", "Chaos Rift",
	"Hydra", "Disintegrate", "Meteor Storm", "Great Wasting", "Call Chaos",
	"Chaos Surge", "Doom Mastery", "Great Drake", "Call the Void", "Armageddon",
	// Life
	"Bless", "Star Fires", "Endurance", "Holy Weapon", "Healing",
	"Holy Armor", "Just Cause", "True Light", "Guardian Spirit", "Heroism",
	"True Sight", "Plane Shift", "Resurrection", "Dispel Evil", "Planar Seal",
	"Unicorns", "Raise Dead", "Planar Travel", "Heavenly Light", "Prayer",
	"Lionheart", "Incarnation", "Invulnerability", "Righteousness", "Prosperity",
	"Altar of Battle", "Angel", "Stream of Life", "Mass Healing", "Holy Word",
	"High Prayer", "Inspirations", "Astral Gate", "Holy Arms", "Consecration",
	"Life Force", "Tranquility", "Crusade", "Arch Angel", "Charm of Life",
	// Death
	"Skeletons", "Weakness", "Dark Rituals", "Cloak of Fear", "Black Sleep",
	"Ghouls", "Life Drain", "Terror", "Darkness", "Mana Leak",
	"Drain Power", "Possession", "Lycanthropy", "Black Prayer", "Black Channels",
	"Night Stalker", "Subversion", "Wall of Darkness", "Berserk", "Shadow Demons",
	"Wraith Form", "Wrack", "Evil Presence", "Wraiths", "Cloud of Shadow",
	"Warp Node", "Black Wind", "Zombie Mastery", "Famine", "Cursed Lands",
	"Cruel Unminding", "Word of Death", "Death Knights", "Death Spell", "Animate Dead",
	"Pestilence", "Eternal Night", "Evil Omens", "Death Wish", "Demon Lord",
	// Arcane
	"Magic Spirit", "Dispel Magic", "Summoning Circle", "Disenchant Area", "Recall Hero",
	"Detect Magic", "Enchant Item", "Summon Hero", "Awareness", "Disjunction",
	"Create Artifact", "Summon Champion", "Spell of Mastery", "Spell of Return",
}

var spellRealms = [...]string{"Nature", "Sorcery", "Chaos", "Life", "Death", "Arcane"}

const (
	spellsPerRealm       = 40
	spellKnowable        = 1
	spellKnown           = 2
	wizardSpellLibrary   = 0x264
	wizardResearchSlots  = 0x34
	wizardResearchLeft   = 0x25a
	wizardResearchTarget = 0x262
	researchSlots        = 8
)

type knownSpells [len(spellNames)]bool

func (game *save) knowsSpell(wizard, index int) bool {
	return game.u8(game.wizard(wizard)+wizardSpellLibrary+index) == spellKnown
}

func (game *save) setKnownSpells(wizard int, known knownSpells) {
	offset := game.wizard(wizard)
	var learned [len(spellNames) + 1]bool // Indexed by the one-based DOS spell ID.
	for index, checked := range known {
		if checked == game.knowsSpell(wizard, index) {
			continue // Preserve unknown, knowable, or researchable states unless changed.
		}
		state := spellKnowable // Removed spells can be researched again.
		if checked {
			state = spellKnown
			learned[index+1] = true
		}
		game.put8(offset+wizardSpellLibrary+index, state)
	}
	isNew := func(id int) bool { return id > 0 && id < len(learned) && learned[id] }

	// Don't leave newly learned spells in the list of research choices. The
	// DOS game replenishes the research list when it loads a save.
	var remaining [researchSlots]int
	count, removed := 0, false
	for i := range researchSlots {
		id := game.u16(offset + wizardResearchSlots + 2*i)
		if isNew(id) {
			removed = true
		} else if id != 0 {
			remaining[count] = id
			count++
		}
	}
	if removed {
		for i, id := range remaining {
			game.put16(offset+wizardResearchSlots+2*i, id)
		}
	}
	current := game.i16(offset + wizardResearchTarget)
	if current < 0 {
		current = -current // Some saves have a pending research-selection marker.
	}
	if isNew(current) {
		game.put16(offset+wizardResearchTarget, 0)
		game.put16(offset+wizardResearchLeft, 0)
	}
}
