package game

import (
    "testing"

    "github.com/kazzmir/master-of-magic/game/magic/data"
    "github.com/kazzmir/master-of-magic/game/magic/units"
    "github.com/kazzmir/master-of-magic/game/magic/combat"
    "github.com/kazzmir/master-of-magic/game/magic/hero"
)

type NoExperienceInfo struct {
}

func (noInfo *NoExperienceInfo) HasWarlord() bool {
    return false
}

func (noInfo *NoExperienceInfo) Crusade() bool {
    return false
}

func TestDamageNormal(test *testing.T) {
    testUnit := units.LizardSpearmen
    // prevent defense rolls so the damage is deterministic
    testUnit.Defense = 0

    baseUnit := units.MakeOverworldUnitFromUnit(testUnit, 1, 1, data.PlaneArcanus, data.BannerRed, &NoExperienceInfo{}, &units.NoEnchantments{})

    wrapper := UnitDamageWrapper{
        StackUnit: baseUnit,
    }

    maxHealth := testUnit.HitPoints * testUnit.Count

    if wrapper.GetHealth() != maxHealth {
        test.Errorf("expected health to be %v, got %d", maxHealth, wrapper.GetHealth())
    }

    if baseUnit.GetHealth() != maxHealth {
        test.Errorf("expected health to be %v, got %d", maxHealth, baseUnit.GetHealth())
    }

    strength := 4

    damage, _ := combat.ApplyDamage(&wrapper, []int{strength}, units.DamageRangedMagical, combat.DamageSourceSpell, combat.DamageModifiers{Magic: data.ChaosMagic})
    if damage != strength {
        test.Errorf("expected %v damage, got %d", strength, damage)
    }

    if wrapper.GetHealth() != maxHealth - strength {
        test.Errorf("expected health to be %v, got %d", maxHealth - strength, wrapper.GetHealth())
    }

    if baseUnit.GetHealth() != maxHealth - strength {
        test.Errorf("expected health to be %v, got %d", maxHealth - strength, baseUnit.GetHealth())
    }
}

func TestBlackWindPerFigure(test *testing.T) {
    for _, scenario := range []struct {
        name string
        rolls []int
        wantHealth int
    }{
        {"wounded figure survives", []int{5, 6, 1, 10}, 5},
        {"wounded figure dies", []int{6, 5, 1, 10}, 6},
    } {
        test.Run(scenario.name, func(test *testing.T) {
            spearmen := units.BarbarianSpearmen
            spearmen.Resistance = 6
            spearmen.Count = 6
            spearmen.HitPoints = 3
            unit := units.MakeOverworldUnitFromUnit(spearmen, 1, 1, data.PlaneArcanus, data.BannerRed, &NoExperienceInfo{}, &units.NoEnchantments{})
            unit.AdjustHealth(11 - unit.GetHealth()) // three full figures and one wounded figure

            rolls := 0
            applyBlackWind(unit, func() int {
                if rolls >= len(scenario.rolls) {
                    test.Fatal("Black Wind rolled more than once per surviving figure")
                }
                rolls++
                return scenario.rolls[rolls-1]
            })

            if rolls != len(scenario.rolls) {
                test.Errorf("Black Wind rolled %d times, want %d", rolls, len(scenario.rolls))
            }
            if health := unit.GetHealth(); health != scenario.wantHealth {
                test.Errorf("health after Black Wind = %d, want %d", health, scenario.wantHealth)
            }
        })
    }
}

func TestDamageHero(test *testing.T) {
    testUnit := units.HeroRakir
    // prevent defense rolls so the damage is deterministic
    testUnit.Defense = 0

    baseUnit := hero.MakeHero(units.MakeOverworldUnitFromUnit(testUnit, 1, 1, data.PlaneArcanus, data.BannerRed, &NoExperienceInfo{}, &units.NoEnchantments{}), hero.HeroRakir, "Rakir")

    wrapper := UnitDamageWrapper{
        StackUnit: baseUnit,
    }

    if wrapper.GetHealth() != units.HeroRakir.HitPoints {
        test.Errorf("expected health to be %v, got %d", units.HeroRakir.HitPoints, wrapper.GetHealth())
    }

    if baseUnit.GetHealth() != units.HeroRakir.HitPoints {
        test.Errorf("expected health to be %v, got %d", units.HeroRakir.HitPoints, baseUnit.GetHealth())
    }

    strength := 4

    damage, _ := combat.ApplyDamage(&wrapper, []int{strength}, units.DamageRangedMagical, combat.DamageSourceSpell, combat.DamageModifiers{Magic: data.ChaosMagic})
    if damage != strength {
        test.Errorf("expected %v damage, got %d", strength, damage)
    }

    if wrapper.GetHealth() != units.HeroRakir.HitPoints - strength {
        test.Errorf("expected health to be %v, got %d", units.HeroRakir.HitPoints - strength, wrapper.GetHealth())
    }

    if baseUnit.GetHealth() != units.HeroRakir.HitPoints - strength {
        test.Errorf("expected health to be %v, got %d", units.HeroRakir.HitPoints - strength, baseUnit.GetHealth())
    }
}
