package main

// Labels for the fixed DOS unit and city-building IDs.
type option struct {
	Value int
	Label string
}

var units = []string{
	"Brax", "Gunther", "Zaldron", "BShan", "Rakir",
	"Valana", "Bahgtru", "Serena", "Shuri", "Theria",
	"Greyfairer", "Taki", "Reywind", "Malleus", "Tumu",
	"Jaer", "Marcus", "Fang", "Morgana", "Aureus",
	"Shin Bo", "Spyder", "Shalla", "Yramrag", "Mystic X",
	"Aerie", "Deth Stryke", "Elana", "Roland", "Mortu",
	"Alorra", "Sir Harold", "Ravashack", "Warrax", "Torin",
	"Trireme", "Galley", "Catapult", "Warship", "Barbarian Spearmen",
	"Barbarian Swordsmen", "Barbarian Bowmen", "Barbarian Cavalry", "Barbarian Shaman", "Barbarian Settlers",
	"Berserkers", "Beastmen Spearmen", "Beastmen Swordsmen", "Beastmen Halberdiers", "Beastmen Bowmen",
	"Beastmen Priest", "Beastmen Magician", "Beastmen Engineer", "Beastmen Settlers", "Centaur",
	"Manticore", "Minotaur", "Dark Elf Spearmen", "Dark Elf Swordsmen", "Dark Elf Halberdiers",
	"Dark Elf Cavalry", "Dark Elf Priests", "Dark Elf Settlers", "Nightblades", "Warlocks",
	"Nightmares", "Draconian Spearmen", "Draconian Swordsmen", "Draconian Halberdiers", "Draconian Bowmen",
	"Draconian Shaman", "Draconian Magician", "Draconian Engineer", "Draconian Settlers", "Doom Drake",
	"Air Ship", "Dwarf Swordsmen", "Dwarf Halberdiers", "Dwarf Engineer", "Hammerhands",
	"Steam Cannon", "Golem", "Dwarf Settlers", "Gnoll Spearmen", "Gnoll Swordsmen",
	"Gnoll Halberdiers", "Gnoll Bowmen", "Gnoll Settlers", "Wolf Riders", "Halfling Spearmen",
	"Halfling Swordsmen", "Halfling Bowmen", "Halfling Shamans", "Halfling Settlers", "Slingers",
	"High Elf Spearmen", "High Elf Swordsmen", "High Elf Halberdiers", "High Elf Cavalry", "High Elf Magician",
	"High Elf Settlers", "Longbowmen", "Elven Lord", "Pegasai", "High Men Spearmen",
	"High Men Swordsmen", "High Men Bowmen", "High Men Cavalry", "High Men Priest", "High Men Magician",
	"High Men Engineer", "High Men Settlers", "High Men Pikemen", "Paladin", "Klackon Spearmen",
	"Klackon Swordsmen", "Klackon Halberdiers", "Klackon Engineer", "Klackon Settlers", "Stag Beetle",
	"Lizard Spearmen", "Lizard Swordsmen", "Lizard Halberdiers", "Lizard Javelineers", "Lizard Shamans",
	"Lizard Settlers", "Dragon Turtle", "Nomad Spearmen", "Nomad Swordsmen", "Nomad Bowmen",
	"Nomad Priest", "Nomad Magicians", "Nomad Settlers", "Nomad Horsebowemen", "Nomad Pikemen",
	"Nomad Rangers", "Griffin", "Orc Spearmen", "Orc Swordsmen", "Orc Halberdiers",
	"Orc Bowmen", "Orc Cavalry", "Orc Shamans", "Orc Magicians", "Orc Engineers",
	"Orc Settlers", "Wyvern Riders", "Troll Spearmen", "Troll Swordsmen", "Troll Halberdiers",
	"Troll Shamans", "Troll Settlers", "War Trolls", "War Mammoths", "Magic Spirit",
	"Hell Hounds", "Gargoyle", "Fire Giant", "Fire Elemental", "Chaos Spawn",
	"Chimeras", "Doom Bat", "Efreet", "Hydra", "Great Drake",
	"Skeleton", "Ghoul", "Night Stalker", "Were Wolf", "Demon",
	"Wraith", "Shadow Demons", "Death Knights", "Demon Lord", "Zombie",
	"Unicorn", "Guardian Spirit", "Angel", "Arch Angel", "War Bear",
	"Sprites", "Cockatrices", "Basilisk", "Giant Spiders", "Stone Giant",
	"Colossus", "Gorgon", "Earth Elemental", "Behemoth", "Great Wyrm",
	"Floating Island", "Phantom Beast", "Phantom Warrior", "Storm Giant", "Air Elemental",
	"Djinn", "Sky Drake", "Nagas",
}

var buildings = []string{
	"None", "Trade Goods", "Housing", "Barracks", "Armory",
	"Fighters' Guild", "Armorers' Guild", "War College", "Smithy", "Stable",
	"Animists' Guild", "Fantastic Stable", "Shipwrights' Guild", "Shipyard", "Maritime Guild",
	"Sawmill", "Library", "Sages' Guild", "Oracle", "Alchemists' Guild",
	"University", "Wizards' Guild", "Shrine", "Temple", "Parthenon",
	"Cathedral", "Marketplace", "Bank", "Merchants' Guild", "Granary",
	"Farmers' Market", "Foresters' Guild", "Builders' Hall", "Mechanicians' Guild", "Miners' Guild",
	"City Walls",
}

