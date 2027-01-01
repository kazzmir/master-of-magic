package game

import (
    "testing"
    "image"
    "strings"

    playerlib "github.com/kazzmir/master-of-magic/game/magic/player"
    citylib "github.com/kazzmir/master-of-magic/game/magic/city"
    buildinglib "github.com/kazzmir/master-of-magic/game/magic/building"
    herolib "github.com/kazzmir/master-of-magic/game/magic/hero"
    "github.com/kazzmir/master-of-magic/game/magic/maplib"
    "github.com/kazzmir/master-of-magic/game/magic/spellbook"
    "github.com/kazzmir/master-of-magic/game/magic/setup"
    "github.com/kazzmir/master-of-magic/game/magic/terrain"
    "github.com/kazzmir/master-of-magic/game/magic/data"
    "github.com/kazzmir/master-of-magic/lib/fraction"
    "github.com/kazzmir/master-of-magic/lib/set"
)

func TestCityName(test *testing.T){
    names := []string{"A", "B", "C", "A 1", "B 1"}
    choices := []string{"A", "B", "C"}

    chosen := chooseCityName(names, choices)
    if chosen != "C 1" {
        test.Errorf("Expected C 1 but got %v", chosen)
    }

    names = []string{"A", "B", "C", "A 1", "B 1", "C 1"}
    choices = []string{"A", "B", "C"}
    chosen = chooseCityName(names, choices)
    if !strings.Contains(chosen, "2") {
        test.Errorf("Expected 2 but got %v", chosen)
    }
}

type NoCatchment struct {}

func (no *NoCatchment) GetCatchmentArea(x int, y int) map[image.Point]maplib.FullTile {
    return make(map[image.Point]maplib.FullTile)
}

func (catchment *NoCatchment) GetGoldBonus(x int, y int) int {
    return 0
}

func (no *NoCatchment) OnShore(x int, y int) bool {
    return false
}

func (no *NoCatchment) ByRiver(x int, y int) bool {
    return false
}

func (no *NoCatchment) TileDistance(x1 int, y1 int, x2 int, y2 int) int {
    return 0
}

type NoServices struct {}

func (no *NoServices) FindRoadConnectedCities(city *citylib.City) []*citylib.City {
    return nil
}

func (no *NoServices) GoodMoonActive() bool {
    return false
}

func (no *NoServices) BadMoonActive() bool {
    return false
}

func (no *NoServices) PopulationBoomActive(city *citylib.City) bool {
    return false
}

func (no *NoServices) PlagueActive(city *citylib.City) bool {
    return false
}

func (no *NoServices) GetSpellByName(name string) spellbook.Spell {
    return spellbook.Spell{}
}

func (no *NoServices) GetAllGlobalEnchantments() map[data.BannerType]*set.Set[data.Enchantment] {
    enchantments := make(map[data.BannerType]*set.Set[data.Enchantment])
    return enchantments
}

func TestChangeCityOwner(test *testing.T){
    player1 := playerlib.MakePlayer(setup.WizardCustom{Banner: data.BannerRed, Race: data.RaceDraconian}, true, 1, 1, make(map[herolib.HeroType]string), nil)
    player2 := playerlib.MakePlayer(setup.WizardCustom{Banner: data.BannerGreen, Race: data.RaceDarkElf}, true, 1, 1, make(map[herolib.HeroType]string), nil)
    player1.TaxRate = fraction.Zero()
    player2.TaxRate = fraction.FromInt(2)

    city := citylib.MakeCity("xyz", 1, 1, player1.Wizard.Race, nil, &NoCatchment{}, &NoServices{}, player1)
    city.Population = 6000
    city.ResetCitizens()
    city.AddBuilding(buildinglib.BuildingFortress)
    city.AddEnchantment(data.CityEnchantmentAltarOfBattle, player1.GetBanner())
    player1.AddCity(city)

    if city.ComputeUnrest() != 0 {
        test.Errorf("Unrest is unexpected")
    }

    ChangeCityOwner(city, player1, player2, ChangeCityKeepEnchantments)

    if player1.OwnsCity(city) {
        test.Errorf("Player 1 still owns the city")
    }

    if !player2.OwnsCity(city) {
        test.Errorf("Player 2 does not own the city")
    }

    if !city.HasEnchantment(data.CityEnchantmentAltarOfBattle) {
        test.Errorf("City does not have the altar of battle")
    }

    if city.Buildings.Contains(buildinglib.BuildingFortress) {
        test.Errorf("City still has the fortress")
    }

    if city.ComputeUnrest() != 3 {
        test.Errorf("Unrest is not updated")
    }

    city.AddEnchantment(data.CityEnchantmentGaiasBlessing, player2.GetBanner())

    ChangeCityOwner(city, player2, player1, ChangeCityRemoveOwnerEnchantments)

    if player2.OwnsCity(city) {
        test.Errorf("Player 2 still owns the city")
    }

    if city.HasEnchantment(data.CityEnchantmentGaiasBlessing) {
        test.Errorf("gaias blessing still on city")
    }
}

type keepConqueredCityHandler struct {
    CombatHandler
}

func (keepConqueredCityHandler) ConfirmRazeTown(*citylib.City) bool {
    return false
}

