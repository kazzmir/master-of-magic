// Original unit IDs, in the same order as the DOS loader's unit table.
(() => {
    "use strict";
    const units = [
        "Brax", "Gunther", "Zaldron", "BShan", "Rakir", "Valana", "Bahgtru", "Serena",
        "Shuri", "Theria", "Greyfairer", "Taki", "Reywind", "Malleus", "Tumu", "Jaer",
        "Marcus", "Fang", "Morgana", "Aureus", "Shin Bo", "Spyder", "Shalla", "Yramrag",
        "Mystic X", "Aerie", "Deth Stryke", "Elana", "Roland", "Mortu", "Alorra", "Sir Harold",
        "Ravashack", "Warrax", "Torin", "Trireme", "Galley", "Catapult", "Warship", "Barbarian Spearmen",
        "Barbarian Swordsmen", "Barbarian Bowmen", "Barbarian Cavalry", "Barbarian Shaman", "Barbarian Settlers", "Berserkers", "Beastmen Spearmen", "Beastmen Swordsmen",
        "Beastmen Halberdiers", "Beastmen Bowmen", "Beastmen Priest", "Beastmen Magician", "Beastmen Engineer", "Beastmen Settlers", "Centaur", "Manticore",
        "Minotaur", "Dark Elf Spearmen", "Dark Elf Swordsmen", "Dark Elf Halberdiers", "Dark Elf Cavalry", "Dark Elf Priests", "Dark Elf Settlers", "Nightblades",
        "Warlocks", "Nightmares", "Draconian Spearmen", "Draconian Swordsmen", "Draconian Halberdiers", "Draconian Bowmen", "Draconian Shaman", "Draconian Magician",
        "Draconian Engineer", "Draconian Settlers", "Doom Drake", "Air Ship", "Dwarf Swordsmen", "Dwarf Halberdiers", "Dwarf Engineer", "Hammerhands",
        "Steam Cannon", "Golem", "Dwarf Settlers", "Gnoll Spearmen", "Gnoll Swordsmen", "Gnoll Halberdiers", "Gnoll Bowmen", "Gnoll Settlers",
        "Wolf Riders", "Halfling Spearmen", "Halfling Swordsmen", "Halfling Bowmen", "Halfling Shamans", "Halfling Settlers", "Slingers", "High Elf Spearmen",
        "High Elf Swordsmen", "High Elf Halberdiers", "High Elf Cavalry", "High Elf Magician", "High Elf Settlers", "Longbowmen", "Elven Lord", "Pegasai",
        "High Men Spearmen", "High Men Swordsmen", "High Men Bowmen", "High Men Cavalry", "High Men Priest", "High Men Magician", "High Men Engineer", "High Men Settlers",
        "High Men Pikemen", "Paladin", "Klackon Spearmen", "Klackon Swordsmen", "Klackon Halberdiers", "Klackon Engineer", "Klackon Settlers", "Stag Beetle",
        "Lizard Spearmen", "Lizard Swordsmen", "Lizard Halberdiers", "Lizard Javelineers", "Lizard Shamans", "Lizard Settlers", "Dragon Turtle", "Nomad Spearmen",
        "Nomad Swordsmen", "Nomad Bowmen", "Nomad Priest", "Nomad Magicians", "Nomad Settlers", "Nomad Horsebowemen", "Nomad Pikemen", "Nomad Rangers",
        "Griffin", "Orc Spearmen", "Orc Swordsmen", "Orc Halberdiers", "Orc Bowmen", "Orc Cavalry", "Orc Shamans", "Orc Magicians",
        "Orc Engineers", "Orc Settlers", "Wyvern Riders", "Troll Spearmen", "Troll Swordsmen", "Troll Halberdiers", "Troll Shamans", "Troll Settlers",
        "War Trolls", "War Mammoths", "Magic Spirit", "Hell Hounds", "Gargoyle", "Fire Giant", "Fire Elemental", "Chaos Spawn",
        "Chimeras", "Doom Bat", "Efreet", "Hydra", "Great Drake", "Skeleton", "Ghoul", "Night Stalker",
        "Were Wolf", "Demon", "Wraith", "Shadow Demons", "Death Knights", "Demon Lord", "Zombie", "Unicorn",
        "Guardian Spirit", "Angel", "Arch Angel", "War Bear", "Sprites", "Cockatrices", "Basilisk", "Giant Spiders",
        "Stone Giant", "Colossus", "Gorgon", "Earth Elemental", "Behemoth", "Great Wyrm", "Floating Island", "Phantom Beast",
        "Phantom Warrior", "Storm Giant", "Air Elemental", "Djinn", "Sky Drake", "Nagas",
    ];
    const buildings = [
        "None", "Trade Goods", "Housing", "Barracks", "Armory", "Fighters' Guild",
        "Armorers' Guild", "War College", "Smithy", "Stable", "Animists' Guild",
        "Fantastic Stable", "Shipwrights' Guild", "Shipyard", "Maritime Guild", "Sawmill",
        "Library", "Sages' Guild", "Oracle", "Alchemists' Guild", "University",
        "Wizards' Guild", "Shrine", "Temple", "Parthenon", "Cathedral", "Marketplace",
        "Bank", "Merchants' Guild", "Granary", "Farmers' Market", "Foresters' Guild",
        "Builders' Hall", "Mechanicians' Guild", "Miners' Guild", "City Walls",
    ];
    const races = [
        "Barbarian", "Beastmen", "Dark Elf", "Draconian", "Dwarf", "Gnoll", "Halfling",
        "High Elf", "High Men", "Klackon", "Lizardmen", "Nomad", "Orc", "Troll",
    ];
    const retorts = [
        "Alchemy", "Warlord", "Chaos Mastery", "Nature Mastery", "Sorcery Mastery",
        "Infernal Power", "Divine Power", "Sage Master", "Channeler", "Myrran",
        "Archmage", "Mana Focusing", "Node Mastery", "Famous", "Runemaster", "Conjurer",
        "Charismatic", "Artificer",
    ];
    const abilities = [
        [0, "Leadership"], [1, "Super Leadership"], [3, "Legendary"], [4, "Super Legendary"],
        [6, "Blademaster"], [7, "Super Blademaster"], [9, "Armsmaster"], [10, "Super Armsmaster"],
        [12, "Constitution"], [13, "Super Constitution"], [15, "Might"], [16, "Super Might"],
        [18, "Arcane Power"], [19, "Super Arcane Power"], [21, "Sage"], [22, "Super Sage"],
        [24, "Prayer Master"], [25, "Super Prayer Master"], [26, "Super Agility"], [27, "Lucky"],
        [28, "Charmed"], [29, "Noble"], [30, "Female"], [31, "Agility"],
    ];
    const resources = [
        [0, "None"], [1, "Iron Ore"], [2, "Coal"], [3, "Silver Ore"], [4, "Gold Ore"],
        [5, "Gems"], [6, "Mithril Ore"], [7, "Adamantium Ore"], [8, "Quork Crystal"],
        [9, "Crysx Crystal"], [64, "Wild Game"], [128, "Nightshade"],
    ];
    globalThis.MoMCatalog = {units, buildings, races, retorts, abilities, resources};
})();