var races = []string{
	"Barbarian", "Beastmen", "Dark Elf", "Draconian", "Dwarf",
	"Gnoll", "Halfling", "High Elf", "High Men", "Klackon",
	"Lizardmen", "Nomad", "Orc", "Troll",
}

var retorts = []string{
	"Alchemy", "Warlord", "Chaos Mastery", "Nature Mastery", "Sorcery Mastery",
	"Infernal Power", "Divine Power", "Sage Master", "Channeler", "Myrran",
	"Archmage", "Mana Focusing", "Node Mastery", "Famous", "Runemaster",
	"Conjurer", "Charismatic", "Artificer",
}

var abilities = []option{
	{0, "Leadership"},
	{1, "Super Leadership"},
	{3, "Legendary"},
	{4, "Super Legendary"},
	{6, "Blademaster"},
	{7, "Super Blademaster"},
	{9, "Armsmaster"},
	{10, "Super Armsmaster"},
	{12, "Constitution"},
	{13, "Super Constitution"},
	{15, "Might"},
	{16, "Super Might"},
	{18, "Arcane Power"},
	{19, "Super Arcane Power"},
	{21, "Sage"},
	{22, "Super Sage"},
	{24, "Prayer Master"},
	{25, "Super Prayer Master"},
	{26, "Super Agility"},
	{27, "Lucky"},
	{28, "Charmed"},
	{29, "Noble"},
	{30, "Female"},
	{31, "Agility"},
}

var resources = []option{
	{0, "None"},
	{1, "Iron Ore"},
	{2, "Coal"},
	{3, "Silver Ore"},
	{4, "Gold Ore"},
	{5, "Gems"},
	{6, "Mithril Ore"},
	{7, "Adamantium Ore"},
	{8, "Quork Crystal"},
	{9, "Crysx Crystal"},
	{64, "Wild Game"},
	{128, "Nightshade"},
}

var planes = []string{"Arcanus", "Myrror"}
var banners = []string{"Blue", "Green", "Purple", "Red", "Yellow"}
var colors = []string{"#6cbdff", "#a3e676", "#d2a6ff", "#ff8f81", "#ffe289", "#ddcbb0"}

func lookup(names []string, index int, fallback string) string {
	if index >= 0 && index < len(names) {
		return names[index]
	}
	return fallback
}

type paint struct {
	id    int
	name  string
	costs [6]int
}

// Movement mode costs for the base variants from TERRSTAT.LBX.
var paints = []paint{
	{0xac, "Grassland", [6]int{2, 2, 2, 6, 2, 255}},
	{0xa3, "Forest", [6]int{4, 4, 2, 4, 4, 255}},
	{0xab, "Hills", [6]int{6, 6, 6, 2, 6, 255}},
	{0xa4, "Mountains", [6]int{255, 8, 8, 2, 8, 255}},
	{0xa6, "Swamp", [6]int{6, 6, 6, 6, 2, 255}},
	{0xa7, "Tundra", [6]int{8, 8, 8, 8, 8, 255}},
	{0xa5, "Desert", [6]int{4, 4, 4, 4, 2, 255}},
}

type terrain struct {
	name, color string
	water       bool
}

var unknownTerrain = terrain{"Unknown", "#665972", false}
var terrainTable = func() [770]terrain {
	var table [770]terrain
	put := func(kind terrain, ranges ...int) {
		for i := 0; i < len(ranges); i += 2 {
			for id := ranges[i]; id <= ranges[i+1]; id++ {
				table[id] = kind
			}
		}
	}
	put(terrain{"Ocean", "#193b58", true}, 0, 0, 0x259, 0x259)
	put(terrain{"Shore", "#316785", true}, 2, 0xa1, 0xc9, 0xe8, 0x1c4, 0x1d3, 0x1d9, 0x258)
	put(terrain{"Lake", "#428aaa", true}, 0x12, 0x12, 0xc5, 0xc8)
	put(terrain{"Grassland", "#80a653", false}, 1, 1, 0xa2, 0xa2, 0xac, 0xad, 0xb4, 0xb4)
	put(terrain{"Forest", "#3b7552", false}, 0xa3, 0xa3, 0xb7, 0xb8)
	put(terrain{"Hills", "#937e47", false}, 0xab, 0xab, 0x113, 0x123)
	put(terrain{"Mountains", "#a99c97", false}, 0xa4, 0xa4, 0x103, 0x112)
	put(terrain{"Swamp", "#4d6c67", false}, 0xa6, 0xa6, 0xb1, 0xb2)
	put(terrain{"Desert", "#cdab68", false}, 0xa5, 0xa5, 0xae, 0xb0, 0x124, 0x1c3)
	put(terrain{"Tundra", "#c4d0c7", false}, 0xa7, 0xa7, 0xb5, 0xb6, 0x25a, 0x2f9)
	put(terrain{"River", "#6aadb0", false}, 0xb9, 0xc4, 0xe9, 0x102, 0x1d4, 0x1d8)
	put(terrain{"Sorcery node", "#a68ceb", false}, 0xa8, 0xa8)
	put(terrain{"Nature node", "#82d366", false}, 0xa9, 0xa9)
	put(terrain{"Chaos node", "#f17063", false}, 0xaa, 0xaa)
	put(terrain{"Volcano", "#a74f4a", false}, 0xb3, 0xb3)
	return table
}()

func terrainAt(id int) terrain {
	if id >= 0 && id < len(terrainTable) && terrainTable[id].name != "" {
		return terrainTable[id]
	}
	return unknownTerrain
}

func paintable(id int) bool {
	name := terrainAt(id).name
	for _, variant := range paints {
		if variant.name == name {
			return true
		}
	}
	return false
}
