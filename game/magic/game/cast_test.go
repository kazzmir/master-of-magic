package game

import (
	"testing"

    "github.com/kazzmir/master-of-magic/game/magic/data"
    "github.com/kazzmir/master-of-magic/game/magic/spellbook"
	"github.com/kazzmir/master-of-magic/game/magic/setup"
	"github.com/kazzmir/master-of-magic/game/magic/terrain"
	herolib "github.com/kazzmir/master-of-magic/game/magic/hero"
	citylib "github.com/kazzmir/master-of-magic/game/magic/city"
	buildinglib "github.com/kazzmir/master-of-magic/game/magic/building"
	"github.com/kazzmir/master-of-magic/game/magic/units"
)

func TestComputeDispelChance(test *testing.T) {
    // No retorts
    expect := func(testName string, dispelChance int, expectedChance int) {
        if (dispelChance != expectedChance) {
            test.Errorf("Test %s: chance is %d, but %d expected", testName, dispelChance, expectedChance)
        }
    }
    playerWithoutRetorts := setup.WizardCustom{Banner: data.BannerRed, Race: data.RaceDraconian}

    expect("No retorts 1", spellbook.ComputeDispelChance(1, 200, data.ChaosMagic, &playerWithoutRetorts), 1)
    expect("No retorts 2", spellbook.ComputeDispelChance(10, 20, data.ChaosMagic, &playerWithoutRetorts), 83)
    expect("No retorts 3", spellbook.ComputeDispelChance(30, 20, data.ChaosMagic, &playerWithoutRetorts), 150)
    expect("No retorts 4", spellbook.ComputeDispelChance(500, 20, data.ChaosMagic, &playerWithoutRetorts), 240)
    expect("No retorts 5", spellbook.ComputeDispelChance(10000, 20, data.ChaosMagic, &playerWithoutRetorts), 249)

    // Archmage
    // playerArchmage := playerlib.MakePlayer(setup.WizardCustom{Banner: data.BannerRed, Race: data.RaceDraconian}, true, 1, 1, make(map[herolib.HeroType]string))
    playerArchmage := setup.WizardCustom{Banner: data.BannerRed, Race: data.RaceDraconian}
    playerArchmage.EnableRetort(data.RetortArchmage)
    playerChaosMastery := setup.WizardCustom{Banner: data.BannerRed, Race: data.RaceDraconian}
    playerChaosMastery.EnableRetort(data.RetortChaosMastery)
    playerArchmageAndChaosMastery := setup.WizardCustom{Banner: data.BannerRed, Race: data.RaceDraconian}
    playerArchmageAndChaosMastery.EnableRetort(data.RetortArchmage)
    playerArchmageAndChaosMastery.EnableRetort(data.RetortChaosMastery)

    for cost := 100; cost <= 1000; cost += 300 {
        // Archmage and Mastery should both double the cost for calculation relative to no-retorts mage.
        expect("Archmage",
                spellbook.ComputeDispelChance(10, cost, data.ChaosMagic, &playerArchmage), 
                spellbook.ComputeDispelChance(10, 2*cost, data.ChaosMagic, &playerWithoutRetorts))
        expect("Chaos Mastery",
                spellbook.ComputeDispelChance(10, cost, data.ChaosMagic, &playerChaosMastery), 
                spellbook.ComputeDispelChance(10, 2*cost, data.ChaosMagic, &playerWithoutRetorts))
        // Archmage and Mastery together should triple the cost for calculation relative to no-retorts mage.
        expect("Archmage and Chaos Mastery",
                spellbook.ComputeDispelChance(10, cost, data.ChaosMagic, &playerArchmageAndChaosMastery), 
                spellbook.ComputeDispelChance(10, 3*cost, data.ChaosMagic, &playerWithoutRetorts))
        // Non-matching realm should make no effect
        expect("Non-matching realm mastery",
                spellbook.ComputeDispelChance(10, cost, data.NatureMagic, &playerChaosMastery), 
                spellbook.ComputeDispelChance(10, cost, data.NatureMagic, &playerWithoutRetorts))
    }
}

func TestCastSummonUnit(test *testing.T) {
    unitNames := []string{
        "Magic Spirit", "Angel", "Arch Angel", "Guardian Spirit",
        "Unicorns", "Basilisk", "Behemoth", "Cockatrices", "Colossus",
        "Earth Elemental", "Giant Spiders", "Gorgons", "Great Wyrm",
        "Sprites", "Stone Giant", "War Bears", "Air Elemental",
        "Djinn", "Nagas", "Phantom Beast", "Phantom Warriors",
        "Sky Drake", "Storm Giant", "Chaos Spawn", "Chimeras", "Doom Bat",
        "Efreet", "Fire Elemental", "Fire Giant", "Gargoyles",
        "Great Drake", "Hell Hounds", "Hydra", "Death Knights",
        "Demon Lord", "Ghouls", "Night Stalker", "Shadow Demons",
        "Skeletons", "Wraiths",
    }

    doTest := func (unitName string) {
        model := MakeGameModel(
            terrain.MakeFakeTerrainData(),
            setup.NewGameSettings{},
            nil, // game settings
            data.PlaneArcanus,
            make(chan GameEvent, 2),
            make(map[int]map[herolib.HeroType]string),
            spellbook.Spells{},
            nil, // artifact pool
            nil, // building infos
            nil, // data provider
        )

        wizardData := setup.WizardCustom{
            // contents probably dont matter
        }

        player := model.AddPlayer(wizardData, true)

        summonCity := citylib.MakeCity("summon city", 23, 19, data.RaceBarbarian, nil, model.GetMap(data.PlaneArcanus), model, player)
        summonCity.AddBuilding(buildinglib.BuildingSummoningCircle)
        player.AddCity(summonCity)

        var eventGroup EventGroup

        model.doCastSpell(player, spellbook.Spell{Name: unitName}, &eventGroup)

        // player should have the unit now

        found := false
        var theUnit units.StackUnit

        for unit := range player.Units() {
            raw := unit.GetRawUnit()
            if raw.GetName() == unitName {
                found = true
                theUnit = unit
                break
            }
        }

        if !found {
            test.Fatalf("Failed to cast summon unit %v", unitName)
        }

        if theUnit.GetX() != summonCity.GetX() || theUnit.GetY() != summonCity.GetY() {
            test.Errorf("Failed to create summon unit at the summoning city. City=%v,%v unit=%v,%v", summonCity.GetX(), summonCity.GetY(), theUnit.GetX(), theUnit.GetY())
        }

    }

    for _, unitName := range unitNames {
        doTest(unitName)
    }
}

func TestCastBless(test *testing.T) {
    gameEvents := make(chan GameEvent, 10)

    model := MakeGameModel(
        terrain.MakeFakeTerrainData(),
        setup.NewGameSettings{},
        nil, // game settings
        data.PlaneArcanus,
        gameEvents,
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )

    wizardData := setup.WizardCustom{
        // contents probably dont matter
    }

    player := model.AddPlayer(wizardData, false)

    theUnit := player.AddUnit(units.MakeOverworldUnitFromUnit(units.BarbarianSpearmen, 10, 12, data.PlaneArcanus, player.Wizard.Banner, player.MakeExperienceInfo(), player.MakeUnitEnchantmentProvider()))
    player.CastingSpellTarget = theUnit

    var eventGroup EventGroup

    model.doCastSpell(player, spellbook.Spell{Name: "Bless"}, &eventGroup)

    if ! theUnit.HasEnchantment(data.UnitEnchantmentBless) {
        test.Errorf("Bless was not applied to the unit")
    }
}