func TestFortressCaptureSpellOfReturn(test *testing.T) {
    for _, scenario := range []struct {
        name string
        mana int
        fortress, hasAnotherTown bool
        wantDefeated, wantBanished bool
    }{
        {"zero mana with a town left", 0, true, true, true, false},
        {"one mana with a town left", 1, true, true, false, true},
        {"no towns left", 1000, true, false, true, false},
        {"zero mana without losing the fortress", 0, false, true, false, false},
    } {
        test.Run(scenario.name, func(test *testing.T) {
            returnSpell := spellbook.Spell{Name: "Spell of Return", Magic: data.ArcaneMagic, CastCost: 1000}
            model := MakeGameModel(
                terrain.MakeFakeTerrainData(),
                setup.NewGameSettings{LandSize: -1},
                nil,
                data.PlaneArcanus,
                make(chan GameEvent, 10),
                make(map[int]map[herolib.HeroType]string),
                spellbook.Spells{},
                nil, nil, nil,
            )
            attacker := model.AddPlayer(setup.WizardCustom{Banner: data.BannerRed, Race: data.RaceBarbarian}, true)
            defender := model.AddPlayer(setup.WizardCustom{Banner: data.BannerBlue, Race: data.RaceBarbarian}, false)
            defender.KnownSpells.AddSpell(returnSpell)
            defender.Mana = scenario.mana
            oldSpell := spellbook.Spell{Name: "Magic Spirit", Magic: data.ArcaneMagic}
            defender.CastingSpell = oldSpell
            defender.CastingSpellProgress = 5

            city := defender.AddCity(citylib.MakeCity("Captured town", 0, 0, defender.Wizard.Race, nil, &NoCatchment{}, &NoServices{}, defender))
            if scenario.fortress {
                city.AddBuilding(buildinglib.BuildingFortress)
            }
            if scenario.hasAnotherTown {
                backup := citylib.MakeCity("Surviving town", 0, 0, defender.Wizard.Race, nil, &NoCatchment{}, &NoServices{}, defender)
                backup.Plane = data.PlaneMyrror
                defender.AddCity(backup)
            }

            model.DefeatCity(keepConqueredCityHandler{}, attacker, nil, defender, city)
            if defender.Defeated != scenario.wantDefeated || defender.Banished != scenario.wantBanished {
                test.Errorf("defeated = %t, banished = %t; want %t, %t", defender.Defeated, defender.Banished, scenario.wantDefeated, scenario.wantBanished)
            }
            switch {
                case scenario.wantDefeated:
                    if defender.CastingSpell.Valid() || defender.CastingSpellProgress != 0 {
                        test.Error("defeated wizard still has a spell in progress")
                    }
                case scenario.wantBanished:
                    if defender.CastingSpell != returnSpell || defender.CastingSpellProgress != 0 {
                        test.Error("banished wizard did not start casting Spell of Return")
                    }
                default:
                    if defender.CastingSpell != oldSpell || defender.CastingSpellProgress != 5 {
                        test.Error("losing a non-fortress town interrupted casting")
                    }
            }
            showedBanishment := false
            for len(model.Events) > 0 {
                if _, ok := (<-model.Events).(*GameEventShowBanish); ok {
                    showedBanishment = true
                }
            }
            if showedBanishment != scenario.wantBanished {
                test.Errorf("banishment event = %t, want %t", showedBanishment, scenario.wantBanished)
            }
        })
    }
}

func TestCastTurns(test *testing.T){
    // enough mana to cast in one turn
    cast1 := CastPlayer{
        player: nil,
        remainingCastingSkill: 10,
        castingSkill: 10,
        manaPerTurn: 5,
        mana: 100,
    }

    if cast1.ComputeTurnsToCast(5) != 0 {
        test.Errorf("Expected 0 turns but got %v", cast1.ComputeTurnsToCast(5))
    }

    // take multiple turns, but doesn't run out of mana
    cast2 := CastPlayer{
        player: nil,
        remainingCastingSkill: 10,
        castingSkill: 10,
        manaPerTurn: 0,
        mana: 100,
    }

    if cast2.ComputeTurnsToCast(15) != 1 {
        test.Errorf("Expected 1 turns but got %v", cast2.ComputeTurnsToCast(15))
    }

    // runs out of mana before casting
    cast3 := CastPlayer{
        player: nil,
        remainingCastingSkill: 10,
        castingSkill: 10,
        manaPerTurn: 4,
        mana: 10,
    }

    // first turn: 10 (casting skill), then 4 mana per turn
    if cast3.ComputeTurnsToCast(50) != 10 {
        test.Errorf("Expected 10 turns but got %v", cast3.ComputeTurnsToCast(50))
    }

    cast4 := CastPlayer{
        player: nil,
        remainingCastingSkill: 10,
        castingSkill: 10,
        manaPerTurn: 20,
        mana: 0,
    }

    // first turn: 0, then 10 for each turn
    if cast4.ComputeTurnsToCast(50) != 5 {
        test.Errorf("Expected 5 turns but got %v", cast4.ComputeTurnsToCast(50))
    }

    cast5 := CastPlayer{
        player: nil,
        remainingCastingSkill: 10,
        castingSkill: 10,
        manaPerTurn: -5,
        mana: 10,
    }

    // infinite turns
    if cast5.ComputeTurnsToCast(50) != 1000 {
        test.Errorf("Expected 1000 turns but got %v", cast5.ComputeTurnsToCast(50))
    }

    // if the player doesn't have casting skill somehow then it is infinite
    cast6 := CastPlayer{
        player: nil,
        castingSkill: 0,
        manaPerTurn: 5,
        mana: 10,
    }

    if cast6.ComputeTurnsToCast(50) != 1000 {
        test.Errorf("Expected 1000 turns but got %v", cast6.ComputeTurnsToCast(1000))
    }
}
