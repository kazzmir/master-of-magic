package game

import (
	"testing"
    "image"
    "slices"

    "github.com/kazzmir/master-of-magic/game/magic/artifact"
    "github.com/kazzmir/master-of-magic/game/magic/camera"
    "github.com/kazzmir/master-of-magic/game/magic/combat"
    "github.com/kazzmir/master-of-magic/game/magic/data"
    "github.com/kazzmir/master-of-magic/game/magic/maplib"
    "github.com/kazzmir/master-of-magic/game/magic/spellbook"
	"github.com/kazzmir/master-of-magic/game/magic/setup"
	"github.com/kazzmir/master-of-magic/game/magic/terrain"
	uilib "github.com/kazzmir/master-of-magic/game/magic/ui"
	playerlib "github.com/kazzmir/master-of-magic/game/magic/player"
	herolib "github.com/kazzmir/master-of-magic/game/magic/hero"
	citylib "github.com/kazzmir/master-of-magic/game/magic/city"
	buildinglib "github.com/kazzmir/master-of-magic/game/magic/building"
	"github.com/kazzmir/master-of-magic/game/magic/units"
	"github.com/kazzmir/master-of-magic/lib/set"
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
            setup.NewGameSettings{
                LandSize: -1,
            },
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

func TestCastBasicUnitEnchantments(test *testing.T) {
    type enchantmentSpell struct {
        Name string
        Enchantment data.UnitEnchantment
    }

    spells := []enchantmentSpell{
        {"Bless", data.UnitEnchantmentBless},
        {"Heroism", data.UnitEnchantmentHeroism},
        {"Giant Strength", data.UnitEnchantmentGiantStrength},
        {"Lionheart", data.UnitEnchantmentLionHeart},
        {"Immolation", data.UnitEnchantmentImmolation},
        {"Resist Elements", data.UnitEnchantmentResistElements},
        {"Resist Magic", data.UnitEnchantmentResistMagic},
        {"Elemental Armor", data.UnitEnchantmentElementalArmor},
        {"Righteousness", data.UnitEnchantmentRighteousness},
        {"Cloak of Fear", data.UnitEnchantmentCloakOfFear},
        {"True Sight", data.UnitEnchantmentTrueSight},
        {"Flight", data.UnitEnchantmentFlight},
        {"Endurance", data.UnitEnchantmentEndurance},
        {"Holy Armor", data.UnitEnchantmentHolyArmor},
        {"Holy Weapon", data.UnitEnchantmentHolyWeapon},
        {"Invulnerability", data.UnitEnchantmentInvulnerability},
        {"Planar Travel", data.UnitEnchantmentPlanarTravel},
        {"Iron Skin", data.UnitEnchantmentIronSkin},
        {"Path Finding", data.UnitEnchantmentPathFinding},
        {"Regeneration", data.UnitEnchantmentRegeneration},
        {"Stone Skin", data.UnitEnchantmentStoneSkin},
        {"Water Walking", data.UnitEnchantmentWaterWalking},
        {"Guardian Wind", data.UnitEnchantmentGuardianWind},
        {"Invisiblity", data.UnitEnchantmentInvisibility},
        {"Magic Immunity", data.UnitEnchantmentMagicImmunity},
        {"Spell Lock", data.UnitEnchantmentSpellLock},
        {"Wind Walking", data.UnitEnchantmentWindWalking},
        {"Eldritch Weapon", data.UnitEnchantmentEldritchWeapon},
        {"Flame Blade", data.UnitEnchantmentFlameBlade},
        {"Black Channels", data.UnitEnchantmentBlackChannels},
        {"Wraith Form", data.UnitEnchantmentWraithForm},
    }

    makeHasEnchantment := func (enchantment data.UnitEnchantment) func (units.StackUnit) bool {
        return func (unit units.StackUnit) bool {
            return unit.HasEnchantment(enchantment)
        }
    }

    // create a unit, cast the enchantment spell with the unit as a target, expect the unit to have
    // the corresponding enchantment
    doTest := func(spellName string, testUnit func(units.StackUnit) bool) {
        test.Helper()

        gameEvents := make(chan GameEvent, 10)

        model := MakeGameModel(
            terrain.MakeFakeTerrainData(),
            setup.NewGameSettings{
                LandSize: -1,
            },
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

        model.doCastSpell(player, spellbook.Spell{Name: spellName}, &eventGroup)

        if ! testUnit(theUnit) {
            test.Errorf("%v was not applied to the unit", spellName)
        }

    }

    for _, spell := range spells {
        doTest(spell.Name, makeHasEnchantment(spell.Enchantment))
    }

    doTest("Lycanthropy", func (unit units.StackUnit) bool {
        raw := unit.GetRawUnit()
        return raw.Equals(units.WereWolf)
    })

    doTest("Chaos Channels", func (unit units.StackUnit) bool {
        // unit gets one of the three enchantments randomly
        return unit.HasEnchantment(data.UnitEnchantmentChaosChannelsDemonSkin) ||
               unit.HasEnchantment(data.UnitEnchantmentChaosChannelsDemonWings) ||
               unit.HasEnchantment(data.UnitEnchantmentChaosChannelsFireBreath)
    })
}

func TestCastOverlandHolyEnchantments(test *testing.T) {
    model := MakeGameModel(
        terrain.MakeFakeTerrainData(),
        setup.NewGameSettings{LandSize: -1},
        nil, // game settings
        data.PlaneArcanus,
        make(chan GameEvent, 20),
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )
    caster := model.AddPlayer(setup.WizardCustom{Banner: data.BannerBlue}, true)

    for x, scenario := range []struct {
        name string
        base units.Unit
        channeled, undead, want bool
    }{
        {"normal", units.BarbarianSpearmen, false, false, true},
        {"hero", units.HeroRakir, false, false, true},
        {"fantastic", units.Angel, false, false, false},
        {"undead", units.BarbarianSpearmen, false, true, false},
        {"chaos-channeled", units.BarbarianSpearmen, true, false, true},
        {"undead and chaos-channeled", units.BarbarianSpearmen, true, true, false},
    } {
        test.Run(scenario.name, func(test *testing.T) {
            base := units.MakeOverworldUnitFromUnit(scenario.base, x, 0, model.Plane, caster.GetBanner(), caster.MakeExperienceInfo(), caster.MakeUnitEnchantmentProvider())
            var unit units.StackUnit = base
            if scenario.base.Race == data.RaceHero {
                unit = herolib.MakeHero(base, herolib.HeroRakir, "Rakir")
            }
            if scenario.channeled {
                unit.AddEnchantment(data.UnitEnchantmentChaosChannelsDemonSkin)
            }
            if scenario.undead {
                unit.SetUndead()
            }
            caster.AddUnit(unit)

            for _, name := range []string{"Holy Armor", "Holy Weapon"} {
                spell := spellbook.Spell{Name: name, Magic: data.LifeMagic}
                var eventGroup EventGroup
                model.doCastSpell(caster, spell, &eventGroup)
                if len(eventGroup.Events) == 0 {
                    test.Fatalf("%s did not produce a casting event", name)
                }
                target, ok := eventGroup.Events[0].(*GameEventSelectLocationForSpell)
                if !ok || target.LocationType != LocationTypeFriendlyUnit {
                    test.Fatalf("%s did not request a friendly target", name)
                }

                target.SelectedFunc(&NoCastAnimator{}, model, x, 0)
                if got := unit.HasEnchantment(spell.GetUnitEnchantment()); got != scenario.want {
                    test.Errorf("%s applied = %t, want %t", name, got, scenario.want)
                }
            }
        })
    }
}

type NoCastAnimator struct {
}

func (*NoCastAnimator) DoMoveCamera(tileX int, tileY int) {
}

func (*NoCastAnimator) PlaySound(sound int) {
}

func (*NoCastAnimator) DoAddCityEnchantment(city *citylib.City, player *playerlib.Player, spell spellbook.Spell, enchantment data.CityEnchantment) {
}

func (*NoCastAnimator) DoCastOnMap(tileX int, tileY int, animationIndex int, soundIndex int, update UpdateMapFunction) {
}

func (*NoCastAnimator) ShowCityEarthquake(city *citylib.City, player *playerlib.Player, destroyed *set.Set[buildinglib.Building]) {
}

func (*NoCastAnimator) ShowCastNewBuilding(city *citylib.City, player *playerlib.Player, newBuilding buildinglib.Building, name string) {
}

func (*NoCastAnimator) MakeSelectionUI(cornerX int, cornerY int, selectionTitle string, choices []uilib.Selection, canCancel bool) *uilib.UIElementGroup {
    panic("not implemented")
}

func (*NoCastAnimator) Pause() {
}

type TestCastLogic struct {
    model *GameModel
}

func TestCastBasicCityEnchantments(test *testing.T) {
    doTest := func (spellName string, enchantment data.CityEnchantment) {
        test.Helper()

        gameEvents := make(chan GameEvent, 10)

        model := MakeGameModel(
            terrain.MakeFakeTerrainData(),
            setup.NewGameSettings{
                LandSize: -1,
            },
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

        cityX := 23
        cityY := 19

        testCity := citylib.MakeCity("test city", cityX, cityY, data.RaceBarbarian, nil, model.GetMap(data.PlaneArcanus), model, player)
        player.AddCity(testCity)

        var eventGroup EventGroup

        model.doCastSpell(player, spellbook.Spell{Name: spellName}, &eventGroup)

        for _, event := range eventGroup.Events {
            switch event.(type) {
                case *GameEventSelectLocationForSpell:
                    use := event.(*GameEventSelectLocationForSpell)
                    use.SelectedFunc(&NoCastAnimator{}, model, cityX, cityY)
            }
        }

        if ! testCity.HasEnchantment(enchantment) {
            test.Errorf("City does not have enchantment %v", spellName)
        }
    }

    type spellData struct {
        spell string
        enchantment data.CityEnchantment
    }

    spells := []spellData{
        {"Flying Fortress", data.CityEnchantmentFlyingFortress},
        {"Earth Gate", data.CityEnchantmentEarthGate},
        {"Astral Gate", data.CityEnchantmentAstralGate},
        {"Heavenly Light", data.CityEnchantmentHeavenlyLight},
        {"Cloud of Shadow", data.CityEnchantmentCloudOfShadow},
        {"Prosperity", data.CityEnchantmentProsperity},
        // FIXME: also test that consecration removes the negative enchantments
        {"Consecration", data.CityEnchantmentConsecration},
        {"Inspirations", data.CityEnchantmentInspirations},
        {"Gaia's Blessing", data.CityEnchantmentGaiasBlessing},
        {"Nature's Eye", data.CityEnchantmentNaturesEye},
        {"Dark Rituals", data.CityEnchantmentDarkRituals},
        {"Stream of Life", data.CityEnchantmentStreamOfLife},
        {"Altar of Battle", data.CityEnchantmentAltarOfBattle},
        {"Wall of Fire", data.CityEnchantmentWallOfFire},
        {"Wall of Darkness", data.CityEnchantmentWallOfDarkness},

        // curses
        {"Chaos Rift", data.CityEnchantmentChaosRift},
        {"Cursed Lands", data.CityEnchantmentCursedLands},
        {"Famine", data.CityEnchantmentFamine},
        {"Pestilence", data.CityEnchantmentPestilence},
        {"Evil Presence", data.CityEnchantmentEvilPresence},
    }

    for _, spell := range spells {
        doTest(spell.spell, spell.enchantment)
    }
}

func TestCastBasicGlobalEnchantments(test *testing.T) {

    doTest := func (spellName string, enchantment data.Enchantment) {
        test.Helper()

        gameEvents := make(chan GameEvent, 10)

        model := MakeGameModel(
            terrain.MakeFakeTerrainData(),
            setup.NewGameSettings{
                LandSize: -1,
            },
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
        _ = player

        var eventGroup EventGroup

        model.doCastSpell(player, spellbook.Spell{Name: spellName}, &eventGroup)

        for _, event := range eventGroup.Events {
            switch event.(type) {
                case *GameEventCastGlobalEnchantment:
                    cast := event.(*GameEventCastGlobalEnchantment)
                    cast.After()
            }
        }

        if ! model.HasEnchantment(enchantment) {
            test.Errorf("Global enchantment %v failed to cast", spellName)
        }
    }

    type spellData struct {
        spell string
        enchantment data.Enchantment
    }

    spells := []spellData{
        {"Aura of Majesty", data.EnchantmentAuraOfMajesty},
        {"Time Stop", data.EnchantmentTimeStop},
        {"Zombie Mastery", data.EnchantmentZombieMastery},
        {"Evil Omens", data.EnchantmentEvilOmens},
        {"Meteor Storm", data.EnchantmentMeteorStorm},
        {"Doom Mastery", data.EnchantmentDoomMastery},
        {"Chaos Surge", data.EnchantmentChaosSurge},
        {"Wind Mastery", data.EnchantmentWindMastery},
        {"Suppress Magic", data.EnchantmentSuppressMagic},
        {"Nature's Wrath", data.EnchantmentNaturesWrath},
        {"Charm of Life", data.EnchantmentCharmOfLife},
        {"Holy Arms", data.EnchantmentHolyArms},
        {"Planar Seal", data.EnchantmentPlanarSeal},
        {"Herb Mastery", data.EnchantmentHerbMastery},
        {"Awareness", data.EnchantmentAwareness},
        {"Nature Awareness", data.EnchantmentNatureAwareness},
        {"Crusade", data.EnchantmentCrusade},
        {"Just Cause", data.EnchantmentJustCause},
        {"Life Force", data.EnchantmentLifeForce},
        {"Tranquility", data.EnchantmentTranquility},
        {"Armageddon", data.EnchantmentArmageddon},
        {"Great Wasting", data.EnchantmentGreatWasting},
        {"Detect Magic", data.EnchantmentDetectMagic},
        {"Eternal Night", data.EnchantmentEternalNight},
    }

    for _, spell := range spells {
        doTest(spell.spell, spell.enchantment)
    }
}

func TestNaturesWrathGarrisonImmunities(test *testing.T) {
    model := MakeGameModel(
        terrain.MakeFakeTerrainData(),
        setup.NewGameSettings{LandSize: -1},
        nil, // game settings
        data.PlaneArcanus,
        make(chan GameEvent, 10),
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )
    caster := model.AddPlayer(setup.WizardCustom{Banner: data.BannerRed}, false)
    rival := model.AddPlayer(setup.WizardCustom{Banner: data.BannerGreen}, false)
    rival.AddEnchantment(data.EnchantmentNaturesWrath)

    const x, y = 0, 0
    overworld := model.CurrentMap()
    city := caster.AddCity(citylib.MakeCity("target town", x, y, data.RaceBarbarian, nil, overworld, model, caster))
    city.AddBuilding(buildinglib.BuildingGranary)
    addUnit := func(base units.Unit) units.StackUnit {
        return caster.AddUnit(units.MakeOverworldUnitFromUnit(base, x, y, model.Plane, caster.GetBanner(), caster.MakeExperienceInfo(), caster.MakeUnitEnchantmentProvider()))
    }
    ground := addUnit(units.BarbarianSpearmen)
    flying := addUnit(units.Gargoyle)
    nonCorporeal := addUnit(units.BarbarianSpearmen)
    nonCorporeal.AddEnchantment(data.UnitEnchantmentWraithForm)
    if !flying.IsFlying() || nonCorporeal.IsFlying() || !nonCorporeal.HasAbility(data.AbilityNonCorporeal) {
        test.Fatal("expected one flying unit and one non-flying, non-corporeal unit")
    }

    model.maybeDoNaturesWrath(caster, func() int { return 0 })
    if caster.FindStackByUnit(ground) != nil || city.Buildings.Contains(buildinglib.BuildingGranary) {
        test.Error("Nature's Wrath should destroy the vulnerable unit and building on a roll of 0")
    }
    for _, unit := range []units.StackUnit{flying, nonCorporeal} {
        if caster.FindStackByUnit(unit) == nil {
            test.Errorf("Nature's Wrath killed immune garrison unit %s", unit.GetName())
        }
    }
}

func TestCastPlaneShift(test *testing.T) {
    model := MakeGameModel(
        terrain.MakeFakeTerrainData(),
        setup.NewGameSettings{LandSize: -1},
        nil, // game settings
        data.PlaneArcanus,
        make(chan GameEvent, 10),
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )

    const x, y = 0, 0
    for _, plane := range []data.Plane{data.PlaneArcanus, data.PlaneMyrror} {
        model.GetMap(plane).Map.Terrain[x][y] = terrain.TileGrasslands1.Index(plane)
    }

    player := model.AddPlayer(setup.WizardCustom{}, false)
    unit := player.AddUnit(units.MakeOverworldUnitFromUnit(units.BarbarianSpearmen, x, y, data.PlaneArcanus, player.Wizard.Banner, player.MakeExperienceInfo(), player.MakeUnitEnchantmentProvider()))

    var eventGroup EventGroup
    model.doCastSpell(player, spellbook.Spell{Name: "Plane Shift"}, &eventGroup)

    var selection *GameEventSelectLocationForSpell
    for _, event := range eventGroup.Events {
        if target, ok := event.(*GameEventSelectLocationForSpell); ok && target.LocationType == LocationTypeFriendlyUnit {
            selection = target
            break
        }
    }
    if selection == nil {
        test.Fatal("Plane Shift did not request a friendly unit target")
    }

    selection.SelectedFunc(&NoCastAnimator{}, model, x, y)

    if got := unit.GetPlane(); got != data.PlaneMyrror {
        test.Errorf("unit is on %v after Plane Shift, want %v", got, data.PlaneMyrror)
    }
    if gotX, gotY := unit.GetX(), unit.GetY(); gotX != x || gotY != y {
        test.Errorf("unit moved to (%d, %d), want (%d, %d) after Plane Shift", gotX, gotY, x, y)
    }
}

func TestSummonChampionSpellbookPrerequisites(test *testing.T) {
    for _, check := range []struct {
        name string
        hero herolib.HeroType
        realm data.MagicType
        otherRealm data.MagicType
    }{
        {"Mortu", herolib.HeroMortu, data.DeathMagic, data.LifeMagic},
        {"Ravashack", herolib.HeroRavashack, data.DeathMagic, data.LifeMagic},
        {"Roland", herolib.HeroRoland, data.LifeMagic, data.DeathMagic},
        {"Elana", herolib.HeroElana, data.LifeMagic, data.DeathMagic},
    } {
        test.Run(check.name, func(test *testing.T) {
            model := &GameModel{}
            champion := &herolib.Hero{HeroType: check.hero, Status: herolib.StatusAvailable}
            ordinary := &herolib.Hero{HeroType: herolib.HeroRakir, Status: herolib.StatusAvailable}
            caster := &playerlib.Player{HeroPool: map[herolib.HeroType]*herolib.Hero{
                champion.HeroType: champion,
                ordinary.HeroType: ordinary,
            }}
            expectSummon := func(want *herolib.Hero) {
                test.Helper()
                var events EventGroup
                model.doSummonHero(caster, true, &events)
                for _, event := range events.Events {
                    if hire, ok := event.(*GameEventHireHero); ok {
                        if hire.Hero != want {
                            test.Errorf("summoned hero type %v, want %v", hire.Hero.HeroType, want.HeroType)
                        }
                        return
                    }
                }
                test.Error("Summon Champion did not offer a hero")
            }

            expectSummon(ordinary)
            caster.Wizard.Books = []data.WizardBook{{Magic: check.otherRealm, Count: 1}}
            expectSummon(ordinary)
            caster.Wizard.Books = []data.WizardBook{{Magic: check.realm, Count: 1}}
            expectSummon(champion) // Fame remains zero; summoning ignores hiring fame.
        })
    }
}

func TestCastSummonHero(test *testing.T) {
    doTest := func (test *testing.T, spellName string, blockChampions bool, expectChampion bool) {
        test.Helper()

        gameEvents := make(chan GameEvent, 10)

        model := MakeGameModel(
            terrain.MakeFakeTerrainData(),
            setup.NewGameSettings{
                LandSize: -1,
            },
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
        if blockChampions {
            for _, hero := range player.HeroPool {
                if hero.IsChampion() && hero.HeroType != herolib.HeroTorin {
                    hero.SetStatus(herolib.StatusDead)
                }
            }
            player.HeroPool[herolib.HeroWarrax].SetStatus(herolib.StatusEmployed)
            // Torin is still available, but only Incarnation can summon him.
        }

        var eventGroup EventGroup

        model.doCastSpell(player, spellbook.Spell{Name: spellName}, &eventGroup)

        foundSummon := false
        foundHire := false

        for _, event := range eventGroup.Events {
            switch event.(type) {
                case *GameEventSummonHero:
                    summon := event.(*GameEventSummonHero)
                    if summon.Player == player && summon.Champion == expectChampion {
                        foundSummon = true
                    }

                case *GameEventHireHero:
                    hire := event.(*GameEventHireHero)
                    if hire.Player == player && hire.Hero != nil && hire.Hero.IsChampion() == expectChampion && hire.Cost == 0 {
                        foundHire = true
                    }
            }
        }

        if !foundSummon || !foundHire {
            test.Errorf("%v did not cast properly", spellName)
        }
    }

    test.Run("Summon Hero", func(test *testing.T) {
        doTest(test, "Summon Hero", false, false)
    })
    test.Run("Summon Champion prefers champions", func(test *testing.T) {
        doTest(test, "Summon Champion", false, true)
    })
    test.Run("Summon Champion falls back to a regular hero", func(test *testing.T) {
        doTest(test, "Summon Champion", true, false)
    })

    testIncarnation := func() {
        test.Helper()

        gameEvents := make(chan GameEvent, 10)

        model := MakeGameModel(
            terrain.MakeFakeTerrainData(),
            setup.NewGameSettings{
                LandSize: -1,
            },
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
        _ = player

        var eventGroup EventGroup

        model.doCastSpell(player, spellbook.Spell{Name: "Incarnation"}, &eventGroup)

        hiredTorin := false

        for _, event := range eventGroup.Events {
            switch event.(type) {
                case *GameEventHireHero:
                    hire := event.(*GameEventHireHero)
                    if hire.Hero.HeroType == herolib.HeroTorin {
                        hiredTorin = true
                    }
            }
        }

        if ! hiredTorin {
            test.Errorf("Incarnation spell failed")
        }
    }

    testIncarnation()
}

func TestCastSubversion(test *testing.T) {
    model := MakeGameModel(
        terrain.MakeFakeTerrainData(),
        setup.NewGameSettings{LandSize: -1},
        nil, // game settings
        data.PlaneArcanus,
        make(chan GameEvent, 10),
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )
    player := model.AddPlayer(setup.WizardCustom{}, false)

    var eventGroup EventGroup
    model.doCastSpell(player, spellbook.Spell{Name: "Subversion"}, &eventGroup)

    for _, event := range eventGroup.Events {
        if _, ok := event.(*GameEventSubversion); ok {
            return
        }
    }
    test.Fatal("casting Subversion did not produce a GameEventSubversion")
}

func TestCastDeathWish(test *testing.T) {
    model := MakeGameModel(
        terrain.MakeFakeTerrainData(),
        setup.NewGameSettings{LandSize: -1},
        nil, // game settings
        data.PlaneArcanus,
        make(chan GameEvent, 10),
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )
    caster := model.AddPlayer(setup.WizardCustom{Banner: data.BannerBlue}, false)
    enemy := model.AddPlayer(setup.WizardCustom{Banner: data.BannerRed}, false)

    spearmen := units.BarbarianSpearmen
    spearmen.Resistance = 0
    unit := enemy.AddUnit(units.MakeOverworldUnitFromUnit(spearmen, 0, 0, data.PlaneArcanus, enemy.Wizard.Banner, enemy.MakeExperienceInfo(), enemy.MakeUnitEnchantmentProvider()))
    if resistance := combat.GetResistanceFor(unit, data.DeathMagic); resistance != 0 {
        test.Fatalf("enemy unit has Death Magic resistance %d, want 0", resistance)
    }

    var eventGroup EventGroup
    model.doCastSpell(caster, spellbook.Spell{Name: "Death Wish", Magic: data.DeathMagic}, &eventGroup)

    for _, event := range eventGroup.Events {
        cast, ok := event.(*GameEventCastGlobalEnchantment)
        if !ok || cast.Enchantment != data.DeathWish || cast.After == nil {
            continue
        }

        cast.After()
        if enemy.FindStackByUnit(unit) != nil {
            test.Error("Death Wish did not remove the enemy unit with zero Death Magic resistance")
        }
        return
    }
    test.Fatal("casting Death Wish did not produce a global enchantment event with an effect")
}

func TestCastBlackWind(test *testing.T) {
    model := MakeGameModel(
        terrain.MakeFakeTerrainData(),
        setup.NewGameSettings{LandSize: -1},
        nil, // game settings
        data.PlaneArcanus,
        make(chan GameEvent, 10),
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )
    caster := model.AddPlayer(setup.WizardCustom{Banner: data.BannerBlue}, false)
    enemy := model.AddPlayer(setup.WizardCustom{Banner: data.BannerRed}, false)

    const x, y = 0, 0
    overworld := model.GetMap(data.PlaneArcanus)
    overworld.Map.Terrain[x][y] = terrain.TileGrasslands1.Index(data.PlaneArcanus)
    overworld.SetBonus(x, y, data.BonusNightshade)
    city := enemy.AddCity(citylib.MakeCity("protected town", x, y, data.RaceBarbarian, nil, overworld, model, enemy))
    city.AddBuilding(buildinglib.BuildingShrine)
    addSpearmen := func(resistance int, abilities ...data.Ability) units.StackUnit {
        spearmen := units.BarbarianSpearmen
        spearmen.Resistance = resistance
        spearmen.Abilities = abilities
        return enemy.AddUnit(units.MakeOverworldUnitFromUnit(spearmen, x, y, data.PlaneArcanus, enemy.Wizard.Banner, enemy.MakeExperienceInfo(), enemy.MakeUnitEnchantmentProvider()))
    }

    // Black Wind rolls 1–10 against resistance minus 1 and ignores immunities.
    vulnerable := addSpearmen(1, data.MakeAbility(data.AbilityDeathImmunity))
    magicImmune := addSpearmen(1, data.MakeAbility(data.AbilityMagicImmunity))
    resistant := addSpearmen(11)

    var eventGroup EventGroup
    // A zero-cost test spell is guaranteed to fizzle when Nightshade is active.
    model.doCastSpell(caster, spellbook.Spell{Name: "Black Wind", Magic: data.DeathMagic}, &eventGroup)

    for _, event := range eventGroup.Events {
        target, ok := event.(*GameEventSelectLocationForSpell)
        if !ok || target.LocationType != LocationTypeEnemyUnit {
            continue
        }

        target.SelectedFunc(&NoCastAnimator{}, model, x, y)
        for _, unit := range []units.StackUnit{vulnerable, magicImmune, resistant} {
            if enemy.FindStackByUnit(unit) == nil || unit.GetHealth() != unit.GetMaxHealth() {
                test.Fatal("Black Wind hit a garrison protected by Nightshade")
            }
        }

        city.RemoveBuilding(buildinglib.BuildingShrine)
        target.SelectedFunc(&NoCastAnimator{}, model, x, y)
        if enemy.FindStackByUnit(vulnerable) != nil {
            test.Error("Black Wind did not remove the low-resistance unit with Death Immunity")
        }
        if enemy.FindStackByUnit(magicImmune) != nil {
            test.Error("Black Wind did not remove the low-resistance unit with Magic Immunity")
        }
        if enemy.FindStackByUnit(resistant) == nil || resistant.GetHealth() != resistant.GetMaxHealth() {
            test.Error("Black Wind damaged or removed the resistant unit")
        }
        return
    }
    test.Fatal("Black Wind did not request an enemy unit target")
}

func TestCastStasis(test *testing.T) {
    model := MakeGameModel(
        terrain.MakeFakeTerrainData(),
        setup.NewGameSettings{LandSize: -1},
        nil, // game settings
        data.PlaneArcanus,
        make(chan GameEvent, 10),
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )
    caster := model.AddPlayer(setup.WizardCustom{Banner: data.BannerBlue}, false)
    enemy := model.AddPlayer(setup.WizardCustom{Banner: data.BannerRed}, false)

    const x, y = 0, 0
    model.GetMap(data.PlaneArcanus).Map.Terrain[x][y] = terrain.TileGrasslands1.Index(data.PlaneArcanus)
    var targets []units.StackUnit
    for _, kind := range []units.Unit{units.BarbarianSpearmen, units.BarbarianSwordsmen} {
        targets = append(targets, enemy.AddUnit(units.MakeOverworldUnitFromUnit(kind, x, y, data.PlaneArcanus, enemy.Wizard.Banner, enemy.MakeExperienceInfo(), enemy.MakeUnitEnchantmentProvider())))
    }

    var eventGroup EventGroup
    model.doCastSpell(caster, spellbook.Spell{Name: "Stasis", Magic: data.SorceryMagic}, &eventGroup)

    for _, event := range eventGroup.Events {
        target, ok := event.(*GameEventSelectLocationForSpell)
        if !ok || target.LocationType != LocationTypeEnemyUnit {
            continue
        }

        target.SelectedFunc(&NoCastAnimator{}, model, x, y)
        for _, unit := range targets {
            if got := unit.GetBusy(); got != units.BusyStatusStasis {
                test.Errorf("%s has status %v after Stasis, want %v", unit.GetRawUnit().Name, got, units.BusyStatusStasis)
            }
        }
        return
    }
    test.Fatal("Stasis did not request an enemy unit target")
}

func TestCastSpellBinding(test *testing.T) {
    model := MakeGameModel(
        terrain.MakeFakeTerrainData(),
        setup.NewGameSettings{LandSize: -1},
        nil, // game settings
        data.PlaneArcanus,
        make(chan GameEvent, 10),
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )
    caster := model.AddPlayer(setup.WizardCustom{}, false)
    spell := spellbook.Spell{Name: "Spell Binding", Magic: data.SorceryMagic}

    var eventGroup EventGroup
    model.doCastSpell(caster, spell, &eventGroup)

    for _, event := range eventGroup.Events {
        if binding, ok := event.(*GameEventSpellBinding); ok {
            if binding.Player != caster {
                test.Error("Spell Binding event did not carry the caster")
            }
            if binding.Spell != spell {
                test.Errorf("Spell Binding event carried spell %+v, want %+v", binding.Spell, spell)
            }
            return
        }
    }
    test.Fatal("casting Spell Binding did not produce a GameEventSpellBinding")
}

func TestCastGreatUnsummoning(test *testing.T) {
    model := MakeGameModel(
        terrain.MakeFakeTerrainData(),
        setup.NewGameSettings{LandSize: -1},
        nil, // game settings
        data.PlaneArcanus,
        make(chan GameEvent, 10),
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )
    caster := model.AddPlayer(setup.WizardCustom{Banner: data.BannerBlue}, false)
    enemy := model.AddPlayer(setup.WizardCustom{Banner: data.BannerRed}, false)

    const x, y = 0, 0
    for _, plane := range []data.Plane{data.PlaneArcanus, data.PlaneMyrror} {
        model.GetMap(plane).Map.Terrain[x][y] = terrain.TileGrasslands1.Index(plane)
    }
    addUnit := func(owner *playerlib.Player, kind units.Unit, plane data.Plane) *units.OverworldUnit {
        // Make every unit that is eligible for unsummoning fail its resistance roll.
        kind.Resistance = 0
        unit := units.MakeOverworldUnitFromUnit(kind, x, y, plane, owner.Wizard.Banner, owner.MakeExperienceInfo(), owner.MakeUnitEnchantmentProvider())
        owner.AddUnit(unit)
        return unit
    }
    friendlySpirit := addUnit(caster, units.MagicSpirit, data.PlaneArcanus)
    enemySpirit := addUnit(enemy, units.MagicSpirit, data.PlaneMyrror)
    lockedSpirit := addUnit(enemy, units.MagicSpirit, data.PlaneMyrror)
    lockedSpirit.AddEnchantment(data.UnitEnchantmentSpellLock)
    spearmen := addUnit(enemy, units.BarbarianSpearmen, data.PlaneMyrror)

    var eventGroup EventGroup
    model.doCastSpell(caster, spellbook.Spell{Name: "Great Unsummoning", Magic: data.SorceryMagic}, &eventGroup)

    for _, event := range eventGroup.Events {
        cast, ok := event.(*GameEventCastGlobalEnchantment)
        if !ok || cast.Enchantment != data.GreatUnsummoning || cast.After == nil {
            continue
        }

        cast.After()
        if caster.FindStackByUnit(friendlySpirit) != nil {
            test.Error("Great Unsummoning did not remove the caster's Magic Spirit")
        }
        if enemy.FindStackByUnit(enemySpirit) != nil {
            test.Error("Great Unsummoning did not remove the enemy's unprotected Magic Spirit")
        }
        if enemy.FindStackByUnit(lockedSpirit) == nil {
            test.Error("Great Unsummoning removed a Magic Spirit protected by Spell Lock")
        }
        if enemy.FindStackByUnit(spearmen) == nil {
            test.Error("Great Unsummoning removed a normal unit")
        }
        return
    }
    test.Fatal("casting Great Unsummoning did not produce a global enchantment event with an effect")
}

func TestCastNaturesCures(test *testing.T) {
    model := MakeGameModel(
        terrain.MakeFakeTerrainData(),
        setup.NewGameSettings{LandSize: -1},
        nil, // game settings
        data.PlaneArcanus,
        make(chan GameEvent, 10),
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )
    caster := model.AddPlayer(setup.WizardCustom{}, false)

    const x, y = 0, 0
    model.GetMap(data.PlaneArcanus).Map.Terrain[x][y] = terrain.TileGrasslands1.Index(data.PlaneArcanus)
    addWoundedUnit := func(kind units.Unit) *units.OverworldUnit {
        unit := units.MakeOverworldUnitFromUnit(kind, x, y, data.PlaneArcanus, caster.Wizard.Banner, caster.MakeExperienceInfo(), caster.MakeUnitEnchantmentProvider())
        unit.AdjustHealth(-3)
        caster.AddUnit(unit)
        return unit
    }
    spearmen := addWoundedUnit(units.BarbarianSpearmen)
    skeletons := addWoundedUnit(units.Skeleton)
    skeletonHealth := skeletons.GetHealth()

    var eventGroup EventGroup
    model.doCastSpell(caster, spellbook.Spell{Name: "Nature's Cures", Magic: data.NatureMagic}, &eventGroup)

    for _, event := range eventGroup.Events {
        target, ok := event.(*GameEventSelectLocationForSpell)
        if !ok || target.LocationType != LocationTypeFriendlyUnit {
            continue
        }

        target.SelectedFunc(&NoCastAnimator{}, model, x, y)
        if got, want := spearmen.GetHealth(), spearmen.GetMaxHealth(); got != want {
            test.Errorf("spearmen have %d health after Nature's Cures, want full health (%d)", got, want)
        }
        if got := skeletons.GetHealth(); got != skeletonHealth {
            test.Errorf("skeletons have %d health after Nature's Cures, want unchanged health (%d)", got, skeletonHealth)
        }
        return
    }
    test.Fatal("Nature's Cures did not request a friendly unit target")
}

func TestCastResurrection(test *testing.T) {
    model := MakeGameModel(
        terrain.MakeFakeTerrainData(),
        setup.NewGameSettings{LandSize: -1},
        nil, // game settings
        data.PlaneArcanus,
        make(chan GameEvent, 10),
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )
    caster := model.AddPlayer(setup.WizardCustom{}, false)
    brax := caster.HeroPool[herolib.HeroBrax]
    brax.SetStatus(herolib.StatusDead)
    // Torin is summoned by Incarnation and isn't eligible for Resurrection.
    caster.HeroPool[herolib.HeroTorin].SetStatus(herolib.StatusDead)

    spell := spellbook.Spell{Name: "Resurrection", Magic: data.LifeMagic}
    var eventGroup EventGroup
    model.doCastSpell(caster, spell, &eventGroup)

    for _, event := range eventGroup.Events {
        resurrection, ok := event.(*GameEventResurrectHero)
        if !ok {
            continue
        }

        if resurrection.Player != caster || resurrection.Spell != spell {
            test.Error("Resurrection event did not carry the caster and spell")
        }
        if len(resurrection.Heroes) != 1 || resurrection.Heroes[0] != brax {
            test.Error("Resurrection should offer only Brax, not Torin or any living hero")
        }
        return
    }
    test.Fatal("casting Resurrection did not produce a GameEventResurrectHero")
}

func TestCastEarthquake(test *testing.T) {
    model := MakeGameModel(
        terrain.MakeFakeTerrainData(),
        setup.NewGameSettings{LandSize: -1},
        nil, // game settings
        data.PlaneArcanus,
        make(chan GameEvent, 10),
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )
    caster := model.AddPlayer(setup.WizardCustom{Banner: data.BannerBlue}, false)
    enemy := model.AddPlayer(setup.WizardCustom{Banner: data.BannerRed}, false)

    const x, y = 0, 0
    arcanus := model.GetMap(data.PlaneArcanus)
    arcanus.Map.Terrain[x][y] = terrain.TileGrasslands1.Index(data.PlaneArcanus)
    city := citylib.MakeCity("enemy city", x, y, data.RaceBarbarian, nil, arcanus, model, enemy)
    city.AddBuilding(buildinglib.BuildingParthenon)
    enemy.AddCity(city)

    garrison := enemy.AddUnit(units.MakeOverworldUnitFromUnit(units.BarbarianSpearmen, x, y, data.PlaneArcanus, enemy.GetBanner(), enemy.MakeExperienceInfo(), enemy.MakeUnitEnchantmentProvider()))
    casterUnit := caster.AddUnit(units.MakeOverworldUnitFromUnit(units.BarbarianSpearmen, x, y, data.PlaneArcanus, caster.GetBanner(), caster.MakeExperienceInfo(), caster.MakeUnitEnchantmentProvider()))

    var eventGroup EventGroup
    model.doCastSpell(caster, spellbook.Spell{Name: "Earthquake", Magic: data.NatureMagic}, &eventGroup)

    for _, event := range eventGroup.Events {
        target, ok := event.(*GameEventSelectLocationForSpell)
        if !ok || target.LocationType != LocationTypeEnemyCity {
            continue
        }

        // Buildings collapse at 15% and ground units die at 25% per quake.
        const attempts = 256
        animator := &NoCastAnimator{}
        for range attempts {
            target.SelectedFunc(animator, model, x, y)
            if caster.FindStackByUnit(casterUnit) == nil {
                test.Fatal("Earthquake killed a unit belonging to the caster instead of the city owner")
            }
            if !city.Buildings.Contains(buildinglib.BuildingParthenon) && enemy.FindStackByUnit(garrison) == nil {
                return
            }
        }
        test.Fatalf("Earthquake did not destroy both the Parthenon and the enemy garrison after %d attempts", attempts)
    }
    test.Fatal("Earthquake did not request an enemy city target")
}

func TestCastIceStorm(test *testing.T) {
    testCastStorm(test, spellbook.Spell{Name: "Ice Storm", Magic: data.NatureMagic})
}

func TestCastFireStorm(test *testing.T) {
    testCastStorm(test, spellbook.Spell{Name: "Fire Storm", Magic: data.ChaosMagic})
}

func testCastStorm(test *testing.T, spell spellbook.Spell) {
    test.Helper()

    model := MakeGameModel(
        terrain.MakeFakeTerrainData(),
        setup.NewGameSettings{LandSize: -1},
        nil, // game settings
        data.PlaneArcanus,
        make(chan GameEvent, 10),
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )
    caster := model.AddPlayer(setup.WizardCustom{Banner: data.BannerBlue}, false)
    enemy := model.AddPlayer(setup.WizardCustom{Banner: data.BannerRed}, false)

    const x, y = 0, 0
    for _, plane := range []data.Plane{data.PlaneArcanus, data.PlaneMyrror} {
        model.GetMap(plane).Map.Terrain[x][y] = terrain.TileGrasslands1.Index(plane)
    }
    spearmen := units.BarbarianSpearmen
    spearmen.Defense = 0
    addWoundedUnit := func(plane data.Plane) units.StackUnit {
        unit := units.MakeOverworldUnitFromUnit(spearmen, x, y, plane, enemy.Wizard.Banner, enemy.MakeExperienceInfo(), enemy.MakeUnitEnchantmentProvider())
        unit.AdjustHealth(1 - unit.GetHealth())
        return enemy.AddUnit(unit)
    }
    first := addWoundedUnit(data.PlaneArcanus)
    second := addWoundedUnit(data.PlaneArcanus)
    untargeted := addWoundedUnit(data.PlaneMyrror)

    var eventGroup EventGroup
    model.doCastSpell(caster, spell, &eventGroup)

    for _, event := range eventGroup.Events {
        target, ok := event.(*GameEventSelectLocationForSpell)
        if !ok || target.LocationType != LocationTypeEnemyUnit {
            continue
        }

        // A single hit kills each wounded unit, but all attack rolls can miss.
        const attempts = 32
        animator := &NoCastAnimator{}
        for range attempts {
            target.SelectedFunc(animator, model, x, y)
            if enemy.FindStackByUnit(first) == nil && enemy.FindStackByUnit(second) == nil {
                if enemy.FindStackByUnit(untargeted) == nil || untargeted.GetHealth() != 1 {
                    test.Errorf("%s damaged an untargeted unit on Myrror", spell.Name)
                }
                return
            }
        }
        test.Fatalf("%s did not remove both wounded units in the targeted stack after %d attempts", spell.Name, attempts)
    }
    test.Fatalf("%s did not request an enemy unit target", spell.Name)
}

func TestCastDisjunction(test *testing.T) {
    for _, spell := range []spellbook.Spell{
        {Name: "Disjunction", Magic: data.ArcaneMagic},
        {Name: "Disjunction True", Magic: data.SorceryMagic},
    } {
        test.Run(spell.Name, func(test *testing.T) {
            model := MakeGameModel(
                terrain.MakeFakeTerrainData(),
                setup.NewGameSettings{LandSize: -1},
                nil, // game settings
                data.PlaneArcanus,
                make(chan GameEvent, 10),
                make(map[int]map[herolib.HeroType]string),
                spellbook.Spells{},
                nil, // artifact pool
                nil, // building infos
                nil, // data provider
            )
            caster := model.AddPlayer(setup.WizardCustom{}, false)

            var eventGroup EventGroup
            model.doCastSpell(caster, spell, &eventGroup)

            for _, event := range eventGroup.Events {
                if disjunction, ok := event.(*GameEventDisjunctionUI); ok {
                    if disjunction.Player != caster {
                        test.Error("Disjunction event did not carry the caster")
                    }
                    if disjunction.Spell != spell {
                        test.Errorf("Disjunction event carried spell %+v, want %+v", disjunction.Spell, spell)
                    }
                    return
                }
            }
            test.Fatalf("casting %s did not produce a GameEventDisjunctionUI", spell.Name)
        })
    }
}

func TestCastEarthLore(test *testing.T) {
    terrainData := terrain.MakeFakeTerrainData()
    terrainData.Images[0] = image.NewRGBA(image.Rect(0, 0, 20, 18))
    model := MakeGameModel(
        terrainData,
        setup.NewGameSettings{LandSize: -1},
        nil, // game settings
        data.PlaneMyrror,
        make(chan GameEvent, 10),
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )

    const size = 24
    for _, plane := range []data.Plane{data.PlaneArcanus, data.PlaneMyrror} {
        model.GetMap(plane).Map = terrain.MakeMap(size, size)
    }
    caster := model.AddPlayer(setup.WizardCustom{}, false)
    game := Game{Model: model, Camera: camera.MakeCameraAt(2, 7)}

    // The center of the visible viewport is below the center of the map draw area
    // because the top of the screen is covered by the menu.
    const x, y = 2, 8
    centerX, centerY := game.overworldViewportCenterTile()
    if centerX != x || centerY != y {
        test.Fatalf("viewport center = (%d, %d), want (%d, %d)", centerX, centerY, x, y)
    }

    var eventGroup EventGroup
    model.doCastSpell(caster, spellbook.Spell{Name: "Earth Lore", Magic: data.NatureMagic}, &eventGroup)

    for _, event := range eventGroup.Events {
        target, ok := event.(*GameEventSelectLocationForSpell)
        if !ok || target.LocationType != LocationTypeViewport {
            continue
        }

        fog := caster.GetFog(data.PlaneMyrror)
        fog[x][y] = data.FogTypeVisible
        target.SelectedFunc(&NoCastAnimator{}, model, centerX, centerY)
        for tileX := range size {
            for tileY := range size {
                want := data.FogTypeUnexplored
                // X spans [-5, 9), wrapping to the right edge. Y spans [2, 14).
                if (tileX >= 19 || tileX < 9) && tileY >= 2 && tileY < 14 {
                    want = data.FogTypeExplored
                }
                if tileX == x && tileY == y {
                    want = data.FogTypeVisible
                }
                if got := fog.GetFog(tileX, tileY); got != want {
                    test.Errorf("Myrror fog at (%d, %d) after Earth Lore = %v, want %v", tileX, tileY, got, want)
                }
                if got := caster.GetFog(data.PlaneArcanus).GetFog(tileX, tileY); got != data.FogTypeUnexplored {
                    test.Errorf("Earth Lore changed fog on Arcanus at (%d, %d)", tileX, tileY)
                }
            }
        }

        target.SelectedFunc(&NoCastAnimator{}, model, centerX, 0)
        caster.UpdateFogVisibility()
        if got := fog.GetFog(19, 0); got != data.FogTypeExplored {
            test.Errorf("Earth Lore did not explore the wrapped tile at the northern edge: %v", got)
        }
        if got := fog.GetFog(19, size - 1); got != data.FogTypeUnexplored {
            test.Errorf("Earth Lore wrapped vertically: southern tile fog = %v", got)
        }
        return
    }
    test.Fatal("Earth Lore did not request a viewport target")
}

func TestCastCallTheVoid(test *testing.T) {
    model := MakeGameModel(
        terrain.MakeFakeTerrainData(),
        setup.NewGameSettings{LandSize: -1},
        nil, // game settings
        data.PlaneArcanus,
        make(chan GameEvent, 10),
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )
    caster := model.AddPlayer(setup.WizardCustom{Banner: data.BannerBlue}, false)
    enemy := model.AddPlayer(setup.WizardCustom{Banner: data.BannerRed}, false)

    const x, y = 0, 0
    const population = 4000
    arcanus := model.GetMap(data.PlaneArcanus)
    arcanus.Map.Terrain[x][y] = terrain.TileGrasslands1.Index(data.PlaneArcanus)
    city := citylib.MakeCity("enemy city", x, y, data.RaceBarbarian, nil, arcanus, model, enemy)
    city.Population = population
    city.AddBuilding(buildinglib.BuildingGranary)
    enemy.AddCity(city)
    garrison := enemy.AddUnit(units.MakeOverworldUnitFromUnit(units.BarbarianSpearmen, x, y, data.PlaneArcanus, enemy.Wizard.Banner, enemy.MakeExperienceInfo(), enemy.MakeUnitEnchantmentProvider()))

    var eventGroup EventGroup
    model.doCastSpell(caster, spellbook.Spell{Name: "Call the Void", Magic: data.ChaosMagic}, &eventGroup)

    for _, event := range eventGroup.Events {
        target, ok := event.(*GameEventSelectLocationForSpell)
        if !ok || target.LocationType != LocationTypeEnemyCity {
            continue
        }

        // Damage and corruption are rolled independently and can miss on any one cast.
        const attempts = 64
        animator := &NoCastAnimator{}
        for range attempts {
            target.SelectedFunc(animator, model, x, y)
            if city.Population < population &&
               !city.Buildings.Contains(buildinglib.BuildingGranary) &&
               enemy.FindStackByUnit(garrison) == nil && arcanus.HasCorruption(x, y) {
                if city.Population < 1000 {
                    test.Errorf("Call the Void left %d people, want at least one citizen", city.Population)
                }
                return
            }
        }
        test.Fatalf("Call the Void did not cause all expected effects after %d attempts: population=%d, granary remains=%t, garrison remains=%t, corrupted=%t",
            attempts, city.Population, city.Buildings.Contains(buildinglib.BuildingGranary), enemy.FindStackByUnit(garrison) != nil, arcanus.HasCorruption(x, y))
    }
    test.Fatal("Call the Void did not request an enemy city target")
}

func TestCastChangeTerrain(test *testing.T) {
    for _, scenario := range []struct {
        name string
        start terrain.Tile
        want terrain.TerrainType
        animator CastAnimator
    }{
        {"desert to grass", terrain.TileAllDesert1, terrain.Grass, &NoCastAnimator{}},
        {"forest to grass", terrain.TileForest1, terrain.Grass, &NoCastAnimator{}},
        {"hill to grass", terrain.TileHills1, terrain.Grass, &NoCastAnimator{}},
        {"swamp to grass", terrain.TileSwamp1, terrain.Grass, &NoCastAnimator{}},
        {"grass to forest", terrain.TileGrasslands1, terrain.Forest, &NoCastAnimator{}},
        {"mountain to hill", terrain.TileMountain1, terrain.Hill, &NoCastAnimator{}},
        {"volcano to mountain", terrain.TileVolcano, terrain.Mountain, &NoCastAnimator{}},
    } {
        test.Run(scenario.name, func(test *testing.T) {
            model := MakeGameModel(
                terrain.MakeFakeTerrainData(),
                setup.NewGameSettings{LandSize: -1},
                nil, // game settings
                data.PlaneArcanus,
                make(chan GameEvent, 10),
                make(map[int]map[herolib.HeroType]string),
                spellbook.Spells{},
                nil, // artifact pool
                nil, // building infos
                nil, // data provider
            )
            caster := model.AddPlayer(setup.WizardCustom{}, false)

            const x, y = 0, 0
            arcanus := model.CurrentMap()
            if scenario.start.TerrainType() == terrain.Volcano {
                arcanus.SetVolcano(x, y, caster)
            } else {
                arcanus.Map.Terrain[x][y] = scenario.start.Index(arcanus.Plane)
            }

            var eventGroup EventGroup
            model.doCastSpell(caster, spellbook.Spell{Name: "Change Terrain", Magic: data.NatureMagic}, &eventGroup)

            for _, event := range eventGroup.Events {
                target, ok := event.(*GameEventSelectLocationForSpell)
                if !ok || target.LocationType != LocationTypeChangeTerrain {
                    continue
                }

                // Grass would turn into forest and then back into grass if the effect ran twice.
                target.SelectedFunc(scenario.animator, model, x, y)
                if got := arcanus.GetTile(x, y).Tile.TerrainType(); got != scenario.want {
                    test.Errorf("terrain after Change Terrain = %v, want %v", got, scenario.want)
                }
                if scenario.start.TerrainType() == terrain.Volcano && arcanus.HasVolcano(x, y) {
                    test.Error("Change Terrain did not remove the volcano")
                }
                return
            }
            test.Fatal("Change Terrain did not request a terrain target")
        })
    }
}

type mapFramesCastAnimator struct {
    NoCastAnimator
    frames int
}

func (animator *mapFramesCastAnimator) DoCastOnMap(tileX int, tileY int, animationIndex int, soundIndex int, update UpdateMapFunction) {
    for frame := range animator.frames {
        update(tileX, tileY, frame)
    }
}

func TestCastTransmute(test *testing.T) {
    model := MakeGameModel(
        terrain.MakeFakeTerrainData(),
        setup.NewGameSettings{LandSize: -1},
        nil, // game settings
        data.PlaneMyrror,
        make(chan GameEvent, 20),
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )
    caster := model.AddPlayer(setup.WizardCustom{}, false)

    const x, y = 0, 0
    myrror := model.CurrentMap()
    myrror.Map.Terrain[x][y] = terrain.TileMountain1.Index(myrror.Plane)

    for _, scenario := range []struct {
        from, want data.BonusType
    }{
        {data.BonusCoal, data.BonusGem},
        {data.BonusGem, data.BonusCoal},
        {data.BonusIronOre, data.BonusGoldOre},
        {data.BonusGoldOre, data.BonusIronOre},
        {data.BonusSilverOre, data.BonusMithrilOre},
        {data.BonusMithrilOre, data.BonusSilverOre},
    } {
        test.Run(scenario.from.String(), func(test *testing.T) {
            for _, mode := range []struct {
                name string
                animator CastAnimator
            }{
                {"no animation", &NoCastAnimator{}},
                {"animation callback", &mapFramesCastAnimator{frames: 7}},
            } {
                test.Run(mode.name, func(test *testing.T) {
                    myrror.SetBonus(x, y, scenario.from)
                    var eventGroup EventGroup
                    model.doCastSpell(caster, spellbook.Spell{Name: "Transmute", Magic: data.NatureMagic}, &eventGroup)

                    for _, event := range eventGroup.Events {
                        target, ok := event.(*GameEventSelectLocationForSpell)
                        if !ok || target.LocationType != LocationTypeTransmute {
                            continue
                        }

                        // Each conversion is reversible, so applying it twice would restore the original bonus.
                        target.SelectedFunc(mode.animator, model, x, y)
                        if got := myrror.GetBonusTile(x, y); got != scenario.want {
                            test.Errorf("bonus after Transmute = %v, want %v", got, scenario.want)
                        }
                        return
                    }
                    test.Fatal("Transmute did not request a mineral target")
                })
            }
        })
    }
}

func TestCastRaiseVolcano(test *testing.T) {
    for _, mode := range []struct {
        name string
        animator CastAnimator
    }{
        {"no animation", &NoCastAnimator{}},
    } {
        test.Run(mode.name, func(test *testing.T) {
            model := MakeGameModel(
                terrain.MakeFakeTerrainData(),
                setup.NewGameSettings{LandSize: -1},
                nil, // game settings
                data.PlaneArcanus,
                make(chan GameEvent, 10),
                make(map[int]map[herolib.HeroType]string),
                spellbook.Spells{},
                nil, // artifact pool
                nil, // building infos
                nil, // data provider
            )
            caster := model.AddPlayer(setup.WizardCustom{}, false)

            const x, y = 0, 0
            arcanus := model.CurrentMap()
            arcanus.Map.Terrain[x][y] = terrain.TileMountain1.Index(arcanus.Plane)
            arcanus.SetBonus(x, y, data.BonusGoldOre)

            var eventGroup EventGroup
            model.doCastSpell(caster, spellbook.Spell{Name: "Raise Volcano", Magic: data.ChaosMagic}, &eventGroup)

            for _, event := range eventGroup.Events {
                target, ok := event.(*GameEventSelectLocationForSpell)
                if !ok || target.LocationType != LocationTypeRaiseVolcano {
                    continue
                }

                target.SelectedFunc(mode.animator, model, x, y)
                if got := arcanus.GetTile(x, y).Tile.TerrainType(); got != terrain.Volcano {
                    test.Errorf("terrain after Raise Volcano = %v, want %v", got, terrain.Volcano)
                }
                if got := arcanus.GetBonusTile(x, y); got != data.BonusNone {
                    test.Errorf("bonus after Raise Volcano = %v, want none", got)
                }
                if got := len(arcanus.GetCastedVolcanoes(caster)); got != 1 {
                    test.Errorf("caster owns %d volcanoes after Raise Volcano, want 1", got)
                }
                return
            }
            test.Fatal("Raise Volcano did not request a volcano target")
        })
    }
}

func TestCastCorruption(test *testing.T) {
    for _, scenario := range []struct {
        name string
        warded bool
    }{
        {"unprotected city", false},
        {"city with Chaos Ward", true},
    } {
        test.Run(scenario.name, func(test *testing.T) {
            model := MakeGameModel(
                terrain.MakeFakeTerrainData(),
                setup.NewGameSettings{LandSize: -1},
                nil, // game settings
                data.PlaneArcanus,
                make(chan GameEvent, 10),
                make(map[int]map[herolib.HeroType]string),
                spellbook.Spells{},
                nil, // artifact pool
                nil, // building infos
                nil, // data provider
            )
            caster := model.AddPlayer(setup.WizardCustom{Banner: data.BannerBlue}, false)
            enemy := model.AddPlayer(setup.WizardCustom{Banner: data.BannerRed}, false)

            const x, y = 0, 0
            for _, plane := range []data.Plane{data.PlaneArcanus, data.PlaneMyrror} {
                model.GetMap(plane).Map.Terrain[x][y] = terrain.TileGrasslands1.Index(plane)
            }
            arcanus := model.CurrentMap()
            city := citylib.MakeCity("enemy city", x, y, data.RaceBarbarian, nil, arcanus, model, enemy)
            if scenario.warded {
                city.AddEnchantment(data.CityEnchantmentChaosWard, enemy.Wizard.Banner)
            }
            enemy.AddCity(city)

            var eventGroup EventGroup
            model.doCastSpell(caster, spellbook.Spell{Name: "Corruption", Magic: data.ChaosMagic}, &eventGroup)

            for _, event := range eventGroup.Events {
                target, ok := event.(*GameEventSelectLocationForSpell)
                if !ok || target.LocationType != LocationTypeLand {
                    continue
                }

                target.SelectedFunc(&NoCastAnimator{}, model, x, y)
                if got, want := arcanus.HasCorruption(x, y), !scenario.warded; got != want {
                    test.Errorf("target tile corrupted = %t, want %t", got, want)
                }
                if model.GetMap(data.PlaneMyrror).HasCorruption(x, y) {
                    test.Error("Corruption affected the tile on the other plane")
                }
                return
            }
            test.Fatal("Corruption did not request a land target")
        })
    }
}

func TestCastWarpNode(test *testing.T) {
    settings := setup.NewGameSettings{LandSize: -1, Magic: data.MagicSettingNormal, Difficulty: data.DifficultyAverage}
    model := MakeGameModel(
        terrain.MakeFakeTerrainData(),
        settings,
        nil, // game settings
        data.PlaneMyrror,
        make(chan GameEvent, 10),
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )
    caster := model.AddPlayer(setup.WizardCustom{Banner: data.BannerBlue}, false)
    enemy := model.AddPlayer(setup.WizardCustom{Banner: data.BannerRed}, false)

    var eventGroup EventGroup
    model.doCastSpell(caster, spellbook.Spell{Name: "Warp Node", Magic: data.DeathMagic}, &eventGroup)

    for _, event := range eventGroup.Events {
        target, ok := event.(*GameEventSelectLocationForSpell)
        if !ok || target.LocationType != LocationTypeEnemyMeldedNode {
            continue
        }

        for _, scenario := range []struct {
            name string
            owner maplib.Wizard
            wantWarp bool
        }{
            {"unowned", nil, false},
            {"owned by caster", caster, false},
            {"owned by rival", enemy, true},
        } {
            test.Run(scenario.name, func(test *testing.T) {
                const x, y = 0, 0
                node := model.CurrentMap().CreateNode(x, y, maplib.MagicNodeNature, model.Plane, settings.Magic, settings.Difficulty)
                if scenario.owner != nil && !node.Meld(scenario.owner, units.MagicSpirit) {
                    test.Fatal("could not meld the test node to its owner")
                }

                target.SelectedFunc(&NoCastAnimator{}, model, x, y)
                if node.Warped != scenario.wantWarp {
                    test.Errorf("node warped = %t, want %t", node.Warped, scenario.wantWarp)
                }
                if node.MeldingWizard != scenario.owner {
                    test.Error("Warp Node changed the node's melding wizard")
                }
                if scenario.wantWarp {
                    if node.WarpedOwner != caster {
                        test.Error("Warp Node did not record the caster")
                    }
                    if got := node.GetPower(1); got != -5 {
                        test.Errorf("warped node power = %v, want -5", got)
                    }
                } else if node.WarpedOwner != nil {
                    test.Error("Warp Node recorded a caster on an invalid target")
                }
            })
        }
        return
    }
    test.Fatal("Warp Node did not request an enemy melded node target")
}

func TestCastDisenchantArea(test *testing.T) {
    for _, spell := range []spellbook.Spell{
        {Name: "Disenchant Area", Magic: data.ArcaneMagic, CastCost: 10},
        {Name: "Disenchant True", Magic: data.SorceryMagic, CastCost: 10},
    } {
        test.Run(spell.Name, func(test *testing.T) {
            // Zero-cost enchantments make dispelling guaranteed instead of depending on a roll.
            allSpells := spellbook.SpellsFromArray([]spellbook.Spell{
                {Name: data.CityEnchantmentProsperity.SpellName(), Magic: data.LifeMagic},
                {Name: data.CityEnchantmentFamine.SpellName(), Magic: data.DeathMagic},
                {Name: data.UnitEnchantmentBless.SpellName(), Magic: data.LifeMagic},
            })
            model := MakeGameModel(
                terrain.MakeFakeTerrainData(),
                setup.NewGameSettings{LandSize: -1},
                nil, // game settings
                data.PlaneArcanus,
                make(chan GameEvent, 10),
                make(map[int]map[herolib.HeroType]string),
                allSpells,
                nil, // artifact pool
                nil, // building infos
                nil, // data provider
            )
            caster := model.AddPlayer(setup.WizardCustom{Banner: data.BannerBlue}, false)
            enemy := model.AddPlayer(setup.WizardCustom{Banner: data.BannerRed}, false)

            const x, y = 0, 0
            arcanus := model.CurrentMap()
            arcanus.Map.Terrain[x][y] = terrain.TileGrasslands1.Index(arcanus.Plane)
            city := citylib.MakeCity("enemy city", x, y, data.RaceBarbarian, nil, arcanus, model, enemy)
            city.AddEnchantment(data.CityEnchantmentProsperity, enemy.Wizard.Banner)
            city.AddEnchantment(data.CityEnchantmentFamine, caster.Wizard.Banner)
            city.AddEnchantment(data.CityEnchantmentFamine, enemy.Wizard.Banner)
            enemy.AddCity(city)
            unit := units.MakeOverworldUnitFromUnit(units.BarbarianSpearmen, x, y, arcanus.Plane, enemy.Wizard.Banner, enemy.MakeExperienceInfo(), enemy.MakeUnitEnchantmentProvider())
            unit.AddEnchantment(data.UnitEnchantmentBless)
            unit.AddEnchantment(data.UnitEnchantmentChaosChannelsDemonWings)
            enemy.AddUnit(unit)

            var eventGroup EventGroup
            model.doCastSpell(caster, spell, &eventGroup)

            for _, event := range eventGroup.Events {
                target, ok := event.(*GameEventSelectLocationForSpell)
                if !ok || target.LocationType != LocationTypeDisenchant {
                    continue
                }

                target.SelectedFunc(&NoCastAnimator{}, model, x, y)
                if city.HasEnchantment(data.CityEnchantmentProsperity) {
                    test.Error("enemy city's Prosperity enchantment was not dispelled")
                }
                if unit.HasEnchantment(data.UnitEnchantmentBless) {
                    test.Error("enemy unit's Bless enchantment was not dispelled")
                }
                if !unit.HasEnchantment(data.UnitEnchantmentChaosChannelsDemonWings) {
                    test.Error("Chaos Channels was dispelled")
                }
                if city.Enchantments.Contains(citylib.Enchantment{Enchantment: data.CityEnchantmentFamine, Owner: enemy.GetBanner()}) {
                    test.Error("the enemy's Famine enchantment was not dispelled")
                }
                if !city.HasEnchantment(data.CityEnchantmentFamine) {
                    test.Error("the caster's Famine enchantment was dispelled")
                }
                return
            }
            test.Fatalf("%s did not request a disenchant target", spell.Name)
        })
    }
}

func TestDisenchantTileRolls(test *testing.T) {
    allSpells := spellbook.SpellsFromArray([]spellbook.Spell{
        {Name: "Spell Lock", Magic: data.SorceryMagic, CastCost: 100, Eligibility: spellbook.EligibilityOverlandOnly},
        {Name: "Invisiblity", Magic: data.SorceryMagic, CastCost: 15, Eligibility: spellbook.EligibilityBoth},
        {Name: "Warp Node", Magic: data.DeathMagic, CastCost: 75, Eligibility: spellbook.EligibilityOverlandOnly},
    })
    settings := setup.NewGameSettings{LandSize: -1}
    model := MakeGameModel(terrain.MakeFakeTerrainData(), settings, nil, data.PlaneArcanus, make(chan GameEvent, 10), nil, allSpells, nil, nil, nil)
    caster := model.AddPlayer(setup.WizardCustom{Banner: data.BannerBlue}, false)
    enemy := model.AddPlayer(setup.WizardCustom{Banner: data.BannerRed}, false)
    const x, y = 0, 0
    world := model.CurrentMap()
    node := world.CreateNode(x, y, maplib.MagicNodeNature, world.Plane, settings.Magic, settings.Difficulty)
    node.Warped = true
    node.WarpedOwner = enemy
    unit := units.MakeOverworldUnitFromUnit(units.BarbarianSpearmen, x, y, world.Plane, enemy.GetBanner(), enemy.MakeExperienceInfo(), enemy.MakeUnitEnchantmentProvider())
    unit.AddEnchantment(data.UnitEnchantmentSpellLock)
    unit.AddEnchantment(data.UnitEnchantmentInvisibility)
    enemy.AddUnit(unit)

    cast := func(sample int, want ...int) {
        test.Helper()
        var chances []int
        model.disenchantTile(caster, x, y, 50, func(chance int) bool {
            chances = append(chances, chance)
            return sample < chance
        })
        if !slices.Equal(chances, want) {
            test.Errorf("dispel chances out of 250 = %v, want %v", chances, want)
        }
    }

    cast(100, 62, 100) // Spell Lock uses a cost of 150; Warp Node uses 75.
    if !unit.HasEnchantment(data.UnitEnchantmentSpellLock) || !unit.HasEnchantment(data.UnitEnchantmentInvisibility) || !node.Warped {
        test.Error("a failed dispel changed the unit or node")
    }
    cast(0, 62, 100)
    if unit.HasEnchantment(data.UnitEnchantmentSpellLock) || !unit.HasEnchantment(data.UnitEnchantmentInvisibility) {
        test.Error("dispel should remove only Spell Lock on the first success")
    }
    if node.Warped || node.WarpedOwner != nil {
        test.Error("successful dispel did not clear Warp Node and its caster")
    }

    node.Warped = true
    node.WarpedOwner = caster
    cast(100, 100) // Invisibility uses the legacy name and its 75-mana overland cost.
    if !unit.HasEnchantment(data.UnitEnchantmentInvisibility) {
        test.Error("a failed roll dispelled Invisibility")
    }
    cast(0, 100)
    if unit.HasEnchantment(data.UnitEnchantmentInvisibility) || !node.Warped {
        test.Error("dispel should remove Invisibility but preserve the caster's own Warp Node")
    }
}

func TestCruelUnmindingReductionBounds(test *testing.T) {
    for _, check := range []struct {
        skill, min, max int
    }{
        {5, 1, 1},
        {100, 1, 10},
        {250, 2, 25},
    } {
        low := cruelUnmindingReduction(check.skill, func(n int) int { return 0 })
        high := cruelUnmindingReduction(check.skill, func(n int) int { return n - 1 })
        if low != check.min || high != check.max {
            test.Errorf("at %d casting skill, loss range = %d–%d, want %d–%d", check.skill, low, high, check.min, check.max)
        }
    }
}

func TestCastCruelUnminding(test *testing.T) {
    model := MakeGameModel(
        terrain.MakeFakeTerrainData(),
        setup.NewGameSettings{LandSize: -1},
        nil, // game settings
        data.PlaneArcanus,
        make(chan GameEvent, 10),
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )
    caster := model.AddPlayer(setup.WizardCustom{Banner: data.BannerBlue}, false)
    enemy := model.AddPlayer(setup.WizardCustom{Banner: data.BannerRed}, false)

    // With 100 casting skill, a 1–10% loss is 1–10 points.
    const initialSkill = 100
    const initialPower = initialSkill*(initialSkill-1) + 1
    caster.CastingSkillPower = initialPower
    enemy.CastingSkillPower = initialPower
    before := enemy.ComputeCastingSkill()

    var eventGroup EventGroup
    model.doCastSpell(caster, spellbook.Spell{Name: "Cruel Unminding", Magic: data.DeathMagic}, &eventGroup)

    for _, event := range eventGroup.Events {
        target, ok := event.(*GameEventSelectTargetWizard)
        if !ok || target.Player != caster || target.Selected == nil {
            continue
        }

        if ok, _ := target.Selected(enemy); !ok {
            test.Fatal("Cruel Unminding rejected an eligible enemy wizard")
        }
        if lost := before - enemy.ComputeCastingSkill(); lost < 1 || lost > 10 {
            test.Errorf("enemy lost %d casting skill after Cruel Unminding, want 1–10", lost)
        }
        if caster.CastingSkillPower != initialPower {
            test.Error("Cruel Unminding changed the caster's casting skill power")
        }
        return
    }
    test.Fatal("Cruel Unminding did not request a wizard target")
}

func TestCastDrainPower(test *testing.T) {
    model := MakeGameModel(
        terrain.MakeFakeTerrainData(),
        setup.NewGameSettings{LandSize: -1},
        nil, // game settings
        data.PlaneArcanus,
        make(chan GameEvent, 10),
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )
    caster := model.AddPlayer(setup.WizardCustom{Banner: data.BannerBlue}, false)
    enemy := model.AddPlayer(setup.WizardCustom{Banner: data.BannerRed}, false)

    for _, scenario := range []struct {
        name string
        mana, minDrain, maxDrain int
    }{
        {"normal drain", 200, 50, 150},
        {"capped by available mana", 25, 25, 25},
    } {
        test.Run(scenario.name, func(test *testing.T) {
            const casterMana = 200
            caster.Mana = casterMana
            enemy.Mana = scenario.mana

            var eventGroup EventGroup
            model.doCastSpell(caster, spellbook.Spell{Name: "Drain Power", Magic: data.DeathMagic}, &eventGroup)

            for _, event := range eventGroup.Events {
                target, ok := event.(*GameEventSelectTargetWizard)
                if !ok || target.Player != caster || target.Selected == nil {
                    continue
                }

                if ok, _ := target.Selected(enemy); !ok {
                    test.Fatal("Drain Power rejected an eligible enemy wizard")
                }
                if lost := scenario.mana - enemy.Mana; lost < scenario.minDrain || lost > scenario.maxDrain {
                    test.Errorf("enemy lost %d mana after Drain Power, want %d–%d", lost, scenario.minDrain, scenario.maxDrain)
                }
                if caster.Mana != casterMana {
                    test.Errorf("caster's mana after resolving Drain Power = %d, want %d", caster.Mana, casterMana)
                }
                return
            }
            test.Fatal("Drain Power did not request a wizard target")
        })
    }
}

func TestCastSpellBlast(test *testing.T) {
    model := MakeGameModel(
        terrain.MakeFakeTerrainData(),
        setup.NewGameSettings{LandSize: -1},
        nil, // game settings
        data.PlaneArcanus,
        make(chan GameEvent, 10),
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )
    caster := model.AddPlayer(setup.WizardCustom{Banner: data.BannerBlue}, false)
    enemy := model.AddPlayer(setup.WizardCustom{Banner: data.BannerRed}, false)

    enemySpell := spellbook.Spell{Name: "Earthquake", Magic: data.NatureMagic, CastCost: 200}
    const progress = 75
    for _, scenario := range []struct {
        name string
        mana int
        wantSuccess bool
    }{
        {"enough mana", progress + 25, true},
        {"exact mana", progress, true},
        {"insufficient mana", progress - 1, false},
    } {
        test.Run(scenario.name, func(test *testing.T) {
            caster.Mana = scenario.mana
            enemy.CastingSpell = enemySpell
            enemy.CastingSpellProgress = progress

            var eventGroup EventGroup
            model.doCastSpell(caster, spellbook.Spell{Name: "Spell Blast", Magic: data.SorceryMagic}, &eventGroup)

            for _, event := range eventGroup.Events {
                target, ok := event.(*GameEventSelectTargetSpellBlastUI)
                if !ok || target.Player != caster || target.Selected == nil {
                    continue
                }

                if got := target.Selected(enemy); got != scenario.wantSuccess {
                    test.Errorf("Spell Blast succeeded = %t, want %t", got, scenario.wantSuccess)
                }
                if scenario.wantSuccess {
                    if enemy.CastingSpell.Valid() || enemy.CastingSpellProgress != 0 {
                        test.Error("Spell Blast did not clear the enemy's spell and casting progress")
                    }
                    if got, want := caster.Mana, scenario.mana - progress; got != want {
                        test.Errorf("caster mana after Spell Blast = %d, want %d", got, want)
                    }
                } else {
                    if enemy.CastingSpell != enemySpell || enemy.CastingSpellProgress != progress {
                        test.Error("failed Spell Blast changed the enemy's spell or casting progress")
                    }
                    if caster.Mana != scenario.mana {
                        test.Error("failed Spell Blast spent the caster's mana")
                    }
                }
                return
            }
            test.Fatal("Spell Blast did not request a wizard target")
        })
    }
}

func TestCastEnchantRoad(test *testing.T) {
    model := MakeGameModel(
        terrain.MakeFakeTerrainData(),
        setup.NewGameSettings{LandSize: -1},
        nil, // game settings
        data.PlaneArcanus,
        make(chan GameEvent, 10),
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )

    const size, x, y = 7, 0, 3
    arcanus := model.CurrentMap()
    arcanus.Map = terrain.MakeMap(size, size)
    for tileX := range size {
        for tileY := range size {
            arcanus.Map.Terrain[tileX][tileY] = terrain.TileGrasslands1.Index(arcanus.Plane)
        }
    }
    caster := model.AddPlayer(setup.WizardCustom{}, false)

    roads := []struct {
        x, y int
        wantEnchanted bool
    }{
        {x, y, true},
        {x + 2, y - 2, true},
        {size - 2, y + 2, true}, // Two tiles west of x=0 across the map seam.
        {x + 3, y, false},
        {x, y + 3, false},
    }
    for _, road := range roads {
        arcanus.SetRoad(road.x, road.y, false)
    }

    var eventGroup EventGroup
    model.doCastSpell(caster, spellbook.Spell{Name: "Enchant Road", Magic: data.SorceryMagic}, &eventGroup)

    for _, event := range eventGroup.Events {
        target, ok := event.(*GameEventSelectLocationForSpell)
        if !ok || target.LocationType != LocationTypeAny {
            continue
        }

        target.SelectedFunc(&NoCastAnimator{}, model, x, y)
        for _, check := range roads {
            road, ok := arcanus.GetTile(check.x, check.y).Extras[maplib.ExtraKindRoad].(*maplib.ExtraRoad)
            if !ok {
                test.Errorf("road at (%d, %d) disappeared after Enchant Road", check.x, check.y)
            } else if road.Enchanted != check.wantEnchanted {
                test.Errorf("road at (%d, %d) enchanted = %t, want %t", check.x, check.y, road.Enchanted, check.wantEnchanted)
            }
        }
        if arcanus.ContainsRoad(x+1, y) {
            test.Error("Enchant Road created a road on an empty tile")
        }
        return
    }
    test.Fatal("Enchant Road did not request a map location")
}

func TestCastWallOfStone(test *testing.T) {
    for _, scenario := range []struct {
        name string
        producing, wantProduction buildinglib.Building
    }{
        {"replaces wall construction", buildinglib.BuildingCityWalls, buildinglib.BuildingTradeGoods},
        {"keeps other construction", buildinglib.BuildingGranary, buildinglib.BuildingGranary},
    } {
        test.Run(scenario.name, func(test *testing.T) {
            model := MakeGameModel(
                terrain.MakeFakeTerrainData(),
                setup.NewGameSettings{LandSize: -1},
                nil, // game settings
                data.PlaneArcanus,
                make(chan GameEvent, 10),
                make(map[int]map[herolib.HeroType]string),
                spellbook.Spells{},
                nil, // artifact pool
                nil, // building infos
                nil, // data provider
            )
            caster := model.AddPlayer(setup.WizardCustom{}, false)

            const x, y = 0, 0
            arcanus := model.CurrentMap()
            arcanus.Map.Terrain[x][y] = terrain.TileGrasslands1.Index(arcanus.Plane)
            city := citylib.MakeCity("test city", x, y, data.RaceBarbarian, nil, arcanus, model, caster)
            city.ProducingBuilding = scenario.producing
            caster.AddCity(city)

            var eventGroup EventGroup
            model.doCastSpell(caster, spellbook.Spell{Name: "Wall of Stone", Magic: data.NatureMagic}, &eventGroup)

            for _, event := range eventGroup.Events {
                target, ok := event.(*GameEventSelectLocationForSpell)
                if !ok || target.LocationType != LocationTypeFriendlyCity {
                    continue
                }

                target.SelectedFunc(&NoCastAnimator{}, model, x, y)
                if !city.Buildings.Contains(buildinglib.BuildingCityWalls) {
                    test.Error("Wall of Stone did not add city walls to the selected city")
                }
                if got := city.ProducingBuilding; got != scenario.wantProduction {
                    test.Errorf("city production after Wall of Stone = %v, want %v", got, scenario.wantProduction)
                }
                return
            }
            test.Fatal("Wall of Stone did not request a friendly city target")
        })
    }
}

func TestCastSummoningCircle(test *testing.T) {
    model := MakeGameModel(
        terrain.MakeFakeTerrainData(),
        setup.NewGameSettings{LandSize: -1},
        nil, // game settings
        data.PlaneArcanus,
        make(chan GameEvent, 10),
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )
    caster := model.AddPlayer(setup.WizardCustom{}, false)

    const x, y = 0, 0
    addCity := func(name string, plane data.Plane) *citylib.City {
        cityMap := model.GetMap(plane)
        cityMap.Map.Terrain[x][y] = terrain.TileGrasslands1.Index(plane)
        city := citylib.MakeCity(name, x, y, data.RaceBarbarian, nil, cityMap, model, caster)
        city.Plane = plane
        return caster.AddCity(city)
    }
    oldCity := addCity("old summoning city", data.PlaneMyrror)
    oldCity.AddBuilding(buildinglib.BuildingSummoningCircle)
    newCity := addCity("new summoning city", data.PlaneArcanus)

    var eventGroup EventGroup
    model.doCastSpell(caster, spellbook.Spell{Name: "Summoning Circle", Magic: data.ArcaneMagic}, &eventGroup)

    for _, event := range eventGroup.Events {
        target, ok := event.(*GameEventSelectLocationForSpell)
        if !ok || target.LocationType != LocationTypeFriendlyCity {
            continue
        }

        target.SelectedFunc(&NoCastAnimator{}, model, x, y)
        if !newCity.HasSummoningCircle() {
            test.Error("Summoning Circle was not added to the selected city")
        }
        if oldCity.HasSummoningCircle() {
            test.Error("Summoning Circle was not removed from the original city")
        }
        return
    }
    test.Fatal("Summoning Circle did not request a friendly city target")
}

func TestCastMoveFortress(test *testing.T) {
    model := MakeGameModel(
        terrain.MakeFakeTerrainData(),
        setup.NewGameSettings{LandSize: -1},
        nil, // game settings
        data.PlaneArcanus,
        make(chan GameEvent, 10),
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )
    caster := model.AddPlayer(setup.WizardCustom{Race: data.RaceDwarf}, false)

    const x, y = 0, 0
    addCity := func(name string, race data.Race, plane data.Plane) *citylib.City {
        cityMap := model.GetMap(plane)
        cityMap.Map.Terrain[x][y] = terrain.TileGrasslands1.Index(plane)
        city := citylib.MakeCity(name, x, y, race, nil, cityMap, model, caster)
        city.Plane = plane
        return caster.AddCity(city)
    }
    oldCity := addCity("old fortress city", data.RaceDwarf, data.PlaneMyrror)
    oldCity.AddBuilding(buildinglib.BuildingFortress)
    oldCity.AddBuilding(buildinglib.BuildingSummoningCircle)
    newCity := addCity("new fortress city", data.RaceBarbarian, data.PlaneArcanus)

    var eventGroup EventGroup
    model.doCastSpell(caster, spellbook.Spell{Name: "Move Fortress", Magic: data.NatureMagic}, &eventGroup)

    for _, event := range eventGroup.Events {
        target, ok := event.(*GameEventSelectLocationForSpell)
        if !ok || target.LocationType != LocationTypeFriendlyCity {
            continue
        }

        target.SelectedFunc(&NoCastAnimator{}, model, x, y)
        if !newCity.HasFortress() || oldCity.HasFortress() {
            test.Error("Move Fortress did not transfer the fortress to the selected city")
        }
        if !newCity.HasSummoningCircle() || oldCity.HasSummoningCircle() {
            test.Error("Move Fortress did not transfer the Summoning Circle with the fortress")
        }
        if got := caster.Wizard.Race; got != newCity.Race {
            test.Errorf("wizard race after Move Fortress = %v, want %v", got, newCity.Race)
        }
        return
    }
    test.Fatal("Move Fortress did not request a friendly city target")
}

func TestCastWordOfRecall(test *testing.T) {
    for _, scenario := range []struct {
        name string
        planarSeal bool
        cityX int
    }{
        {"recalls across planes", false, 1},
        {"bypasses Planar Seal", true, 1},
        {"recalls to matching coordinates on the other plane", false, 0},
        {"bypasses Planar Seal at matching coordinates", true, 0},
    } {
        test.Run(scenario.name, func(test *testing.T) {
            model := MakeGameModel(
                terrain.MakeFakeTerrainData(),
                setup.NewGameSettings{LandSize: -1},
                nil, // game settings
                data.PlaneArcanus,
                make(chan GameEvent, 10),
                make(map[int]map[herolib.HeroType]string),
                spellbook.Spells{},
                nil, // artifact pool
                nil, // building infos
                nil, // data provider
            )

            const x, y = 0, 0
            cityX, cityY := scenario.cityX, y
            arcanus := model.GetMap(data.PlaneArcanus)
            myrror := model.GetMap(data.PlaneMyrror)
            arcanus.Map = terrain.MakeMap(1, 2)
            myrror.Map = terrain.MakeMap(1, 2)
            arcanus.Map.Terrain[x][y] = terrain.TileGrasslands1.Index(arcanus.Plane)
            myrror.Map.Terrain[cityX][cityY] = terrain.TileGrasslands1.Index(myrror.Plane)

            caster := model.AddPlayer(setup.WizardCustom{}, true)
            city := citylib.MakeCity("summoning city", cityX, cityY, data.RaceBarbarian, nil, myrror, model, caster)
            city.Plane = myrror.Plane
            city.AddBuilding(buildinglib.BuildingSummoningCircle)
            caster.AddCity(city)
            unit := units.MakeOverworldUnitFromUnit(units.BarbarianSpearmen, x, y, arcanus.Plane, caster.Wizard.Banner, caster.MakeExperienceInfo(), caster.MakeUnitEnchantmentProvider())
            caster.AddUnit(unit)

            want := city.GetPlanePoint()
            if scenario.planarSeal {
                caster.AddEnchantment(data.EnchantmentPlanarSeal)
            }

            var eventGroup EventGroup
            model.doCastSpell(caster, spellbook.Spell{Name: "Word of Recall", Magic: data.SorceryMagic}, &eventGroup)

            for _, event := range eventGroup.Events {
                target, ok := event.(*GameEventSelectLocationForSpell)
                if !ok || target.LocationType != LocationTypeFriendlyUnit {
                    continue
                }

                target.SelectedFunc(&NoCastAnimator{}, model, x, y)
                if got := unit.GetPlanePoint(); got != want {
                    test.Errorf("unit location after Word of Recall = %+v, want %+v", got, want)
                }
                if stack := caster.FindStack(want.X, want.Y, want.Plane); stack == nil || !stack.ContainsUnit(unit) {
                    test.Error("unit was not in the stack at its expected location after Word of Recall")
                }
                return
            }
            test.Fatal("Word of Recall did not request a friendly unit target")
        })
    }
}

func TestCastFloatingIsland(test *testing.T) {
    model := MakeGameModel(
        terrain.MakeFakeTerrainData(),
        setup.NewGameSettings{LandSize: -1},
        nil, // game settings
        data.PlaneMyrror,
        make(chan GameEvent, 10),
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )

    const x, y = 1, 0
    for _, plane := range []data.Plane{data.PlaneArcanus, data.PlaneMyrror} {
        model.GetMap(plane).Map = terrain.MakeMap(1, 2)
    }
    model.CurrentMap().Map.Terrain[x][y] = terrain.TileOcean.Index(data.PlaneMyrror)
    caster := model.AddPlayer(setup.WizardCustom{}, false)
    caster.GetFog(data.PlaneMyrror)[x][y] = data.FogTypeExplored

    var eventGroup EventGroup
    model.doCastSpell(caster, spellbook.Spell{Name: "Floating Island", Magic: data.SorceryMagic}, &eventGroup)

    for _, event := range eventGroup.Events {
        target, ok := event.(*GameEventSelectLocationForSpell)
        if !ok || target.LocationType != LocationTypeEmptyWater {
            continue
        }

        target.SelectedFunc(&NoCastAnimator{}, model, x, y)
        stack := caster.FindStack(x, y, data.PlaneMyrror)
        if stack == nil || stack.Size() != 1 {
            test.Fatal("Floating Island did not create a one-unit stack at the targeted water tile")
        }
        raw := stack.Units()[0].GetRawUnit()
        if !raw.Equals(units.FloatingIsland) {
            test.Errorf("Floating Island summoned %s, want Floating Island", raw.Name)
        }
        if !caster.IsVisible(x, y, data.PlaneMyrror) {
            test.Error("the summoned Floating Island did not reveal its tile")
        }
        return
    }
    test.Fatal("Floating Island did not request an empty water target")
}

func TestCastCreateArtifactAndEnchantItem(test *testing.T) {
    for _, name := range []string{"Create Artifact", "Enchant Item"} {
        test.Run(name, func(test *testing.T) {
            model := MakeGameModel(
                terrain.MakeFakeTerrainData(),
                setup.NewGameSettings{LandSize: -1},
                nil, // game settings
                data.PlaneArcanus,
                make(chan GameEvent, 10),
                make(map[int]map[herolib.HeroType]string),
                spellbook.Spells{},
                nil, // artifact pool
                nil, // building infos
                nil, // data provider
            )
            caster := model.AddPlayer(setup.WizardCustom{}, false)
            item := &artifact.Artifact{Name: "Test Artifact"}
            caster.CreateArtifact = item

            var eventGroup EventGroup
            model.doCastSpell(caster, spellbook.Spell{Name: name, Magic: data.ArcaneMagic}, &eventGroup)

            if got := len(eventGroup.Events); got != 2 {
                test.Fatalf("casting %s produced %d events, want a summon event followed by a vault event", name, got)
            }
            if summon, ok := eventGroup.Events[0].(*GameEventSummonArtifact); !ok || summon.Player != caster {
                test.Error("first event was not a summon artifact event for the caster")
            }
            if vault, ok := eventGroup.Events[1].(*GameEventVault); !ok || vault.Player != caster || vault.CreatedArtifact != item {
                test.Error("second event did not deliver the crafted artifact to the caster's vault")
            }
            if caster.CreateArtifact != nil {
                test.Error("casting did not clear the pending artifact")
            }
        })
    }
}

func TestCastSpellOfMastery(test *testing.T) {
    model := MakeGameModel(
        terrain.MakeFakeTerrainData(),
        setup.NewGameSettings{LandSize: -1},
        nil, // game settings
        data.PlaneArcanus,
        make(chan GameEvent, 10),
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )
    caster := model.AddPlayer(setup.WizardCustom{}, false)

    spell := spellbook.SpellOfMastery
    spell.Magic = data.ArcaneMagic
    var eventGroup EventGroup
    model.doCastSpell(caster, spell, &eventGroup)

    for _, event := range eventGroup.Events {
        if completion, ok := event.(*GameEventSpellOfMasteryComplete); ok {
            if completion.Player != caster {
                test.Error("Spell of Mastery completion event did not identify the caster")
            }
            return
        }
    }
    test.Fatal("casting Spell of Mastery did not produce a completion event")
}

func TestCastSpellOfReturn(test *testing.T) {
    model := MakeGameModel(
        terrain.MakeFakeTerrainData(),
        setup.NewGameSettings{LandSize: -1},
        nil, // game settings
        data.PlaneArcanus,
        make(chan GameEvent, 10),
        make(map[int]map[herolib.HeroType]string),
        spellbook.Spells{},
        nil, // artifact pool
        nil, // building infos
        nil, // data provider
    )
    caster := model.AddPlayer(setup.WizardCustom{Race: data.RaceDwarf}, false)
    caster.Banished = true

    const x, y = 0, 0
    addCity := func(name string, race data.Race, plane data.Plane) *citylib.City {
        cityMap := model.GetMap(plane)
        cityMap.Map.Terrain[x][y] = terrain.TileGrasslands1.Index(plane)
        city := citylib.MakeCity(name, x, y, race, nil, cityMap, model, caster)
        city.Plane = plane
        return caster.AddCity(city)
    }
    oldCity := addCity("old summoning city", data.RaceDwarf, data.PlaneMyrror)
    oldCity.AddBuilding(buildinglib.BuildingSummoningCircle)
    newCity := addCity("return city", data.RaceBarbarian, data.PlaneArcanus)

    var eventGroup EventGroup
    model.doCastSpell(caster, spellbook.Spell{Name: "Spell of Return", Magic: data.ArcaneMagic}, &eventGroup)

    for _, event := range eventGroup.Events {
        target, ok := event.(*GameEventSelectLocationForSpell)
        if !ok || target.LocationType != LocationTypeFriendlyCity {
            continue
        }

        target.SelectedFunc(&NoCastAnimator{}, model, x, y)
        if caster.Banished {
            test.Error("Spell of Return did not end the caster's banishment")
        }
        if !newCity.HasFortress() || !newCity.HasSummoningCircle() {
            test.Error("Spell of Return did not establish a fortress and Summoning Circle in the selected city")
        }
        if oldCity.HasSummoningCircle() {
            test.Error("Spell of Return did not remove the old Summoning Circle")
        }
        if got := caster.Wizard.Race; got != newCity.Race {
            test.Errorf("wizard race after Spell of Return = %v, want %v", got, newCity.Race)
        }
        return
    }
    test.Fatal("Spell of Return did not request a friendly city target")
}

/* TODO: need tests for these spells
"Spell Ward"
*/
