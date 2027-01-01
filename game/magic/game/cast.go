package game

import (
    "fmt"
    "log"
    "image"
    "context"
    "slices"
    "cmp"
    "sync"
    "math/rand/v2"
    "errors"

    "github.com/kazzmir/master-of-magic/lib/coroutine"
    "github.com/kazzmir/master-of-magic/lib/set"
    "github.com/kazzmir/master-of-magic/lib/font"
    "github.com/kazzmir/master-of-magic/lib/lbx"
    playerlib "github.com/kazzmir/master-of-magic/game/magic/player"
    herolib "github.com/kazzmir/master-of-magic/game/magic/hero"
    fontslib "github.com/kazzmir/master-of-magic/game/magic/fonts"
    "github.com/kazzmir/master-of-magic/game/magic/music"
    "github.com/kazzmir/master-of-magic/game/magic/units"
    "github.com/kazzmir/master-of-magic/game/magic/maplib"
    "github.com/kazzmir/master-of-magic/game/magic/data"
    "github.com/kazzmir/master-of-magic/game/magic/scale"
    citylib "github.com/kazzmir/master-of-magic/game/magic/city"
    "github.com/kazzmir/master-of-magic/game/magic/cityview"
    uilib "github.com/kazzmir/master-of-magic/game/magic/ui"
    buildinglib "github.com/kazzmir/master-of-magic/game/magic/building"
    "github.com/kazzmir/master-of-magic/game/magic/combat"
    "github.com/kazzmir/master-of-magic/game/magic/mirror"
    "github.com/kazzmir/master-of-magic/game/magic/spellbook"
    "github.com/kazzmir/master-of-magic/game/magic/setup"
    "github.com/kazzmir/master-of-magic/game/magic/inputmanager"
    "github.com/kazzmir/master-of-magic/game/magic/util"
    "github.com/kazzmir/master-of-magic/game/magic/unitview"
    "github.com/kazzmir/master-of-magic/game/magic/audio"
    "github.com/kazzmir/master-of-magic/game/magic/terrain"
    "github.com/kazzmir/master-of-magic/game/magic/camera"
    "github.com/kazzmir/master-of-magic/game/magic/building"

    "github.com/hajimehoshi/ebiten/v2"
)

type LocationType int
const (
    LocationTypeAny LocationType = iota
    LocationTypeLand
    LocationTypeEmptyWater
    LocationTypeFriendlyCity
    LocationTypeEnemyCity
    LocationTypeFriendlyUnit
    LocationTypeEnemyUnit
    LocationTypeChangeTerrain
    LocationTypeTransmute
    LocationTypeRaiseVolcano
    LocationTypeEnemyMeldedNode
    LocationTypeDisenchant
    LocationTypeViewport
)

type CastAnimator interface {
    DoMoveCamera(tileX int, tileY int)
    DoAddCityEnchantment(city *citylib.City, player *playerlib.Player, spell spellbook.Spell, enchantment data.CityEnchantment)
    DoCastOnMap(tileX int, tileY int, animationIndex int, soundIndex int, update UpdateMapFunction)
    ShowCityEarthquake(city *citylib.City, player *playerlib.Player, destroyed *set.Set[building.Building])
    ShowCastNewBuilding(city *citylib.City, player *playerlib.Player, newBuilding building.Building, name string)
    PlaySound(sound int)

    MakeSelectionUI(cornerX int, cornerY int, selectionTitle string, choices []uilib.Selection, canCancel bool) *uilib.UIElementGroup

    // FIXME: verify if we really need pause
    Pause()
}

type UnitEnchantmentCallback func (units.StackUnit) bool

func noUnitEnchantmentCallback(unit units.StackUnit) bool {
    return true
}

type CityCallback func (*citylib.City) bool

func noCityCallback(city *citylib.City) bool {
    return true
}

type SpellSpecialUIFonts struct {
    BigOrange *font.Font
    InfoOrange *font.Font
}

func MakeSpellSpecialUIFonts(cache *lbx.LbxCache) *SpellSpecialUIFonts {
    loader, err := fontslib.Loader(cache)
    if err != nil {
        log.Printf("Error loading fonts: %v", err)
        return nil
    }

    return &SpellSpecialUIFonts{
        BigOrange: loader(fontslib.LightGradient1),
        InfoOrange: loader(fontslib.SmallYellow),
    }
}

// the reason a spell was fizzled due to some global enchantment
type FizzleReason struct {
    // the owner of the enchantment
    Owner *playerlib.Player
    // the enchantment that caused the spell to fizzle
    Enchantment data.Enchantment
}

// maybe have an EventGroup that can have more events added to it, and those events
// will always get processed before other events after the group
func (model *GameModel) doCastSpell(player *playerlib.Player, spell spellbook.Spell, eventGroup *EventGroup) {
    // FIXME: if the player is AI then invoke some callback that the AI will use to select targets instead of using the GameEventSelectLocationForSpell

    fizzled, reason := model.checkInstantFizzleForCastSpell(player, spell)
    if fizzled {
        // Fizzle the spell and return
        model.ShowFizzleSpell(spell, player)

        if reason.Owner == model.GetHumanPlayer() || player == model.GetHumanPlayer() {
            model.ShowTranquilityFizzle(reason.Owner, player, spell)
        }

        return
    }

    if spell.IsOfRealm(data.ChaosMagic) || spell.IsOfRealm(data.DeathMagic) {
        model.maybeDoNaturesWrath(player, func() int { return rand.N(100) })
    }

    switch spell.Name {
        /*
            SUMMONING SPELLS
        */
        case "Magic Spirit", "Angel", "Arch Angel", "Guardian Spirit",
             "Unicorns", "Basilisk", "Behemoth", "Cockatrices", "Colossus",
             "Earth Elemental", "Giant Spiders", "Gorgons", "Great Wyrm",
             "Sprites", "Stone Giant", "War Bears", "Air Elemental",
             "Djinn", "Nagas", "Phantom Beast", "Phantom Warriors",
             "Sky Drake", "Storm Giant", "Chaos Spawn", "Chimeras", "Doom Bat",
             "Efreet", "Fire Elemental", "Fire Giant", "Gargoyles",
             "Great Drake", "Hell Hounds", "Hydra", "Death Knights",
             "Demon Lord", "Ghouls", "Night Stalker", "Shadow Demons",
             "Skeletons", "Wraiths":
            model.doSummonUnit(player, units.GetUnitByName(spell.Name), eventGroup)
        case "Floating Island":
            selected := func (animator CastAnimator, model *GameModel, tileX int, tileY int){
                model.doCastFloatingIsland(animator, player, tileX, tileY)
            }

            eventGroup.AddEvent(&GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: LocationTypeEmptyWater, SelectedFunc: selected})
        case "Summon Hero":
            model.doSummonHero(player, false, eventGroup)
        case "Summon Champion":
            model.doSummonHero(player, true, eventGroup)
        case "Incarnation":
            model.doIncarnation(player, eventGroup)

        /*
            UNIT ENCHANTMENTS
        */
        case "Bless":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentBless, eventGroup)
        case "Heroism":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentHeroism, eventGroup)
        case "Giant Strength":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentGiantStrength, eventGroup)
        case "Lionheart":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentLionHeart, eventGroup)
        case "Immolation":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentImmolation, eventGroup)
        case "Resist Elements":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentResistElements, eventGroup)
        case "Resist Magic":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentResistMagic, eventGroup)
        case "Elemental Armor":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentElementalArmor, eventGroup)
        case "Righteousness":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentRighteousness, eventGroup)
        case "Cloak of Fear":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentCloakOfFear, eventGroup)
        case "True Sight":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentTrueSight, eventGroup)
        case "Flight":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentFlight, eventGroup)
        case "Chaos Channels":
            choices := []data.UnitEnchantment{
                data.UnitEnchantmentChaosChannelsDemonSkin,
                data.UnitEnchantmentChaosChannelsDemonWings,
                data.UnitEnchantmentChaosChannelsFireBreath,
            }

            choice := choices[rand.N(len(choices))]

            before := func (unit units.StackUnit) bool {
                if unit.GetRace() == data.RaceFantastic {
                    eventGroup.AddEvent(&GameEventNotice{Message: "That unit cannot be targeted"})
                    return false
                }

                for _, enchantment := range choices {
                    if unit.HasEnchantment(enchantment) {
                        eventGroup.AddEvent(&GameEventNotice{Message: "That unit cannot be targeted"})
                        return false
                    }
                }

                return true
            }

            after := func (unit units.StackUnit) bool {
                unit.AddEnchantment(choice)
                return true
            }

            model.doCastOnUnit(player, spell, choice.CastAnimationIndex(), before, after, eventGroup)
        case "Endurance":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentEndurance, eventGroup)
        case "Holy Armor", "Holy Weapon":
            before := func (unit units.StackUnit) bool {
                // Check the original race so Chaos-channeled normal units and heroes remain valid overland.
                if unit.IsUndead() || unit.GetRawUnit().Race == data.RaceFantastic {
                    eventGroup.AddEvent(&GameEventNotice{Message: fmt.Sprintf("That unit cannot be targeted by %s", spell.Name)})
                    return false
                }
                return true
            }
            model.doCastUnitEnchantmentFull(player, spell, spell.GetUnitEnchantment(), before, noUnitEnchantmentCallback, eventGroup)
        case "Invulnerability":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentInvulnerability, eventGroup)
        case "Planar Travel":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentPlanarTravel, eventGroup)
        case "Iron Skin":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentIronSkin, eventGroup)
        case "Path Finding":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentPathFinding, eventGroup)
        case "Regeneration":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentRegeneration, eventGroup)
        case "Stone Skin":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentStoneSkin, eventGroup)
        case "Water Walking":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentWaterWalking, eventGroup)
        case "Guardian Wind":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentGuardianWind, eventGroup)
        // "Invisiblity" is a typo in the game in spelldat.lbx
        case "Invisiblity":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentInvisibility, eventGroup)
        case "Magic Immunity":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentMagicImmunity, eventGroup)
        case "Spell Lock":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentSpellLock, eventGroup)
        case "Wind Walking":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentWindWalking, eventGroup)
        case "Eldritch Weapon":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentEldritchWeapon, eventGroup)
        case "Flame Blade":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentFlameBlade, eventGroup)
        case "Black Channels":
            after := func (unit units.StackUnit) bool {
                unit.SetUndead()
                return true
            }
            model.doCastUnitEnchantmentFull(player, spell, data.UnitEnchantmentBlackChannels, noUnitEnchantmentCallback, after, eventGroup)
        case "Wraith Form":
            model.doCastUnitEnchantment(player, spell, data.UnitEnchantmentWraithForm, eventGroup)
        case "Lycanthropy":
            before := func (unit units.StackUnit) bool {
                if unit.GetRace() == data.RaceFantastic {
                    eventGroup.AddEvent(&GameEventNotice{Message: "Summoned units may not have cast Lycanthropy on them"})
                    return false
                }

                if unit.GetRace() == data.RaceHero {
                    eventGroup.AddEvent(&GameEventNotice{Message: "Heroes units may not have cast Lycanthropy on them"})
                    return false
                }

                if unit.IsUndead() || unit.HasEnchantment(data.UnitEnchantmentBlackChannels) || unit.HasEnchantment(data.UnitEnchantmentChaosChannelsDemonSkin) || unit.HasEnchantment(data.UnitEnchantmentChaosChannelsDemonWings) || unit.HasEnchantment(data.UnitEnchantmentChaosChannelsFireBreath) {
                    eventGroup.AddEvent(&GameEventNotice{Message: "Chaos channeled and Undead units may not have cast Lycanthropy on them"})
                    return false
                }
               return true
            }
            after := func (unit units.StackUnit) bool {
                overworldUnit, ok := unit.(*units.OverworldUnit)
                if ok {
                    overworldUnit.Unit = units.WereWolf
                    overworldUnit.Experience = 0
                    // unit keeps weapon bonus and enchantments
                }
                return true
            }
            model.doCastOnUnit(player, spell, 4, before, after, eventGroup)

        case "Spell Ward":
            // FIXME: for ai, have the ai pre-choose which magic realm so that the ui selection
            // doesn't have to be used to pick it
            model.doCastSpellWard(player, spell, eventGroup)
        case "Flying Fortress":
            model.doCastCityEnchantment(spell, player, LocationTypeFriendlyCity, data.CityEnchantmentFlyingFortress, eventGroup)
        case "Earth Gate":
            model.doCastCityEnchantment(spell, player, LocationTypeFriendlyCity, data.CityEnchantmentEarthGate, eventGroup)
        case "Astral Gate":
            model.doCastCityEnchantment(spell, player, LocationTypeFriendlyCity, data.CityEnchantmentAstralGate, eventGroup)
        case "Heavenly Light":
            model.doCastCityEnchantment(spell, player, LocationTypeFriendlyCity, data.CityEnchantmentHeavenlyLight, eventGroup)
        case "Cloud of Shadow":
            model.doCastCityEnchantment(spell, player, LocationTypeFriendlyCity, data.CityEnchantmentCloudOfShadow, eventGroup)
        case "Prosperity":
            model.doCastCityEnchantment(spell, player, LocationTypeFriendlyCity, data.CityEnchantmentProsperity, eventGroup)
        case "Consecration":
            after := func (city *citylib.City) bool {
                // Remove all the city curses from the targeted city on cast (https://masterofmagic.fandom.com/wiki/Consecration)
                // Wiki specifies only the following ones as city curses
                city.RemoveEnchantments(
                    data.CityEnchantmentChaosRift,
                    data.CityEnchantmentCursedLands,
                    data.CityEnchantmentEvilPresence,
                    data.CityEnchantmentFamine,
                    data.CityEnchantmentPestilence,
                )
                return true
            }
            model.doCastCityEnchantmentFull(spell, player, LocationTypeFriendlyCity, data.CityEnchantmentConsecration, noCityCallback, after, eventGroup)
        case "Inspirations":
            model.doCastCityEnchantment(spell, player, LocationTypeFriendlyCity, data.CityEnchantmentInspirations, eventGroup)
        case "Gaia's Blessing":
            model.doCastCityEnchantment(spell, player, LocationTypeFriendlyCity, data.CityEnchantmentGaiasBlessing, eventGroup)
        case "Nature's Eye":
            after := func (city *citylib.City) bool {
                player.UpdateFogVisibility()
                model.discoverWizards()
                return true
            }
            model.doCastCityEnchantmentFull(spell, player, LocationTypeFriendlyCity, data.CityEnchantmentNaturesEye, noCityCallback, after, eventGroup)
        case "Dark Rituals":
            model.doCastCityEnchantment(spell, player, LocationTypeFriendlyCity, data.CityEnchantmentDarkRituals, eventGroup)
        case "Stream of Life":
            model.doCastCityEnchantment(spell, player, LocationTypeFriendlyCity, data.CityEnchantmentStreamOfLife, eventGroup)
        case "Altar of Battle":
            model.doCastCityEnchantment(spell, player, LocationTypeFriendlyCity, data.CityEnchantmentAltarOfBattle, eventGroup)
        case "Wall of Fire":
            model.doCastCityEnchantment(spell, player, LocationTypeFriendlyCity, data.CityEnchantmentWallOfFire, eventGroup)
        case "Wall of Darkness":
            model.doCastCityEnchantment(spell, player, LocationTypeFriendlyCity, data.CityEnchantmentWallOfDarkness, eventGroup)

        /*
            TOWN CURSES
        */
        case "Chaos Rift":
            before := func (city *citylib.City) bool {
                if city.CheckDispel(spell) {
                    model.ShowFizzleSpell(spell, player)
                    return false
                }
                return true
            }
            model.doCastCityEnchantmentFull(spell, player, LocationTypeEnemyCity, data.CityEnchantmentChaosRift, before, noCityCallback, eventGroup)
        case "Cursed Lands":
            before := func (city *citylib.City) bool {
                if city.CheckDispel(spell) {
                    model.ShowFizzleSpell(spell, player)
                    return false
                }
                return true
            }
            model.doCastCityEnchantmentFull(spell, player, LocationTypeEnemyCity, data.CityEnchantmentCursedLands, before, noCityCallback, eventGroup)
        case "Famine":
            before := func (city *citylib.City) bool {
                if city.CheckDispel(spell) {
                    model.ShowFizzleSpell(spell, player)
                    return false
                }
                return true
            }
            model.doCastCityEnchantmentFull(spell, player, LocationTypeEnemyCity, data.CityEnchantmentFamine, before, noCityCallback, eventGroup)
        case "Pestilence":
            before := func (city *citylib.City) bool {
                if city.CheckDispel(spell) {
                    model.ShowFizzleSpell(spell, player)
                    return false
                }
                return true
            }
            model.doCastCityEnchantmentFull(spell, player, LocationTypeEnemyCity, data.CityEnchantmentPestilence, before, noCityCallback, eventGroup)
        case "Evil Presence":
            before := func (city *citylib.City) bool {
                if city.CheckDispel(spell) {
                    model.ShowFizzleSpell(spell, player)
                    return false
                }
                return true
            }
            model.doCastCityEnchantmentFull(spell, player, LocationTypeEnemyCity, data.CityEnchantmentEvilPresence, before, noCityCallback, eventGroup)


        /*
            GLOBAL ENCHANTMENTS
        */
        case "Aura of Majesty":
            model.castGlobalEnchantment(data.EnchantmentAuraOfMajesty, player, eventGroup)
        case "Time Stop":
            model.castGlobalEnchantment(data.EnchantmentTimeStop, player, eventGroup)
        case "Zombie Mastery":
            model.castGlobalEnchantment(data.EnchantmentZombieMastery, player, eventGroup)
        case "Evil Omens":
            model.castGlobalEnchantment(data.EnchantmentEvilOmens, player, eventGroup)
        case "Meteor Storm":
            model.castGlobalEnchantment(data.EnchantmentMeteorStorm, player, eventGroup)
        case "Doom Mastery":
            model.castGlobalEnchantment(data.EnchantmentDoomMastery, player, eventGroup)
        case "Chaos Surge":
            model.castGlobalEnchantment(data.EnchantmentChaosSurge, player, eventGroup)
        case "Wind Mastery":
            model.castGlobalEnchantment(data.EnchantmentWindMastery, player, eventGroup)
        case "Suppress Magic":
            model.castGlobalEnchantment(data.EnchantmentSuppressMagic, player, eventGroup)
        case "Nature's Wrath":
            model.castGlobalEnchantment(data.EnchantmentNaturesWrath, player, eventGroup)
        case "Charm of Life":
            model.castGlobalEnchantment(data.EnchantmentCharmOfLife, player, eventGroup)
        case "Holy Arms":
            model.castGlobalEnchantment(data.EnchantmentHolyArms, player, eventGroup)
        case "Planar Seal":
            model.castGlobalEnchantment(data.EnchantmentPlanarSeal, player, eventGroup)
        case "Herb Mastery":
            model.castGlobalEnchantment(data.EnchantmentHerbMastery, player, eventGroup)
        case "Awareness":
            model.castGlobalEnchantment(data.EnchantmentAwareness, player, eventGroup)
        case "Nature Awareness":
            model.castGlobalEnchantment(data.EnchantmentNatureAwareness, player, eventGroup)
        case "Crusade":
            model.castGlobalEnchantment(data.EnchantmentCrusade, player, eventGroup)
        case "Just Cause":
            model.castGlobalEnchantment(data.EnchantmentJustCause, player, eventGroup)
        case "Life Force":
            model.castGlobalEnchantment(data.EnchantmentLifeForce, player, eventGroup)
        case "Tranquility":
            model.castGlobalEnchantment(data.EnchantmentTranquility, player, eventGroup)
        case "Armageddon":
            model.castGlobalEnchantment(data.EnchantmentArmageddon, player, eventGroup)
        case "Great Wasting":
            model.castGlobalEnchantment(data.EnchantmentGreatWasting, player, eventGroup)
        case "Detect Magic":
            model.castGlobalEnchantment(data.EnchantmentDetectMagic, player, eventGroup)
        case "Eternal Night":
            model.castGlobalEnchantment(data.EnchantmentEternalNight, player, eventGroup)

        /*
            INSTANT SPELLS
        */
        case "Spell of Mastery":
            // the casting-started announcement already played when the player chose to
            // start casting this spell (see game.go). completion of casting is the win
            // condition, so queue an event rather than run the victory screens directly -
            // this function does not have a yield to drive them (and it can be invoked
            // from the non-yielding per-turn casting-progress code path).
            eventGroup.AddEvent(&GameEventSpellOfMasteryComplete{Player: player})
        case "Spell of Return":
            selected := func (animator CastAnimator, model *GameModel, tileX int, tileY int){
                city := player.FindCity(tileX, tileY, model.Plane)
                if city != nil {
                    // FIXME: verify animation
                    animator.DoCastOnMap(tileX, tileY, 44, spell.Sound, func (x int, y int, animationFrame int) {})
                    player.Banished = false

                    for _, check := range player.Cities {
                        check.RemoveBuilding(building.BuildingSummoningCircle)
                        check.RemoveBuilding(building.BuildingFortress)
                    }

                    city.Buildings.Insert(buildinglib.BuildingFortress)
                    city.Buildings.Insert(buildinglib.BuildingSummoningCircle)
                    player.Wizard.Race = city.Race
                }
            }

            eventGroup.AddEvent(&GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: LocationTypeFriendlyCity, SelectedFunc: selected})

        case "Plane Shift":
            selected := func (animator CastAnimator, model *GameModel, tileX int, tileY int){
                animator.DoCastOnMap(tileX, tileY, 3, spell.Sound, func (x int, y int, animationFrame int) {})

                stack := player.FindStack(tileX, tileY, model.Plane)
                if stack != nil {
                    err := model.PlaneShift(stack, player)
                    if err != nil {
                        model.Events <- &GameEventNotice{Message: fmt.Sprintf("%v", err)}
                    } else {
                        model.Plane = stack.Plane()
                    }
                }
            }

            eventGroup.AddEvent(&GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: LocationTypeFriendlyUnit, SelectedFunc: selected})

        case "Subversion":
            eventGroup.AddEvent(&GameEventSubversion{Player: player, Spell: spell})

        case "Death Wish":
            after := func() {
                cityStackInfo := model.ComputeCityStackInfo()

                for _, owner := range model.Players {
                    if owner == player {
                        continue
                    }

                    for _, stack := range owner.Stacks {

                        city := cityStackInfo.FindCity(stack.X(), stack.Y(), stack.Plane())
                        if city != nil && !city.CanTarget(spell) {
                            continue
                        }

                        for _, unit := range stack.Units() {
                            ignore := unit.GetRace() == data.RaceFantastic

                            if unit.HasEnchantment(data.UnitEnchantmentChaosChannelsDemonWings) ||
                               unit.HasEnchantment(data.UnitEnchantmentChaosChannelsDemonSkin) ||
                               unit.HasEnchantment(data.UnitEnchantmentChaosChannelsFireBreath) {
                                   ignore = false
                            }

                            if ignore {
                                continue
                            }

                            resistance := combat.GetResistanceFor(unit, data.DeathMagic)
                            if rand.N(10) + 1 > resistance {
                                owner.RemoveUnit(unit)
                            }
                        }
                    }
                }
            }

            eventGroup.AddEvent(&GameEventCastGlobalEnchantment{Player: player, Enchantment: data.DeathWish, After: after})

        case "Black Wind":
            selected := func (animator CastAnimator, model *GameModel, tileX int, tileY int){
                stack, owner := model.FindStack(tileX, tileY, model.Plane)
                if stack != nil {

                    city, _ := model.FindCity(tileX, tileY, model.Plane)
                    if city != nil && (!city.CanTarget(spell) || city.CheckDispel(spell)) {
                        model.ShowFizzleSpell(spell, player)
                        return
                    }

                    animator.DoCastOnMap(tileX, tileY, 14, spell.Sound, func (x int, y int, animationFrame int) {})

                    for _, unit := range stack.Units() {
                        applyBlackWind(unit, func() int { return rand.N(10) + 1 })
                        if unit.GetHealth() <= 0 {
                            owner.RemoveUnit(unit)
                        }
                    }

                }
            }

            eventGroup.AddEvent(&GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: LocationTypeEnemyUnit, SelectedFunc: selected})

        case "Stasis":
            selected := func (animator CastAnimator, model *GameModel, tileX int, tileY int){
                stack, _ := model.FindStack(tileX, tileY, model.Plane)
                if stack != nil {

                    // FIXME: I think this check isn't needed because the SelectLocationForSpell should prevent selecting a city tile
                    city, _ := model.FindCity(tileX, tileY, model.Plane)
                    if city != nil && !city.CanTarget(spell) {
                        model.ShowFizzleSpell(spell, player)
                        return
                    }

                    if city != nil && city.CheckDispel(spell) {
                        model.ShowFizzleSpell(spell, player)
                        return
                    }

                    animator.DoCastOnMap(tileX, tileY, 53, spell.Sound, func (x int, y int, animationFrame int) {})

                    // FIXME: maybe apply a Stasis unit enchantment so the user can see the unit is under the stasis effect?
                    for _, unit := range stack.Units() {
                        unit.SetBusy(units.BusyStatusStasis)
                    }

                }
            }

            eventGroup.AddEvent(&GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: LocationTypeEnemyUnit, SelectedFunc: selected})
        case "Spell Binding":
            eventGroup.AddEvent(&GameEventSpellBinding{Player: player, Spell: spell})

        case "Great Unsummoning":
            after := func(){
                cityStackInfo := model.ComputeCityStackInfo()

                for _, player := range model.Players {
                    for _, stack := range player.Stacks {

                        city := cityStackInfo.FindCity(stack.X(), stack.Y(), stack.Plane())
                        if city != nil && !city.CanTarget(spell) {
                            continue
                        }

                        for _, unit := range stack.Units() {
                            if unit.GetRace() == data.RaceFantastic {

                                if unit.HasEnchantment(data.UnitEnchantmentSpellLock) ||
                                unit.HasEnchantment(data.UnitEnchantmentChaosChannelsDemonWings) ||
                                unit.HasEnchantment(data.UnitEnchantmentChaosChannelsDemonSkin) ||
                                unit.HasEnchantment(data.UnitEnchantmentChaosChannelsFireBreath) ||
                                unit.HasAbility(data.AbilityMagicImmunity) {
                                    continue
                                }

                                resistance := combat.GetResistanceFor(unit, data.SorceryMagic)
                                if rand.N(10) + 1 > resistance - 3 {
                                    player.RemoveUnit(unit)
                                }
                            }
                        }
                    }
                }

                model.RefreshUI()
            }

            eventGroup.AddEvent(&GameEventCastGlobalEnchantment{Player: player, Enchantment: data.GreatUnsummoning, After: after})

        case "Nature's Cures":
            selected := func (animator CastAnimator, model *GameModel, tileX int, tileY int){
                stack := player.FindStack(tileX, tileY, model.Plane)
                if stack != nil {
                    // heal all units that aren't undead or death fantastic
                    stack.NaturalHeal(1)
                    animator.DoCastOnMap(tileX, tileY, 0, spell.Sound, func (x int, y int, animationFrame int) {})
                }
            }

            eventGroup.AddEvent(&GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: LocationTypeFriendlyUnit, SelectedFunc: selected})

        case "Resurrection":
            heroes := player.GetDeadHeroes()
            if len(heroes) == 0 {
                eventGroup.AddEvent(&GameEventNotice{Message: "No dead heroes to resurrect"})
            } else if player.FreeHeroSlots() == 0 {
                eventGroup.AddEvent(&GameEventNotice{Message: "No free hero slots to resurrect hero"})
            } else {
                // show selection box for all dead heroes

                eventGroup.AddEvent(&GameEventResurrectHero{Player: player, Heroes: heroes, Spell: spell})
            }

        case "Earthquake":
            selected := func (animator CastAnimator, model *GameModel, tileX int, tileY int){
                city, owner := model.FindCity(tileX, tileY, model.Plane)
                if city != nil {
                    animator.PlaySound(spell.Sound)

                    // we could clone the city, call model.DoEarthquake on the original city first,
                    // pass in the clone to ShowCityEarthquake along with the buildings that got
                    // destroyed, and then the updated buildings would be that set

                    clonedCity := city.Clone()
                    _, _, buildings := model.DoEarthquake(city, owner)
                    destroyed := set.NewSet(buildings...)

                    animator.ShowCityEarthquake(clonedCity, owner, destroyed)
                }

                animator.Pause()
            }

            eventGroup.AddEvent(&GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: LocationTypeEnemyCity, SelectedFunc: selected})

        case "Ice Storm":
            selected := func (animator CastAnimator, model *GameModel, tileX int, tileY int){
                city, _ := model.FindCity(tileX, tileY, model.Plane)
                if city != nil {
                    if city.CheckDispel(spell) {
                        model.ShowFizzleSpell(spell, player)
                        return
                    }
                }

                enemyStack, enemy := model.FindStack(tileX, tileY, model.Plane)

                animator.DoCastOnMap(tileX, tileY, 10, spell.Sound, func (x int, y int, animationFrame int) {})

                for _, unit := range enemyStack.Units() {
                    combat.ApplyAreaDamage(&UnitDamageWrapper{StackUnit: unit}, 6, units.DamageCold, 0)
                    if unit.GetHealth() <= 0 {
                        enemy.RemoveUnit(unit)
                    }
                }

                animator.Pause()
            }

            eventGroup.AddEvent(&GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: LocationTypeEnemyUnit, SelectedFunc: selected})
        case "Fire Storm":
            selected := func (animator CastAnimator, model *GameModel, tileX int, tileY int){
                city, _ := model.FindCity(tileX, tileY, model.Plane)
                if city != nil && city.CheckDispel(spell) {
                    model.ShowFizzleSpell(spell, player)
                    return
                }

                enemyStack, enemy := model.FindStack(tileX, tileY, model.Plane)

                animator.DoCastOnMap(tileX, tileY, 6, spell.Sound, func (x int, y int, animationFrame int) {})

                for _, unit := range enemyStack.Units() {
                    combat.ApplyAreaDamage(&UnitDamageWrapper{StackUnit: unit}, 8, units.DamageImmolation, 0)
                    if unit.GetHealth() <= 0 {
                        enemy.RemoveUnit(unit)
                    }
                }

                animator.Pause()
            }

            eventGroup.AddEvent(&GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: LocationTypeEnemyUnit, SelectedFunc: selected})

        case "Disjunction", "Disjunction True":
            eventGroup.AddEvent(&GameEventDisjunctionUI{Player: player, Spell: spell})

        case "Create Artifact", "Enchant Item":
            eventGroup.AddEvent(&GameEventSummonArtifact{Player: player})
            eventGroup.AddEvent(&GameEventVault{CreatedArtifact: player.CreateArtifact, Player: player})
            player.CreateArtifact = nil
        case "Earth Lore":
            selected := func (animator CastAnimator, model *GameModel, centerX int, centerY int){
                plane := model.Plane
                animator.DoCastOnMap(centerX, centerY, 45, spell.Sound, func (x int, y int, animationFrame int) {})

                // Reveal geography without granting sight of enemy units or making diplomatic contact.
                player.ExploreFogRect(image.Rect(centerX - 7, centerY - 6, centerX + 7, centerY + 6), plane)
            }

            eventGroup.AddEvent(&GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: LocationTypeViewport, SelectedFunc: selected})
        case "Call the Void":
            selected := func (animator CastAnimator, model *GameModel, tileX int, tileY int){
                chosenCity, owner := model.FindCity(tileX, tileY, model.Plane)

                if chosenCity.CheckDispel(spell) {
                    model.ShowFizzleSpell(spell, player)
                    return
                }

                // FIXME: verify the animation and sound. The spell index is 102
                animator.DoCastOnMap(tileX, tileY, 12, 72, func (x int, y int, animationFrame int) {})
                model.doCallTheVoid(chosenCity, owner)
            }

            eventGroup.AddEvent(&GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: LocationTypeEnemyCity, SelectedFunc: selected})
        case "Change Terrain":
            selected := func (animator CastAnimator, model *GameModel, tileX int, tileY int){

                var applyOnce sync.Once

                apply := func() {
                    applyOnce.Do(func() {
                        mapObject := model.CurrentMap()
                        switch mapObject.GetTile(tileX, tileY).Tile.TerrainType() {
                            case terrain.Desert, terrain.Forest, terrain.Hill, terrain.Swamp:
                                mapObject.Map.SetTerrainAt(tileX, tileY, terrain.Grass, mapObject.Data, mapObject.Plane)
                            case terrain.Grass:
                                mapObject.Map.SetTerrainAt(tileX, tileY, terrain.Forest, mapObject.Data, mapObject.Plane)
                            case terrain.Volcano:
                                mapObject.RemoveVolcano(tileX, tileY)
                            case terrain.Mountain:
                                mapObject.Map.SetTerrainAt(tileX, tileY, terrain.Hill, mapObject.Data, mapObject.Plane)
                        }
                    })
                }

                // make sure the terrain is changed even if the animator doesn't do anything
                defer func() {
                    apply()
                    model.RefreshUI()
                }()

                doCastChangeTerrain(animator, tileX, tileY, apply)
            }

            eventGroup.AddEvent(&GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: LocationTypeChangeTerrain, SelectedFunc: selected})
        case "Cruel Unminding":
            model.doCastCruelUnminding(player, spell, eventGroup)
        case "Drain Power":
            model.doCastDrainPower(player, spell, eventGroup)
        case "Transmute":
            eventGroup.AddEvent(&GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: LocationTypeTransmute, SelectedFunc: doCastTransmute})
        case "Raise Volcano":
            selected := func (animator CastAnimator, model *GameModel, tileX int, tileY int){
                chosenCity, _ := model.FindCity(tileX, tileY, model.Plane)

                // unclear if chaos ward makes the spell fizzle or if this tile just can't be selected
                if chosenCity != nil && chosenCity.CheckDispel(spell) {
                    model.ShowFizzleSpell(spell, player)
                    return
                }

                var applyOnce sync.Once

                apply := func() {
                    applyOnce.Do(func() {
                        mapObject := model.CurrentMap()
                        mapObject.Map.SetTerrainAt(tileX, tileY, terrain.Grass, mapObject.Data, mapObject.Plane)
                        mapObject.SetBonus(tileX, tileY, data.BonusNone)
                    })
                }

                postApply := func() {
                    mapObject := model.CurrentMap()
                    mapObject.SetVolcano(tileX, tileY, player)

                    // volcanoes may destroy buildings if cast in a city
                    for _, player := range model.Players {
                        city := player.FindCity(tileX, tileY, mapObject.Plane)
                        if city != nil {
                            for _, building := range city.Buildings.Values() {
                                if rand.N(100) < 15 {
                                    city.Buildings.Remove(building)
                                }
                            }
                        }
                    }
                }

                defer func() {
                    apply()
                    postApply()
                    model.RefreshUI()
                }()

                doCastRaiseVolcano(animator, tileX, tileY, player, apply)
            }

            eventGroup.AddEvent(&GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: LocationTypeRaiseVolcano, SelectedFunc: selected})
        case "Spell Blast":
            model.doCastSpellBlast(player, eventGroup)
        case "Enchant Road":
            doCast := func (animator CastAnimator, model *GameModel, tileX int, tileY int) {
                doCastEnchantRoad(animator, model, tileX, tileY)

                useMap := model.CurrentMap()

                // all roads in a 5x5 square around the target tile should become enchanted
                for dx := -2; dx <= 2; dx++ {
                    for dy := -2; dy <= 2; dy++ {
                        cx := useMap.WrapX(tileX + dx)
                        cy := tileY + dy
                        if cy < 0 || cy >= useMap.Height() {
                            continue
                        }

                        if useMap.ContainsRoad(cx, cy) {
                            useMap.SetRoad(cx, cy, true)
                        }
                    }
                }
            }

            eventGroup.AddEvent(&GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: LocationTypeAny, SelectedFunc: doCast})

        case "Corruption":
            selected := func (animator CastAnimator, model *GameModel, tileX int, tileY int){
                chosenCity, _ := model.FindCity(tileX, tileY, model.Plane)

                // FIXME: it's not obvious if Chaos Ward prevents Corruption from being cast on city center. Left it here because it sounds logical
                if chosenCity != nil && chosenCity.CheckDispel(spell) {
                    model.ShowFizzleSpell(spell, player)
                    return
                }

                var applyOnce sync.Once

                apply := func() {
                    applyOnce.Do(func() {
                        mapObject := model.CurrentMap()
                        if tileX >= 0 || tileY < mapObject.Map.Rows() {
                            tileX = mapObject.WrapX(tileX)
                            mapObject.SetCorruption(tileX, tileY)
                        }
                    })
                }

                defer func() {
                    apply()
                    model.RefreshUI()
                }()

                doCastCorruption(animator, tileX, tileY, apply)
            }

            eventGroup.AddEvent(&GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: LocationTypeLand, SelectedFunc: selected})
        case "Warp Node":
            selected := func (animator CastAnimator, model *GameModel, tileX int, tileY int){
                node := model.CurrentMap().GetMagicNode(tileX, tileY)
                if !canTargetWarpNode(node, player) {
                    return
                }

                animator.DoCastOnMap(tileX, tileY, 13, spell.Sound, func (x int, y int, frame int) {})
                node.Warped = true
                node.WarpedOwner = player
            }
            eventGroup.AddEvent(&GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: LocationTypeEnemyMeldedNode, SelectedFunc: selected})
        case "Disenchant Area":

            selected := func (animator CastAnimator, model *GameModel, tileX int, tileY int){
                doDisenchantArea(animator, player, spell, false, tileX, tileY, model)
            }

            eventGroup.AddEvent(&GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: LocationTypeDisenchant, SelectedFunc: selected})
        case "Disenchant True":

            selected := func (animator CastAnimator, model *GameModel, tileX int, tileY int){
                doDisenchantArea(animator, player, spell, true, tileX, tileY, model)
            }

            eventGroup.AddEvent(&GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: LocationTypeDisenchant, SelectedFunc: selected})
        case "Wall of Stone":
            after := func (city *citylib.City) bool {
                if city.ProducingBuilding == building.BuildingCityWalls {
                    city.ProducingBuilding = building.BuildingTradeGoods
                }
                return true
            }
            model.doCastNewCityBuilding(spell, player, LocationTypeFriendlyCity, building.BuildingCityWalls, "This city already has a Wall of Stone", after, eventGroup)
        case "Summoning Circle":
            after := func(chosenCity *citylib.City) bool {
                for _, city := range player.Cities {
                    if city != chosenCity && city.Buildings.Contains(building.BuildingSummoningCircle) {
                        city.Buildings.Remove(building.BuildingSummoningCircle)
                        break
                    }
                }
                return true
            }
            model.doCastNewCityBuilding(spell, player, LocationTypeFriendlyCity, building.BuildingSummoningCircle, "Your summoning circle is already in this city", after, eventGroup)
        case "Move Fortress":
            after := func(chosenCity *citylib.City) bool {
                player.Wizard.Race = chosenCity.Race

                for _, city := range player.Cities {
                    if city != chosenCity && city.Buildings.Contains(building.BuildingFortress) {
                        city.Buildings.Remove(building.BuildingFortress)

                        if city.Buildings.Contains(building.BuildingSummoningCircle) {
                            chosenCity.Buildings.Insert(building.BuildingSummoningCircle)
                            city.Buildings.Remove(building.BuildingSummoningCircle)
                        }
                        break
                    }
                }

                player.UpdateUnrest()

                return true
            }
            model.doCastNewCityBuilding(spell, player, LocationTypeFriendlyCity, building.BuildingFortress, "Your fortress is already in this city", after, eventGroup)
        case "Word of Recall":
            before := func (unit units.StackUnit) bool {
                summonCity := player.FindSummoningCity()
                if summonCity == nil {
                    return false
                }

                if unit.GetPlane() == summonCity.Plane && unit.GetX() == summonCity.X && unit.GetY() == summonCity.Y {
                    eventGroup.AddEvent(&GameEventNotice{Message: "Your unit is already in this city"})
                    return false
                }

                // Word of Recall can teleport between planes even under Planar Seal.
                return true
            }
            after := func (unit units.StackUnit) bool {
                model.RelocateUnit(player, unit)

                return true
            }
            model.doCastOnUnit(player, spell, 1, before, after, eventGroup)

        default:
            log.Printf("Warning: casting unhandled spell '%v'", spell.Name)
    }
}

func (model *GameModel) castGlobalEnchantment(enchantment data.Enchantment, player *playerlib.Player, eventGroup *EventGroup) {
    if !player.GlobalEnchantments.Contains(enchantment) {
        eventGroup.AddEvent(&GameEventCastGlobalEnchantment{Player: player, Enchantment: enchantment, After: func(){
            model.ApplyGlobalEnchantment(enchantment, player)
        }})
        player.GlobalEnchantments.Insert(enchantment)
        model.RefreshUI()
    }
}

// apply effects for a global enchantment
func (model *GameModel) ApplyGlobalEnchantment(enchantment data.Enchantment, player *playerlib.Player) {
    switch enchantment {
        case data.EnchantmentAwareness: model.doExploreFogForAwareness(player)
        case data.EnchantmentNatureAwareness:
            player.LiftFogAll(data.PlaneArcanus)
            player.LiftFogAll(data.PlaneMyrror)
            model.discoverWizards()
        case data.EnchantmentGreatWasting:
            for _, player := range model.Players {
                player.UpdateUnrest()
            }
        case data.EnchantmentArmageddon:
            for _, player := range model.Players {
                player.UpdateUnrest()
            }
        case data.EnchantmentJustCause:
            player.UpdateUnrest()
        case data.EnchantmentHolyArms:
            // all units implicitly have holy weapon, so the actual enchantment is removed from all units
            for unit := range player.Units() {
                unit.RemoveEnchantment(data.UnitEnchantmentHolyWeapon)
            }
        case data.EnchantmentAuraOfMajesty:
            for _, other := range player.GetKnownPlayers() {
                other.AdjustDiplomaticRelation(player, 10)
                player.AdjustDiplomaticRelation(other, 10)
            }

    }
}

func (game *Game) MakeResurrectionUI(caster *playerlib.Player, heroes []*herolib.Hero, resurrectionSound int) (*uilib.UIElementGroup, context.Context) {
    group := uilib.MakeGroup()

    quit, cancel := context.WithCancel(context.Background())

    var layer uilib.UILayer = 1

    uiX := 40
    uiY := 1

    specialFonts := MakeSpellSpecialUIFonts(game.Cache)

    var selectedHero *herolib.Hero
    selectedHero = heroes[0]

    // background
    group.AddElement(&uilib.UIElement{
        Layer: layer,
        Draw: func(element *uilib.UIElement, screen *ebiten.Image){
            background, _ := game.ImageCache.GetImage("spellscr.lbx", 45, 0)
            var options ebiten.DrawImageOptions
            options.GeoM.Translate(float64(uiX), float64(uiY))
            scale.DrawScaled(screen, background, &options)

            specialFonts.BigOrange.PrintOptions(screen, float64(uiX + background.Bounds().Dx() / 2), float64(uiY + 10), font.FontOptions{Justify: font.FontJustifyCenter, Scale: scale.ScaleAmount, DropShadow: true, Options: &options}, "Select hero to resurrect")

            if selectedHero != nil {
                specialFonts.BigOrange.PrintOptions(screen, float64(uiX + background.Bounds().Dx() / 2), float64(uiY + background.Bounds().Dy() - 20), font.FontOptions{Justify: font.FontJustifyCenter, Scale: scale.ScaleAmount, DropShadow: true, Options: &options}, selectedHero.GetFullName())
            }
        },
        Hack: func(element *uilib.UIElement) {
            cancel()
        },
        /*
        NotLeftClicked: func(element *uilib.UIElement) {
            cancel()
        },
        */
    })

    gridX := 0
    gridY := 0
    for _, hero := range slices.SortedFunc(slices.Values(heroes), func (hero1 *herolib.Hero, hero2 *herolib.Hero) int {
        return cmp.Compare(hero1.Name, hero2.Name)
    }) {
        lbxFile, lbxIndex := hero.GetPortraitLbxInfo()
        pic, _ := game.ImageCache.GetImage(lbxFile, lbxIndex, 0)
        if pic == nil {
            log.Printf("Error with hero picture: %v", hero.Name)
            continue
        }

        gridWidth := 18
        gridHeight := 18
        gapX := 7
        gapY := 6

        xPos := uiX + 13 + gridX * (gridWidth + gapX)
        yPos := uiY + 26 + gridY * (gridHeight + gapY)

        rect := image.Rect(xPos, yPos, xPos + gridWidth, yPos + gridHeight)
        lookTime := 0
        maxLookTime := 20
        group.AddElement(&uilib.UIElement{
            Layer: layer,
            Order: 1,
            Rect: rect,
            Inside: func(element *uilib.UIElement, x int, y int) {
                selectedHero = hero
                lookTime = min(lookTime + 1, maxLookTime)
            },
            NotInside: func(element *uilib.UIElement) {
                if selectedHero == hero {
                    selectedHero = nil
                }

                lookTime = max(lookTime - 1, 0)
            },
            LeftClick: func(element *uilib.UIElement) {
                cancel()
                hero.SetStatus(herolib.StatusEmployed)
                caster.AddHeroToSummoningCircle(hero)
                game.Model.ResolveStackAt(hero.GetX(), hero.GetY(), hero.GetPlane())

                summoningCity := caster.FindSummoningCity()
                if summoningCity != nil {
                    game.Model.Plane = summoningCity.Plane
                    game.Events <- &GameEventInvokeRoutine{
                        Routine: func (yield coroutine.YieldFunc) {
                            game.doCastOnMap(yield, summoningCity.X, summoningCity.Y, 3, resurrectionSound, func (x int, y int, animationFrame int) {})
                            game.RefreshUI()
                        },
                    }
                }
            },
            Draw: func(element *uilib.UIElement, screen *ebiten.Image){
                var options ebiten.DrawImageOptions
                options.GeoM.Scale(float64(gridWidth) / float64(pic.Bounds().Dx()), float64(gridHeight) / float64(pic.Bounds().Dy()))
                options.GeoM.Translate(float64(rect.Min.X), float64(rect.Min.Y))

                if lookTime > 0 {
                    options.ColorScale.SetR(1.0 + float32(lookTime) / float32(maxLookTime) / 2)
                    options.ColorScale.SetG(1.0 + float32(lookTime) / float32(maxLookTime) / 2)
                }

                scale.DrawScaled(screen, pic, &options)
            },
        })

        gridX += 1
        if gridX == 6 {
            gridX = 0
            gridY += 1
        }
    }

    return group, quit
}

type SelectedEnchantmentFunc func(data.Enchantment, *playerlib.Player, *string, image.Rectangle, *util.AlphaFadeFunc)

func (game *Game) MakeSpellBindingUI(caster *playerlib.Player, spell spellbook.Spell) (*uilib.UIElementGroup, context.Context, error) {
    var group *uilib.UIElementGroup
    var quit context.Context
    var cancel context.CancelFunc

    // ugly to need this here
    fadeSpeed := 7

    // A func for creating a sparks element when a target is selected
    createSparksElement := func (faceRect image.Rectangle, fader *util.AlphaFadeFunc) *uilib.UIElement {
        sparksCreationTick := group.Counter // Needed for sparks animation
        return &uilib.UIElement{
            Layer: 2,
            Draw: func(element *uilib.UIElement, screen *ebiten.Image) {
                const ticksPerFrame = 5
                frameToShow := int((group.Counter - sparksCreationTick) / ticksPerFrame) % 6
                background, _ := game.ImageCache.GetImage("specfx.lbx", 40, frameToShow)
                var options ebiten.DrawImageOptions
                options.ColorScale.ScaleAlpha((*fader)())
                options.GeoM.Translate(float64(faceRect.Min.X - 5), float64(faceRect.Min.Y - 10))
                scale.DrawScaled(screen, background, &options)
            },
        }
    }

    selectedEnchantment := func (enchantment data.Enchantment, owner *playerlib.Player, uiTitle *string, faceRect image.Rectangle, fader *util.AlphaFadeFunc) {
        dispelStrength := 20000

        allSpells := game.AllSpells()
        targetSpell := allSpells.FindByName(enchantment.String())

        sound, err := audio.LoadSound(game.Cache, spell.Sound)
        if err == nil {
            sound.Play()
        }

        group.AddElement(createSparksElement(faceRect, fader))
        success := false

        if spellbook.RollDispelChance(spellbook.ComputeDispelChance(dispelStrength, targetSpell.Cost(true), targetSpell.Magic, &owner.Wizard)) {
            success = true
            owner.RemoveEnchantment(enchantment)
            caster.AddEnchantment(enchantment)

            game.Model.ApplyGlobalEnchantment(enchantment, caster)
        }

        group.AddDelay(60, func(){
            if success {
                *uiTitle = fmt.Sprintf("%s has been stolen", enchantment.String())
            } else {
                *uiTitle = "Spell binding failed"
            }
            group.AddDelay(113, func(){
                *fader = group.MakeFadeOut(uint64(fadeSpeed))
                group.AddDelay(7, func(){
                    cancel()
                })
            })
        })

    }

    var err error
    group, quit, cancel, err = game.makeGlobalEnchantmentSelectionUI(caster, spell, selectedEnchantment)
    return group, quit, err
}

func (game *Game) MakeDisjunctionUI(caster *playerlib.Player, spell spellbook.Spell) (*uilib.UIElementGroup, context.Context, error) {
    dispelStrength := spell.Cost(true)
    if spell.Name == "Disjunction True" {
        dispelStrength *= 3
    }

    if caster.Wizard.RetortEnabled(data.RetortRunemaster) {
        dispelStrength *= 2
    }

    var quit context.Context
    var cancel context.CancelFunc
    var group *uilib.UIElementGroup

    // ugly to need this here
    fadeSpeed := 7

    // A func for creating a sparks element when a target is selected
    createSparksElement := func (faceRect image.Rectangle, fader *util.AlphaFadeFunc) *uilib.UIElement {
        sparksCreationTick := group.Counter // Needed for sparks animation
        return &uilib.UIElement{
            Layer: 2,
            Draw: func(element *uilib.UIElement, screen *ebiten.Image) {
                const ticksPerFrame = 5
                frameToShow := int((group.Counter - sparksCreationTick) / ticksPerFrame) % 6
                background, _ := game.ImageCache.GetImage("specfx.lbx", 40, frameToShow)
                var options ebiten.DrawImageOptions
                options.ColorScale.ScaleAlpha((*fader)())
                options.GeoM.Translate(float64(faceRect.Min.X - 5), float64(faceRect.Min.Y - 10))
                scale.DrawScaled(screen, background, &options)
            },
        }
    }

    selectedEnchantment := func (enchantment data.Enchantment, owner *playerlib.Player, uiTitle *string, faceRect image.Rectangle, fader *util.AlphaFadeFunc) {
        allSpells := game.AllSpells()
        targetSpell := allSpells.FindByName(enchantment.String())

        group.AddElement(createSparksElement(faceRect, fader))
        // FIXME: verify this sound
        sound, err := audio.LoadSound(game.Cache, 29)
        if err == nil {
            sound.Play()
        }

        success := false

        if spellbook.RollDispelChance(spellbook.ComputeDispelChance(dispelStrength, targetSpell.Cost(true), targetSpell.Magic, &owner.Wizard)) {
            // show an animation/play a sound?
            owner.RemoveEnchantment(enchantment)
            success = true
        }

        group.AddDelay(60, func(){
            if success {
                *uiTitle = fmt.Sprintf("%s has been disjuncted", enchantment.String())
            } else {
                *uiTitle = "Disjunction failed"
            }
            group.AddDelay(113, func(){
                *fader = group.MakeFadeOut(uint64(fadeSpeed))
                group.AddDelay(7, func(){
                    cancel()
                })
            })
        })
    }

    var err error
    group, quit, cancel, err = game.makeGlobalEnchantmentSelectionUI(caster, spell, selectedEnchantment)
    return group, quit, err
}

func (game *Game) makeGlobalEnchantmentSelectionUI(caster *playerlib.Player, spell spellbook.Spell, selectedEnchantment SelectedEnchantmentFunc) (*uilib.UIElementGroup, context.Context, context.CancelFunc, error) {
    group := uilib.MakeGroup()
    quit, cancel := context.WithCancel(context.Background())

    fadeSpeed := 7

    fader := group.MakeFadeIn(uint64(fadeSpeed))

    const uiX = 30

    specialFonts := MakeSpellSpecialUIFonts(game.Cache)

    header := "Select a spell to disjunct."

    group.AddElement(&uilib.UIElement{
        Layer: 1,
        Draw: func(element *uilib.UIElement, screen *ebiten.Image){
            background, _ := game.ImageCache.GetImage("spellscr.lbx", 1, 0)
            var options ebiten.DrawImageOptions
            options.ColorScale.ScaleAlpha(fader())
            options.GeoM.Translate(uiX, 1)
            scale.DrawScaled(screen, background, &options)

            specialFonts.BigOrange.PrintOptions(screen, float64(uiX + background.Bounds().Dx() / 2), 5, font.FontOptions{Justify: font.FontJustifyCenter, Scale: scale.ScaleAmount, DropShadow: true, Options: &options}, header)
        },
        // a hack to get around go vet complaining that cancel is never called
        Hack: func(element *uilib.UIElement) {
            cancel()
        },
        // maybe click away raises a confirmation box that asks if you want to cancel the spell?
        /*
        NotLeftClicked: func(element *uilib.UIElement) {
            // log.Printf("Cancel ui")
            fader = group.MakeFadeOut(uint64(fadeSpeed))
            group.AddDelay(uint64(fadeSpeed), cancel)
        },
        */
    })

    // count how many enchantments are available to disjunction
    // if this remains 0 then there are no options, so this function will return an error
    enchantmentOptions := 0

    fonts := fontslib.MakeMagicViewFonts(game.Cache)

    enabled := true

    // FIXME: only show enchantments of known players?
    for index, player := range caster.GetKnownPlayers() {
        brokenCrystalPicture, _ := game.ImageCache.GetImage("magic.lbx", 51, 0)
        portrait, _ := game.ImageCache.GetImage("lilwiz.lbx", mirror.GetWizardPortraitIndex(player.Wizard.Base, player.GetBanner()), 0)

        yBase := 15 + 46 * index

        faceRect := util.ImageRect(uiX + 8, yBase, portrait)

        group.AddElement(&uilib.UIElement{
            Layer: 1,
            Draw: func(element *uilib.UIElement, screen *ebiten.Image){
                var options ebiten.DrawImageOptions
                options.ColorScale.ScaleAlpha(fader())
                options.GeoM.Translate(uiX + 8, float64(yBase))
                if player.Defeated {
                    scale.DrawScaled(screen, brokenCrystalPicture, &options)
                } else {
                    scale.DrawScaled(screen, portrait, &options)
                }
            },
        })

        minIndex := 0

        var enchantmentList []*uilib.UIElement

        for enchantmentIndex, enchantment := range slices.SortedFunc(slices.Values(player.GlobalEnchantments.Values()), cmp.Compare) {
            enchantmentOptions += 1

            y := yBase + 5 + 13 * enchantmentIndex
            var options ebiten.DrawImageOptions

            shadow := font.FontOptions{DropShadow: true, Scale: scale.ScaleAmount, Options: &options}

            rect := image.Rect(uiX + 75, y, uiX + 75 + 100, y + 13)
            hover := false
            enchantmentList = append(enchantmentList, &uilib.UIElement{
                Layer: 1,
                Order: 1,
                Rect: rect,
                Inside: func(element *uilib.UIElement, x int, y int) {
                    hover = true
                },
                NotInside: func(element *uilib.UIElement) {
                    hover = false
                },
                RightClick: func(element *uilib.UIElement) {
                    if !enabled {
                        return
                    }

                    helpEntries := game.Help.GetEntriesByName(enchantment.String())
                    if helpEntries != nil {
                        group.AddElement(uilib.MakeHelpElementWithLayer(group, game.Cache, &game.ImageCache, 2, helpEntries[0], helpEntries[1:]...))
                    }
                },
                LeftClick: func(element *uilib.UIElement) {
                    if enabled && enchantmentIndex - minIndex >= 0 && enchantmentIndex - minIndex < 3 {
                        selectedEnchantment(enchantment, player, &header, faceRect, &fader)
                    }
                },
                Draw: func(element *uilib.UIElement, screen *ebiten.Image){
                    if enchantmentIndex - minIndex >= 0 && enchantmentIndex - minIndex < 3 {
                        options.ColorScale.Reset()
                        options.ColorScale.ScaleAlpha(fader())
                        options.ColorScale.SetR(1)
                        options.ColorScale.SetG(1)
                        options.ColorScale.SetB(1)

                        if hover {
                            options.ColorScale.SetR(2)
                            options.ColorScale.SetG(2)
                        }

                        fonts.NormalFont.PrintOptions(screen, float64(element.Rect.Min.X + 2), float64(element.Rect.Min.Y), shadow, enchantment.String())
                    }
                },
            })
        }

        group.AddElements(enchantmentList)

        if len(enchantmentList) > 3 {
            scroll := func (direction int) {
                minIndex += direction
                if minIndex < 0 {
                    minIndex = 0
                }
                if minIndex > len(enchantmentList) - 3 {
                    minIndex = len(enchantmentList) - 3
                }

                for i, element := range enchantmentList {
                    element.Rect.Min.Y = yBase + 5 + 13 * (i - minIndex)
                    element.Rect.Max.Y = element.Rect.Min.Y + 13
                }
            }

            // up arrow
            upClicked := false
            upArrows, _ := game.ImageCache.GetImages("resource.lbx", 32)
            rect := util.ImageRect(uiX + 61, yBase + 5, upArrows[0])
            group.AddElement(&uilib.UIElement{
                Rect: rect,
                Layer: 1,
                Order: 1,
                LeftClick: func(element *uilib.UIElement) {
                    upClicked = true
                },
                LeftClickRelease: func(element *uilib.UIElement) {
                    upClicked = false
                    scroll(-1)
                },
                PlaySoundLeftClick: true,
                Draw: func(element *uilib.UIElement, screen *ebiten.Image){
                    var options ebiten.DrawImageOptions
                    options.ColorScale.ScaleAlpha(fader())
                    options.GeoM.Translate(float64(element.Rect.Min.X), float64(element.Rect.Min.Y))
                    if upClicked {
                        scale.DrawScaled(screen, upArrows[1], &options)
                    } else {
                        scale.DrawScaled(screen, upArrows[0], &options)
                    }
                },
            })

            // down arrow
            downClicked := false
            downArrows, _ := game.ImageCache.GetImages("resource.lbx", 33)
            downRect := util.ImageRect(uiX + 61, yBase + 29, downArrows[0])
            group.AddElement(&uilib.UIElement{
                Rect: downRect,
                Layer: 1,
                Order: 1,
                LeftClick: func(element *uilib.UIElement) {
                    downClicked = true
                },
                LeftClickRelease: func(element *uilib.UIElement) {
                    downClicked = false
                    scroll(1)
                },
                PlaySoundLeftClick: true,
                Draw: func(element *uilib.UIElement, screen *ebiten.Image){
                    var options ebiten.DrawImageOptions
                    options.ColorScale.ScaleAlpha(fader())
                    options.GeoM.Translate(float64(element.Rect.Min.X), float64(element.Rect.Min.Y))
                    if downClicked {
                        scale.DrawScaled(screen, downArrows[1], &options)
                    } else {
                        scale.DrawScaled(screen, downArrows[0], &options)
                    }
                },
            })
        }
    }

    for i := range 4 - len(caster.GetKnownPlayers()) {
        crystalPicture, _ := game.ImageCache.GetImage("magic.lbx", 6, 0)
        index := i + len(caster.GetKnownPlayers())
        group.AddElement(&uilib.UIElement{
            Layer: 1,
            Draw: func(element *uilib.UIElement, screen *ebiten.Image){
                var options ebiten.DrawImageOptions
                options.ColorScale.ScaleAlpha(fader())
                options.GeoM.Translate(uiX + 8, float64(15 + 46 * index))
                scale.DrawScaled(screen, crystalPicture, &options)
            },
        })
    }

    if enchantmentOptions == 0 {
        cancel()
        return nil, quit, cancel, errors.New("There are no global spells to disjunct")
    }

    return group, quit, cancel, nil
}

func (game *Game) MakeSubversionUI(caster *playerlib.Player, spell spellbook.Spell) (*uilib.UIElementGroup, context.Context, error) {
    onTargetSelectCallback := func(targetPlayer *playerlib.Player) (bool, string) {
        if targetPlayer.Defeated || targetPlayer.Banished {
            return false, ""
        }

        for _, player := range game.Model.Players {
            // ignore the wizard that cast subversion
            if player == caster {
                continue
            }

            player.AdjustDiplomaticRelation(targetPlayer, -25)
        }

        return true, fmt.Sprintf("%s has been subverted", targetPlayer.Wizard.Name)
    }

    playersInGame := len(game.Model.Players)
    quit, cancel := context.WithCancel(context.Background())
    wizSelectionUiGroup := makeSelectTargetWizardUI(cancel, game.Cache, &game.ImageCache, "Choose target for a Subversion spell", 43, spell.Sound, caster, playersInGame, onTargetSelectCallback)
    return wizSelectionUiGroup, quit, nil

    /*
    knownPlayers := len(caster.GetKnownPlayers())
    alive := 0
    for _, player := range knownPlayers {
        if !player.Defeated {
            alive += 1
        }
    }

    if alive == 0 {
        return nil, nil, errors.New("No known players to subvert")
    }

    group := uilib.MakeGroup()

    quit, cancel := context.WithCancel(context.Background())

    const uiX = 30
    const uiY = 10

    group.AddElement(&uilib.UIElement{
        Layer: 1,
        Draw: func(element *uilib.UIElement, screen *ebiten.Image){
            background, _ := game.ImageCache.GetImage("spellscr.lbx", 0, 0)
        },
    })

    return group, quit, nil
    */
}

// Returns true if the spell is rolled to be instantly fizzled on cast (caused by spells like Life Force)
// also returns the reason why the fizzle occurred (due to tranquility, supress magic, etc
func (model *GameModel) checkInstantFizzleForCastSpell(player *playerlib.Player, spell spellbook.Spell) (bool, FizzleReason) {
    var dispelChances []FizzleReason

    for _, checkingPlayer := range model.Players {

        // Tranquility effect: if it's a chaos spell, it should either resist a strength 500 dispel check or fizzle right away.
        if spell.IsOfRealm(data.ChaosMagic) {
            // FIXME: Not sure if multiple instances of Tranquility stack or are checked separately.
            if checkingPlayer != player && checkingPlayer.HasEnchantment(data.EnchantmentTranquility) {
                dispelChances = append(dispelChances, FizzleReason{Owner: checkingPlayer, Enchantment: data.EnchantmentTranquility})
            }
        }
        // Life Force effect: if it's a death spell, it should either resist a strength 500 dispel check or fizzle right away.
        if spell.IsOfRealm(data.DeathMagic) {
            // FIXME: Not sure if multiple instances of Life Force stack or are checked separately.
            if checkingPlayer != player && checkingPlayer.HasEnchantment(data.EnchantmentLifeForce) {
                dispelChances = append(dispelChances, FizzleReason{Owner: checkingPlayer, Enchantment: data.EnchantmentLifeForce})
            }
        }

        if checkingPlayer != player && checkingPlayer.HasEnchantment(data.EnchantmentSuppressMagic) {
            dispelChances = append(dispelChances, FizzleReason{Owner: checkingPlayer, Enchantment: data.EnchantmentSuppressMagic})
        }
    }

    for _, reason := range dispelChances {
        if spellbook.RollDispelChance(spellbook.ComputeDispelChance(500, spell.Cost(true), spell.Magic, &player.Wizard)) {
            return true, reason
        }
    }
    return false, FizzleReason{}
}

func (model *GameModel) doCastSpellWard(player *playerlib.Player, spell spellbook.Spell, eventGroup *EventGroup) {
    wards := []data.CityEnchantment{
        data.CityEnchantmentLifeWard, data.CityEnchantmentSorceryWard,
        data.CityEnchantmentNatureWard, data.CityEnchantmentDeathWard,
        data.CityEnchantmentChaosWard,
    }

    var selectCity func (CastAnimator, *GameModel, int, int)
    selectCity = func (animator CastAnimator, model *GameModel, tileX int, tileY int) {
        // FIXME: Show this only for enemies if detect magic is active and the city is known to the human player
        animator.DoMoveCamera(tileX, tileY)
        chosenCity, _ := model.FindCity(tileX, tileY, model.Plane)
        if chosenCity == nil {
            return
        }

        choices := set.NewSet(wards...)

        for _, enchantment := range choices.Values() {
            if chosenCity.HasEnchantment(enchantment) {
                choices.Remove(enchantment)
            }
        }

        if choices.Size() == 0 {
            model.Events <- &GameEventNotice{Message: "No wards are available to cast on this city."}
            model.Events <- &GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: LocationTypeFriendlyCity, SelectedFunc: selectCity}
            return
        }

        quit, cancel := context.WithCancel(context.Background())

        selected := func (ward data.CityEnchantment){
            // invoking cancel removes the selection ui group
            cancel()
            // this yield reference comes from a different time in the ui when the tile was being selected
            // really this should be a GameEvent that shows the enchantment being added

            addCityEnchantment(chosenCity, ward, player.GetBanner())

            animator.DoAddCityEnchantment(chosenCity, player, spell, ward)
        }

        var selections []uilib.Selection

        for _, ward := range slices.SortedFunc(slices.Values(choices.Values()), cmp.Compare) {
            selections = append(selections, uilib.Selection{
                Name: ward.Name(),
                Action: func(){
                    selected(ward)
                },
            })
        }

        uiGroup := animator.MakeSelectionUI(40, 10, "Select a Spell Ward to cast", selections, false)

        /*
        uiGroup := uilib.MakeGroup()
        uiGroup.AddElements(uilib.MakeSelectionUI(uiGroup, game.Cache, &game.ImageCache, 40, 10, "Select a Spell Ward to cast", selections, false))
        */

        model.Events <- &GameEventRunUI{
            Group: uiGroup,
            Quit: quit,
        }
    }

    eventGroup.AddEvent(&GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: LocationTypeFriendlyCity, SelectedFunc: selectCity})
}

func doDisenchantArea(animator CastAnimator, player *playerlib.Player, spell spellbook.Spell, disenchantTrue bool, tileX int, tileY int, model *GameModel) {
    animator.DoCastOnMap(tileX, tileY, 9, spell.Sound, func (x int, y int, animationFrame int){})

    disenchantStrength := spell.Cost(true)
    if disenchantTrue {
        // strength is 3x mana cost
        disenchantStrength = spell.Cost(true) * 3
    }

    if player.Wizard.RetortEnabled(data.RetortRunemaster) {
        disenchantStrength *= 2
    }

    model.disenchantTile(player, tileX, tileY, disenchantStrength, spellbook.RollDispelChance)
}

func (model *GameModel) disenchantTile(player *playerlib.Player, tileX, tileY, disenchantStrength int, roll func(int) bool) {
    allSpells := model.allSpells

    city, _ := model.FindCity(tileX, tileY, model.Plane)
    if city != nil {
        for _, enchantment := range city.Enchantments.Values() {
            if enchantment.Owner != player.GetBanner() {
                spell := allSpells.FindByName(enchantment.Enchantment.SpellName())
                wizard := model.dispelTargetWizard(enchantment.Owner)
                chance := spellbook.ComputeDispelChance(disenchantStrength, spell.Cost(true), spell.Magic, wizard)
                if roll(chance) {
                    city.CancelEnchantment(enchantment.Enchantment, enchantment.Owner)
                }
            }
        }
    }

    stack, owner := model.FindStack(tileX, tileY, model.Plane)
    if stack != nil && owner != player {
        for _, unit := range stack.Units() {
            for _, enchantment := range spellbook.DispelUnitEnchantments(allSpells, unit.GetEnchantments(), disenchantStrength, &owner.Wizard, true, roll) {
                unit.RemoveEnchantment(enchantment)
            }
        }
    }

    magicNode := model.GetMap(model.Plane).GetMagicNode(tileX, tileY)
    if magicNode != nil && magicNode.Warped && magicNode.WarpedOwner != player {
        // Imported games can have warped nodes without a recorded caster.
        wizard := &setup.WizardCustom{}
        if magicNode.WarpedOwner != nil {
            wizard = model.dispelTargetWizard(magicNode.WarpedOwner.GetBanner())
        }
        warpNode := allSpells.FindByName("Warp Node")
        chance := spellbook.ComputeDispelChance(disenchantStrength, warpNode.Cost(true), warpNode.Magic, wizard)
        if roll(chance) {
            magicNode.Warped = false
            magicNode.WarpedOwner = nil
        }
    }
}

func (model *GameModel) dispelTargetWizard(banner data.BannerType) *setup.WizardCustom {
    if owner := model.GetPlayerByBanner(banner); owner != nil {
        return &owner.Wizard
    }
    return &setup.WizardCustom{}
}

func (model *GameModel) doCastOnUnit(player *playerlib.Player, spell spellbook.Spell, animationIndex int, before UnitEnchantmentCallback, after UnitEnchantmentCallback, eventGroup *EventGroup) {
    // AI unit-enchantment casts carry a pre-chosen target. Apply before/after
    // here so Lycanthropy, Chaos Channels, Black Channels, etc. still run,
    // instead of opening the human tile picker.
    if player.IsAI() && player.CastingSpellTarget != nil {
        target := player.CastingSpellTarget
        player.CastingSpellTarget = nil

        if player.FindStackByUnit(target) != nil && before(target) {
            after(target)
        }
        return
    }

    var selected func (animator CastAnimator, model *GameModel, tileX int, tileY int)
    selected = func (animator CastAnimator, model *GameModel, tileX int, tileY int){
        animator.DoMoveCamera(tileX, tileY)
        stack := player.FindStack(tileX, tileY, model.Plane)

        // animator shadows the one from selected
        withUnit := func (animator CastAnimator, unit units.StackUnit) {
            // player didn't select a unit, let them pick a different stack
            if unit == nil {
                eventGroup.AddEvent(&GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: LocationTypeFriendlyUnit, SelectedFunc: selected})
                return
            }

            if !before(unit) {
                eventGroup.AddEvent(&GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: LocationTypeFriendlyUnit, SelectedFunc: selected})
                return
            }

            animator.DoCastOnMap(tileX, tileY, animationIndex, spell.Sound, func (x int, y int, animationFrame int) {})

            after(unit)

            model.RefreshUI()
        }

        if len(stack.Units()) == 1 {
            withUnit(animator, stack.Units()[0])
        } else {
            eventGroup.AddEvent(&GameEventSelectUnitInStack{Player: player, Stack: stack, Selected: withUnit})
        }
    }

    eventGroup.AddEvent(&GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: LocationTypeFriendlyUnit, SelectedFunc: selected})
}

func (model *GameModel) doCastUnitEnchantmentFull(player *playerlib.Player, spell spellbook.Spell, enchantment data.UnitEnchantment, customBefore UnitEnchantmentCallback, customAfter UnitEnchantmentCallback, eventGroup *EventGroup) {
    before := func (unit units.StackUnit) bool {
        if unit.HasEnchantment(enchantment) {
            eventGroup.AddEvent(&GameEventNotice{Message: fmt.Sprintf("That unit already has %v cast on it", spell.Name)})
            return false
        }

        return customBefore(unit)
    }

    after := func (unit units.StackUnit) bool {
        unit.AddEnchantment(enchantment)

        return customAfter(unit)
    }

    model.doCastOnUnit(player, spell, enchantment.CastAnimationIndex(), before, after, eventGroup)
}

func (model *GameModel) doCastUnitEnchantment(player *playerlib.Player, spell spellbook.Spell, enchantment data.UnitEnchantment, eventGroup *EventGroup) {
   model.doCastUnitEnchantmentFull(player, spell, enchantment, noUnitEnchantmentCallback, noUnitEnchantmentCallback, eventGroup)
}

func (game *Game) doSelectUnit(yield coroutine.YieldFunc, player *playerlib.Player, stack *playerlib.UnitStack) units.StackUnit {
    quit := false

    ui := uilib.UI{
        Draw: func(ui *uilib.UI, screen *ebiten.Image){
            ui.StandardDraw(screen)
        },
        LeftClick: func(){
            quit = true
        },
    }

    var chosen units.StackUnit

    var viewUnits []unitview.UnitView
    for _, unit := range stack.Units() {
        viewUnits = append(viewUnits, unit)
    }

    viewElements := unitview.MakeSmallListView(game.Cache, &ui, viewUnits, fmt.Sprintf("%v Units", player.Wizard.Name), func(unit unitview.UnitView){
        quit = true

        if unit != nil {
            stackUnit, ok := unit.(units.StackUnit)
            if ok {
                chosen = stackUnit
            }
        }
    })
    ui.SetElementsFromArray(viewElements)

    yield()

    drawer := game.LastDrawer()
    game.PushDrawer(func(screen *ebiten.Image){
        drawer(screen)
        ui.Draw(&ui, screen)
    })
    defer game.PopDrawer()

    for !quit {
        game.Counter += 1
        ui.StandardUpdate()

        if yield() != nil {
            return nil
        }
    }

    return chosen
}

func (model *GameModel) doSummonHero(player *playerlib.Player, champion bool, eventGroup *EventGroup) {
    // spell fails if there are no hero slots
    if player.FreeHeroSlots() == 0 {
        return
    }

    var choices []*herolib.Hero
    for _, hero := range player.HeroPool {
        // Torin is summoned only through Incarnation.
        if hero == nil || hero.Status != herolib.StatusAvailable || hero.IsChampion() != champion || hero.HeroType == herolib.HeroTorin {
            continue
        }
        if realm := hero.HeroType.RequiredSummoningRealm(); realm != data.MagicNone && player.Wizard.MagicLevel(realm) < 1 {
            continue
        }
        choices = append(choices, hero)
    }

    if len(choices) == 0 && champion {
        // With no available champion, offer a regular hero instead.
        model.doSummonHero(player, false, eventGroup)
        return
    }

    if len(choices) > 0 {
        hero := choices[rand.N(len(choices))]

        summonEvent := GameEventSummonHero{
            Player: player,
            Champion: champion,
            Female: hero.IsFemale(),
        }

        eventGroup.AddEvent(&summonEvent)

        event := GameEventHireHero{
            Hero: hero,
            Player: player,
            Cost: 0,
        }

        eventGroup.AddEvent(&event)

        model.RefreshUI()
    }
}

func (model *GameModel) doIncarnation(player *playerlib.Player, eventGroup *EventGroup) {
    // spell fails if there are no hero slots
    if player.FreeHeroSlots() == 0 {
        return
    }

    for _, hero := range player.HeroPool {
        if hero.HeroType == herolib.HeroTorin && hero.Status != herolib.StatusEmployed {
            // there is no summon hero event, I checked in OG MoM

            event := GameEventHireHero{
                Hero: hero,
                Player: player,
                Cost: 0,
            }

            eventGroup.AddEvent(&event)
            break
        }
    }
}

func (model *GameModel) doSummonUnit(player *playerlib.Player, unit units.Unit, eventGroup *EventGroup) {
    eventGroup.AddEvent(&GameEventSummonUnit{Player: player, Unit: unit})

    summonCity := player.FindSummoningCity()
    if summonCity != nil {
        overworldUnit := units.MakeOverworldUnitFromUnit(unit, summonCity.X, summonCity.Y, summonCity.Plane, player.Wizard.Banner, player.MakeExperienceInfo(), player.MakeUnitEnchantmentProvider())
        player.DidSummonUnit(overworldUnit)
        newUnit := player.AddUnit(overworldUnit)
        model.ResolveStackAt(summonCity.X, summonCity.Y, summonCity.Plane)

        if player.SelectedStack == nil {
            player.SelectedStack = player.FindStack(newUnit.GetX(), newUnit.GetY(), newUnit.GetPlane())
        }

        model.RefreshUI()
    }
}

func (game *Game) showCityEarthquake(yield coroutine.YieldFunc, city *citylib.City, player *playerlib.Player, destroyed *set.Set[buildinglib.Building]) {
    ui, quit, updateDestroyed, err := cityview.MakeEarthquakeView(game.Cache, city, player)
    if err != nil {
        log.Printf("Error making new building view: %v", err)
        return
    }

    oldDrawer := game.LastDrawer()

    game.PushDrawer(func(screen *ebiten.Image){
        oldDrawer(screen)
        ui.Draw(ui, screen)
    })
    defer game.PopDrawer()

    counter := game.Counter

    yield()

    for quit.Err() == nil && game.Counter < counter + 120 {
        game.Counter += 1
        ui.StandardUpdate()
        if yield() != nil {
            return
        }
    }

    updateDestroyed(destroyed)

    counter = game.Counter

    for quit.Err() == nil && game.Counter < counter + 180 {
        game.Counter += 1
        ui.StandardUpdate()
        if yield() != nil {
            return
        }
    }

    // absorb left click
    yield()

}

func (game *Game) showCastNewBuilding(yield coroutine.YieldFunc, city *citylib.City, player *playerlib.Player, newBuilding building.Building, name string) {
    ui, quit, err := cityview.MakeNewBuildingView(game.Cache, city, player, newBuilding, name)
    if err != nil {
        log.Printf("Error making new building view: %v", err)
        return
    }

    oldDrawer := game.LastDrawer()

    game.PushDrawer(func(screen *ebiten.Image){
        oldDrawer(screen)
        ui.Draw(ui, screen)
    })
    defer game.PopDrawer()

    for quit.Err() == nil {
        game.Counter += 1
        ui.StandardUpdate()
        if yield() != nil {
            return
        }
    }

    // absorb left click
    yield()
}

/* return x,y and true/false, where true means cancelled, and false means something was selected */
// FIXME: this copies a lot of code from the surveyor, try to combine the two with shared functions/code
func (game *Game) selectLocationForSpell(yield coroutine.YieldFunc, spell spellbook.Spell, player *playerlib.Player, locationType LocationType) (int, int, bool) {
    fonts := fontslib.MakeSurveyorFonts(game.Cache)
    castingFont := fonts.SurveyorFont
    whiteFont := fonts.WhiteFont

    makeOverworld := func () Overworld {
        var cities []*citylib.City
        var citiesMiniMap []maplib.MiniMapCity
        var stacks []*playerlib.UnitStack
        var fog data.FogMap

        for i, player := range game.Model.Players {
            for _, city := range player.Cities {
                if city.Plane == game.Model.Plane {
                    cities = append(cities, city)
                    citiesMiniMap = append(citiesMiniMap, city)
                }
            }

            for _, stack := range player.Stacks {
                if stack.Plane() == game.Model.Plane {
                    stacks = append(stacks, stack)
                }
            }

            if i == 0 {
                fog = player.GetFog(game.Model.Plane)
            }
        }

        return Overworld{
            Camera: game.Camera,
            Counter: game.Counter,
            Map: game.Model.CurrentMap(),
            Cities: cities,
            CitiesMiniMap: citiesMiniMap,
            Stacks: stacks,
            SelectedStack: nil,
            ImageCache: &game.ImageCache,
            Fog: fog,
            ShowAnimation: game.State == GameStateUnitMoving,
            FogBlack: game.GetFogImage(),
        }
    }

    overworld := makeOverworld()

    cancelBackground, _ := game.ImageCache.GetImage("main.lbx", 47, 0)

    var selectMessage string

    switch locationType {
        case LocationTypeAny, LocationTypeLand, LocationTypeEmptyWater, LocationTypeChangeTerrain,
             LocationTypeTransmute, LocationTypeRaiseVolcano, LocationTypeDisenchant:
            selectMessage = fmt.Sprintf("Select a space as the target for an %v spell.", spell.Name)
        case LocationTypeViewport:
            selectMessage = "Center the map on the area to reveal, then click the map."
        case LocationTypeFriendlyCity:
            selectMessage = fmt.Sprintf("Select a friendly city to cast %v on.", spell.Name)
        case LocationTypeEnemyMeldedNode:
            selectMessage = fmt.Sprintf("Select a rival wizard's magic node to cast %v on.", spell.Name)
        case LocationTypeEnemyCity:
            selectMessage = fmt.Sprintf("Select an enemy city as the target for a %v spell.", spell.Name)
        case LocationTypeFriendlyUnit:
            selectMessage = fmt.Sprintf("Select a friendly unit as the target for a %v spell.", spell.Name)
        case LocationTypeEnemyUnit:
            selectMessage = fmt.Sprintf("Select an enemy unit as the target for a %v spell.", spell.Name)
        default:
            selectMessage = fmt.Sprintf("unhandled location type %v", locationType)
    }

    ui := &uilib.UI{
        Draw: func(ui *uilib.UI, screen *ebiten.Image){
            var options ebiten.DrawImageOptions
            mainHud, _ := game.ImageCache.GetImage("main.lbx", 0, 0)
            scale.DrawScaled(screen, mainHud, &options)

            landImage, _ := game.ImageCache.GetImage("main.lbx", 57, 0)
            options.GeoM.Translate(float64(240), float64(77))
            scale.DrawScaled(screen, landImage, &options)

            options.GeoM.Reset()
            options.GeoM.Translate(float64(240), float64(174))
            scale.DrawScaled(screen, cancelBackground, &options)

            ui.StandardDraw(screen)

            game.Fonts.WhiteFont.PrintRight(screen, float64(276), float64(68), scale.ScaleAmount, ebiten.ColorScale{}, fmt.Sprintf("%v GP", game.Model.GetHumanPlayer().Gold))
            game.Fonts.WhiteFont.PrintRight(screen, float64(313), float64(68), scale.ScaleAmount, ebiten.ColorScale{}, fmt.Sprintf("%v MP", game.Model.GetHumanPlayer().Mana))

            castingFont.PrintCenter(screen, float64(280), float64(81), scale.ScaleAmount, ebiten.ColorScale{}, "Casting")

            whiteFont.PrintWrapCenter(screen, float64(280), float64(120), float64(cancelBackground.Bounds().Dx() - 5), scale.ScaleAmount, ebiten.ColorScale{}, selectMessage)
        },
    }

    ui.SetElementsFromArray(nil)

    makeButton2 := func(lbxIndex int, x int, y int, action func()) *uilib.UIElement {
        buttons, _ := game.ImageCache.GetImages("main.lbx", lbxIndex)
        var options ebiten.DrawImageOptions
        options.GeoM.Translate(float64(x), float64(y))
        current := 0
        return &uilib.UIElement{
            Rect: util.ImageRect(x, y, buttons[0]),
            Draw: func(element *uilib.UIElement, screen *ebiten.Image){
                scale.DrawScaled(screen, buttons[current], &options)
            },
            LeftClick: func(element *uilib.UIElement){
                current = 1
            },
            LeftClickRelease: func(element *uilib.UIElement){
                action()
                current = 0
            },
        }
    }

    makeButton := func(lbxIndex int, x int, y int) *uilib.UIElement {
        return makeButton2(lbxIndex, x, y, func(){})
    }

    // game
    ui.AddElement(makeButton(1, 7, 4))

    // spells
    ui.AddElement(makeButton(2, 47, 4))

    // army button
    ui.AddElement(makeButton(3, 89, 4))

    // cities button
    ui.AddElement(makeButton(4, 140, 4))

    // magic button
    ui.AddElement(makeButton(5, 184, 4))

    // info button
    ui.AddElement(makeButton(6, 226, 4))

    // plane button
    ui.AddElement(makeButton2(7, 270, 4, func (){
        game.Model.SwitchPlane()
        overworld = makeOverworld()
    }))

    quit := false

    // cancel button at bottom
    cancel, _ := game.ImageCache.GetImages("main.lbx", 41)
    cancelIndex := 0
    cancelRect := util.ImageRect(263, 182, cancel[0])
    ui.AddElement(&uilib.UIElement{
        Rect: cancelRect,
        LeftClick: func(element *uilib.UIElement){
            cancelIndex = 1
        },
        LeftClickRelease: func(element *uilib.UIElement){
            cancelIndex = 0
            quit = true
        },
        Draw: func(element *uilib.UIElement, screen *ebiten.Image){
            var options ebiten.DrawImageOptions
            options.GeoM.Translate(float64(cancelRect.Min.X), float64(cancelRect.Min.Y))
            scale.DrawScaled(screen, cancel[cancelIndex], &options)
        },
    })

    game.PushDrawer(func(screen *ebiten.Image){
        overworld.Camera = game.Camera
        overworld.DrawOverworld(screen, ebiten.GeoM{})

        var miniGeom ebiten.GeoM
        miniGeom.Translate(float64(250), float64(20))
        mx, my := miniGeom.Apply(0, 0)
        miniWidth := 60
        miniHeight := 31
        mini := screen.SubImage(scale.ScaleRect(image.Rect(int(mx), int(my), int(mx) + miniWidth, int(my) + miniHeight))).(*ebiten.Image)
        overworld.DrawMinimap(mini)

        ui.Draw(ui, screen)
    })
    defer game.PopDrawer()

    entityInfo := game.Model.ComputeCityStackInfo()

    for !quit {
        overworld.Counter += 1

        zoomed := game.doInputZoom(yield)
        _ = zoomed
        ui.StandardUpdate()

        x, y := inputmanager.MousePosition()

        // within the viewable area
        if game.InOverworldArea(x, y) {
            tileX, tileY := game.ScreenToTile(float64(x), float64(y))

            // right click should move the camera
            rightClick := inputmanager.RightClick()
            if rightClick /*|| zoomed */ {
                game.doMoveCamera(yield, tileX, tileY)
            }

            if inputmanager.LeftClick() {
                switch locationType {
                    case LocationTypeAny: return tileX, tileY, false
                    case LocationTypeViewport:
                        centerX, centerY := game.overworldViewportCenterTile()
                        return centerX, centerY, false
                    case LocationTypeLand:
                        if tileY >= 0 && tileY < overworld.Map.Height() {
                            tileX = overworld.Map.WrapX(tileX)
                            if player.IsTileExplored(tileX, tileY, game.Model.Plane) {
                                if overworld.Map.GetTile(tileX, tileY).Tile.IsLand() {
                                    return tileX, tileY, false
                                }
                            }
                        }
                    case LocationTypeEmptyWater:
                        if tileY >= 0 && tileY < overworld.Map.Height() {
                            tileX = overworld.Map.WrapX(tileX)
                            if player.IsTileExplored(tileX, tileY, game.Model.Plane) {
                                if overworld.Map.GetTile(tileX, tileY).Tile.IsWater() {
                                    empty := true
                                    for _, enemy := range game.Model.GetEnemies(player) {
                                        if enemy.FindStack(tileX, tileY, game.Model.Plane) != nil {
                                            empty = false
                                            break
                                        }
                                    }

                                    if empty {
                                        return tileX, tileY, false
                                    }
                                }
                            }
                        }
                    case LocationTypeFriendlyCity:
                        city := player.FindCity(tileX, tileY, game.Model.Plane)
                        if city != nil {
                            return tileX, tileY, false
                        }
                    case LocationTypeChangeTerrain:
                        if tileY >= 0 && tileY < overworld.Map.Height() {
                            tileX = overworld.Map.WrapX(tileX)

                            if player.IsTileExplored(tileX, tileY, game.Model.Plane) {
                                terrainType := overworld.Map.GetTile(tileX, tileY).Tile.TerrainType()
                                switch terrainType {
                                    case terrain.Desert, terrain.Forest, terrain.Hill,
                                         terrain.Swamp, terrain.Grass, terrain.Volcano,
                                         terrain.Mountain:
                                        return tileX, tileY, false
                                }
                            }
                        }
                    case LocationTypeTransmute:
                        if tileY >= 0 && tileY < overworld.Map.Height() {
                            tileX = overworld.Map.WrapX(tileX)

                            if player.IsTileExplored(tileX, tileY, game.Model.Plane) {
                                bonusType := overworld.Map.GetBonusTile(tileX, tileY)
                                switch bonusType {
                                    case data.BonusCoal, data.BonusGem, data.BonusIronOre,
                                         data.BonusGoldOre, data.BonusSilverOre, data.BonusMithrilOre:
                                        return tileX, tileY, false
                                }
                            }
                        }
                    case LocationTypeRaiseVolcano:
                        if tileY >= 0 && tileY < overworld.Map.Height() {
                            tileX = overworld.Map.WrapX(tileX)

                            if player.IsTileExplored(tileX, tileY, game.Model.Plane) {
                                terrainType := overworld.Map.GetTile(tileX, tileY).Tile.TerrainType()
                                switch terrainType {
                                    case terrain.Desert, terrain.Forest, terrain.Swamp, terrain.Grass, terrain.Tundra:
                                        return tileX, tileY, false
                                }
                            }
                        }
                    case LocationTypeEnemyMeldedNode:
                        if tileY >= 0 && tileY < overworld.Map.Height() {
                            tileX = overworld.Map.WrapX(tileX)

                            if player.IsTileExplored(tileX, tileY, game.Model.Plane) {
                                node := overworld.Map.GetMagicNode(tileX, tileY)
                                if canTargetWarpNode(node, player) {
                                    return tileX, tileY, false
                                }
                            }
                        }

                    case LocationTypeDisenchant:
                        // return if the tile has a stack, town, or is a magic node

                        if entityInfo.FindStack(tileX, tileY, game.Model.Plane) != nil ||
                           entityInfo.FindCity(tileX, tileY, game.Model.Plane) != nil ||
                           overworld.Map.GetMagicNode(tileX, tileY) != nil {

                            return tileX, tileY, false
                        }

                    case LocationTypeEnemyCity:
                        for _, enemy := range game.Model.GetEnemies(player) {
                            city := enemy.FindCity(tileX, tileY, game.Model.Plane)
                            if city != nil {
                                if !city.CanTarget(spell) {
                                    game.doNotice(yield, ui, fmt.Sprintf("You cannot cast %v on this city", spell.Name))
                                    break
                                } else {
                                    return tileX, tileY, false
                                }
                            }
                        }

                    case LocationTypeFriendlyUnit:
                        stack := player.FindStack(tileX, tileY, game.Model.Plane)
                        if stack != nil {
                            return tileX, tileY, false
                        }

                    case LocationTypeEnemyUnit:
                        if player.IsVisible(tileX, tileY, game.Model.Plane) {
                            stack := entityInfo.FindStack(tileX, tileY, game.Model.Plane)
                            if stack != nil && entityInfo.ContainsEnemy(tileX, tileY, game.Model.Plane, player) {
                                city := entityInfo.FindCity(tileX, tileY, game.Model.Plane)

                                if city != nil && !city.CanTarget(spell) {
                                    game.doNotice(yield, ui, fmt.Sprintf("You cannot cast %v on this unit", spell.Name))
                                    break
                                } else {
                                    return tileX, tileY, false
                                }
                            }
                        }
                }
            }
        }

        if yield() != nil {
            break
        }
    }

    return 0, 0, true
}

func (game *Game) doAddCityEnchantment(yield coroutine.YieldFunc, chosenCity *citylib.City, player *playerlib.Player, spell spellbook.Spell, enchantment data.CityEnchantment) {
    yield()

    sound, err := audio.LoadSound(game.Cache, spell.Sound)
    if err == nil {
        sound.Play()
    }

    enchantmentBuilding, ok := buildinglib.EnchantmentBuildings()[enchantment]
    if !ok {
        enchantmentBuilding = buildinglib.BuildingNone
    }

    game.showCastNewBuilding(yield, chosenCity, player, enchantmentBuilding, enchantment.Name())
    game.RefreshUI()
}

func (model *GameModel) doCastCityEnchantmentFull(spell spellbook.Spell, player *playerlib.Player, locationType LocationType, enchantment data.CityEnchantment, before CityCallback, after CityCallback, eventGroup *EventGroup) {
    var selected func (animator CastAnimator, model *GameModel, tileX int, tileY int)
    selected = func (animator CastAnimator, model *GameModel, tileX int, tileY int) {
        // FIXME: Show this only for enemies if detect magic is active and the city is known to the human player
        animator.DoMoveCamera(tileX, tileY)
        chosenCity, _ := model.FindCity(tileX, tileY, model.Plane)
        if chosenCity == nil {
            return
        }

        if chosenCity.HasEnchantment(enchantment) {
            eventGroup.AddEvent(&GameEventNotice{Message: fmt.Sprintf("This city already has a %v cast on it", spell.Name)})
            eventGroup.AddEvent(&GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: locationType, SelectedFunc: selected})
            return
        }

        if !before(chosenCity) {
            return
        }

        addCityEnchantment(chosenCity, enchantment, player.GetBanner())

        animator.DoAddCityEnchantment(chosenCity, player, spell, enchantment)

        after(chosenCity)
    }

    eventGroup.AddEvent(&GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: locationType, SelectedFunc: selected})
}

func (model *GameModel) doCastNewCityBuilding(spell spellbook.Spell, player *playerlib.Player, locationType LocationType, newBuilding building.Building, errorMessage string, after CityCallback, eventGroup *EventGroup) {
    var selected func (animator CastAnimator, model *GameModel, tileX int, tileY int)
    selected = func (animator CastAnimator, model *GameModel, tileX int, tileY int) {
        // FIXME: Show this only for enemies if detect magic is active and the city is known to the human player
        animator.DoMoveCamera(tileX, tileY)
        chosenCity, _ := model.FindCity(tileX, tileY, model.Plane)
        if chosenCity == nil {
            return
        }

        if chosenCity.Buildings.Contains(newBuilding) {
            model.Events <- &GameEventNotice{Message: errorMessage}
            model.Events <- &GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: locationType, SelectedFunc: selected}
            return
        }

        chosenCity.AddBuilding(newBuilding)
        chosenCity.UpdateUnrest()

        animator.Pause()
        animator.PlaySound(spell.Sound)

        animator.ShowCastNewBuilding(chosenCity, player, newBuilding, spell.Name)
        model.RefreshUI()

        after(chosenCity)
    }

    eventGroup.AddEvent(&GameEventSelectLocationForSpell{Spell: spell, Player: player, LocationType: locationType, SelectedFunc: selected})
}

func addCityEnchantment(city *citylib.City, enchantment data.CityEnchantment, banner data.BannerType) {
    city.AddEnchantment(enchantment, banner)
    city.UpdateUnrest()
}

func (model *GameModel) doCastCityEnchantment(spell spellbook.Spell, player *playerlib.Player, locationType LocationType, enchantment data.CityEnchantment, eventGroup *EventGroup) {
    model.doCastCityEnchantmentFull(spell, player, locationType, enchantment, noCityCallback, noCityCallback, eventGroup)
}

type UpdateMapFunction func (tileX int, tileY int, animationFrame int)

func (game *Game) doCastOnMap(yield coroutine.YieldFunc, tileX int, tileY int, animationIndex int, soundIndex int, update UpdateMapFunction) {
    game.Camera.Zoom = camera.ZoomDefault
    game.doMoveCamera(yield, tileX, tileY)

    pics, _ := game.ImageCache.GetImages("specfx.lbx", animationIndex)

    animation := util.MakeAnimation(pics, false)

    x, y := game.TileToScreen(tileX, tileY)

    oldDrawer := game.LastDrawer()

    game.PushDrawer(func(screen *ebiten.Image) {
        oldDrawer(screen)

        var options ebiten.DrawImageOptions
        options.GeoM.Translate(float64(x - animation.Frame().Bounds().Dx() / 2), float64(y - animation.Frame().Bounds().Dy() / 2))
        scale.DrawScaled(screen, animation.Frame(), &options)
    })
    defer game.PopDrawer()

    sound, err := audio.LoadSound(game.Cache, soundIndex)
    if err == nil {
        sound.Play()
    } else {
        log.Printf("No such sound %v for spell", soundIndex)
    }

    quit := false
    for !quit {
        game.Counter += 1

        quit = false
        if game.Counter % 6 == 0 {
            update(tileX, tileY, animation.CurrentFrame)
            quit = !animation.Next()
        }

        if yield() != nil {
            return
        }
    }
}

func doCastEnchantRoad(animator CastAnimator, model *GameModel, tileX int, tileY int) {
    update := func (x int, y int, frame int) {}
    animator.DoCastOnMap(tileX, tileY, 46, 86, update)
}

func doCastChangeTerrain(animator CastAnimator, tileX int, tileY int, apply func()) {
    update := func (x int, y int, frame int) {
        if frame == 7 {
            apply()
        }
    }

    animator.DoCastOnMap(tileX, tileY, 8, 28, update)
}

func doCastTransmute(animator CastAnimator, model *GameModel, tileX int, tileY int) {
    var run sync.Once

    apply := func() {
        run.Do(func() {
            mapObject := model.CurrentMap()
            switch mapObject.GetBonusTile(tileX, tileY) {
                case data.BonusCoal: mapObject.SetBonus(tileX, tileY, data.BonusGem)
                case data.BonusGem: mapObject.SetBonus(tileX, tileY, data.BonusCoal)
                case data.BonusIronOre: mapObject.SetBonus(tileX, tileY, data.BonusGoldOre)
                case data.BonusGoldOre: mapObject.SetBonus(tileX, tileY, data.BonusIronOre)
                case data.BonusSilverOre: mapObject.SetBonus(tileX, tileY, data.BonusMithrilOre)
                case data.BonusMithrilOre: mapObject.SetBonus(tileX, tileY, data.BonusSilverOre)
            }
        })
    }

    defer apply()

    update := func (x int, y int, frame int) {
        if frame == 6 {
            apply()
        }
    }

    animator.DoCastOnMap(tileX, tileY, 0, 28, update)
    model.RefreshUI()
}

func doCastRaiseVolcano(animator CastAnimator, tileX int, tileY int, player *playerlib.Player, apply func()) {
    update := func (x int, y int, frame int) {
        if frame == 8 {
            apply()
        }
    }

    animator.DoCastOnMap(tileX, tileY, 11, 98, update)
}

func doCastCorruption(animator CastAnimator, tileX int, tileY int, apply func()) {
    update := func (x int, y int, frame int) {
        if frame == 6 {
            apply()
        }
    }

    animator.DoCastOnMap(tileX, tileY, 7, 103, update)
}

func (model *GameModel) doCastSpellBlast(player *playerlib.Player, eventGroup *EventGroup) {
    onTargetSelectCallback := func(targetPlayer *playerlib.Player) bool {
        if targetPlayer.Defeated || targetPlayer.Banished || !targetPlayer.CastingSpell.Valid() || targetPlayer.CastingSpellProgress > player.Mana {
            return false
        }
        player.Mana -= targetPlayer.CastingSpellProgress
        targetPlayer.InterruptCastingSpell()
        return true
    }

    event := GameEventSelectTargetSpellBlastUI{
        Player: player,
        Selected: onTargetSelectCallback,
    }

    eventGroup.AddEvent(&event)
}

func cruelUnmindingReduction(skill int, roll func(int) int) int {
    minReduction := max(skill / 100, 1)
    maxReduction := max(skill / 10, 1)
    return minReduction + roll(maxReduction - minReduction + 1)
}

func (model *GameModel) doCastCruelUnminding(player *playerlib.Player, spell spellbook.Spell, eventGroup *EventGroup) {
    onTargetSelectCallback := func(targetPlayer *playerlib.Player) (bool, string) {
        if targetPlayer.Defeated || targetPlayer.Banished {
            return false, ""
        }
        reduction := cruelUnmindingReduction(targetPlayer.ComputeCastingSkill(), rand.N)
        actuallyReduced := targetPlayer.ReduceCastingSkill(reduction)
        return true, fmt.Sprintf("%s loses %d points of casting ability", targetPlayer.Wizard.Name, actuallyReduced)
    }

    event := &GameEventSelectTargetWizard{
        Title: "Select target for Cruel Unminding spell",
        Player: player,
        Sound: spell.Sound,
        Sparks: 41,
        Selected: onTargetSelectCallback,
    }

    eventGroup.AddEvent(event)
}

func (model *GameModel) doCastDrainPower(player *playerlib.Player, spell spellbook.Spell, eventGroup *EventGroup) {
    onTargetSelectCallback := func(targetPlayer *playerlib.Player) (bool, string) {
        if targetPlayer.Defeated || targetPlayer.Banished {
            return false, ""
        }
        drainAmount := min(targetPlayer.Mana, 50 + rand.N(101)) // random 50-150, but don't drain more than the target has
        targetPlayer.Mana -= drainAmount
        return true, fmt.Sprintf("%s loses %d points of mana", targetPlayer.Wizard.Name, drainAmount)
    }

    event := &GameEventSelectTargetWizard{
        Title: "Select target for Drain Power spell",
        Sparks: 42,
        Sound: spell.Sound,
        Player: player,
        Selected: onTargetSelectCallback,
    }

    eventGroup.AddEvent(event)
}

func canTargetWarpNode(node *maplib.ExtraMagicNode, caster *playerlib.Player) bool {
    return node != nil && node.MeldingWizard != nil && node.MeldingWizard != caster
}

type GlobalEnchantmentFonts struct {
    InfoFont *font.Font
}

func MakeGlobalEnchantmentFonts(cache *lbx.LbxCache) *GlobalEnchantmentFonts {
    loader, err := fontslib.Loader(cache)
    if err != nil {
        log.Printf("Error loading global enchantment fonts: %v", err)
        return nil
    }

    return &GlobalEnchantmentFonts{
        InfoFont: loader(fontslib.InfoFont),
    }
}

func (game *Game) doCastGlobalEnchantment(yield coroutine.YieldFunc, player *playerlib.Player, enchantment data.Enchantment, after func()) {

    song := music.SongNone

    switch enchantment {
        case data.EnchantmentAwareness: song = music.SongLearnSpell
        case data.EnchantmentDetectMagic: song = music.SongLearnSpell
        case data.EnchantmentCharmOfLife: song = music.SongLearnSpell
        case data.EnchantmentCrusade: song = music.SongCrusade
        case data.EnchantmentHolyArms: song = music.SongHolyArms
        case data.EnchantmentJustCause: song = music.SongJustCause
        case data.EnchantmentLifeForce: song = music.SongLifeForce
        case data.EnchantmentPlanarSeal: song = music.SongUncommonSummoningSpell
        case data.EnchantmentTranquility: song = music.SongTranquility
        case data.EnchantmentHerbMastery: song = music.SongHerbMastery
        case data.EnchantmentNatureAwareness: song = music.SongNatureAwareness
        case data.EnchantmentNaturesWrath: song = music.SongNaturesWrath
        case data.EnchantmentAuraOfMajesty: song = music.SongAuraOfMajesty
        case data.EnchantmentSuppressMagic: song = music.SongSuppressMagic
        case data.EnchantmentTimeStop: song = music.SongTimeStop
        case data.EnchantmentWindMastery: song = music.SongWindMastery
        case data.EnchantmentArmageddon: song = music.SongArmageddon
        case data.EnchantmentChaosSurge: song = music.SongChaosSurge
        case data.EnchantmentDoomMastery: song = music.SongDoomMastery
        case data.EnchantmentGreatWasting: song = music.SongGreatWasting
        case data.EnchantmentMeteorStorm: song = music.SongMeteorStorm
        case data.EnchantmentEternalNight: song = music.SongEternalNight
        case data.EnchantmentEvilOmens: song = music.SongEvilOmens
        case data.EnchantmentZombieMastery: song = music.SongZombieMastery
        case data.GreatUnsummoning: song = music.SongGreatUnsummoning
        case data.DeathWish: song = music.SongDeathWish
    }

    if song != music.SongNone {
        game.Music.PushSong(song)
        defer game.Music.PopSong()
    }

    fonts := MakeGlobalEnchantmentFonts(game.Cache)

    diplomacLbx, _ := game.Cache.GetLbxFile("diplomac.lbx")
    // the tauron fade in, but any mask will work
    maskSprites, _ := diplomacLbx.ReadImages(46)
    mask := maskSprites[0]

    // stolen from diplomacy.go
    var makeCutoutMask util.ImageTransformFunc = func (img *image.Paletted) image.Image {
        properImage := img.SubImage(mask.Bounds()).(*image.Paletted)
        imageOut := image.NewPaletted(properImage.Bounds(), properImage.Palette)

        for x := properImage.Bounds().Min.X; x < properImage.Bounds().Max.X; x++ {
            for y := properImage.Bounds().Min.Y; y < properImage.Bounds().Max.Y; y++ {
                maskColor := mask.At(x, y)
                _, _, _, a := maskColor.RGBA()
                if a > 0 {
                    imageOut.Set(x, y, properImage.At(x, y))
                } else {
                    imageOut.SetColorIndex(x, y, 0)
                }
            }
        }

        return imageOut
    }

    frame, _ := game.ImageCache.GetImage("backgrnd.lbx", 18, 0)

    animationIndex := 0
    switch player.Wizard.Base {
        case data.WizardMerlin: animationIndex = 0
        case data.WizardRaven: animationIndex = 1
        case data.WizardSharee: animationIndex = 2
        case data.WizardLoPan: animationIndex = 3
        case data.WizardJafar: animationIndex = 4
        case data.WizardOberic: animationIndex = 5
        case data.WizardRjak: animationIndex = 6
        case data.WizardSssra: animationIndex = 7
        case data.WizardTauron: animationIndex = 8
        case data.WizardFreya: animationIndex = 9
        case data.WizardHorus: animationIndex = 10
        case data.WizardAriel: animationIndex = 11
        case data.WizardTlaloc: animationIndex = 12
        case data.WizardKali: animationIndex = 13
    }

    spellImage, _ := game.ImageCache.GetImage("specfx.lbx", enchantment.LbxIndex(), 0)

    doDraw := 0

    fadeSpeed := 7

    fader := util.MakeFadeIn(uint64(fadeSpeed), &game.Counter)

    offset := -35

    oldDrawer := game.LastDrawer()

    game.PushDrawer(func(screen *ebiten.Image){
        oldDrawer(screen)
        var options ebiten.DrawImageOptions
        options.GeoM.Translate(float64(data.ScreenWidth / 2), float64(data.ScreenHeight / 2))
        options.GeoM.Translate(float64(offset), 0)
        options.GeoM.Translate(float64(-frame.Bounds().Dx() / 2), float64(-frame.Bounds().Dy() / 2))
        scale.DrawScaled(screen, frame, &options)

        options.ColorScale.ScaleAlpha(fader())

        // first draw the wizard
        if doDraw == 0 {
            mood, _ := game.ImageCache.GetImageTransform("moodwiz.lbx", animationIndex, 2, "cutout", makeCutoutMask)
            options.GeoM.Translate(float64(13), float64(13))
            scale.DrawScaled(screen, mood, &options)

            text := "You have finished casting"
            if !player.IsHuman() {
                text = fmt.Sprintf("%v has cast", player.Wizard.Name)
            }

            fonts.InfoFont.PrintCenter(screen, float64(data.ScreenWidth / 2 + offset), float64(data.ScreenHeight / 2 + frame.Bounds().Dy() / 2), scale.ScaleAmount, options.ColorScale, text)
        } else {
            // then draw the spell image
            options.GeoM.Translate(float64(9), float64(8))
            scale.DrawScaled(screen, spellImage, &options)

            fonts.InfoFont.PrintCenter(screen, float64(data.ScreenWidth / 2 + offset), float64(data.ScreenHeight / 2 + frame.Bounds().Dy() / 2), scale.ScaleAmount, options.ColorScale, enchantment.String())
        }

    })
    defer game.PopDrawer()

    delay := uint64(3 * 60)

    deadline := game.Counter + delay

    quit := false
    for !quit && game.Counter < deadline {
        game.Counter += 1
        leftClick := inputmanager.LeftClick()
        if leftClick {
            quit = true
        }

        if yield() != nil {
            return
        }
    }

    fader = util.MakeFadeOut(uint64(fadeSpeed), &game.Counter)

    for range fadeSpeed {
        game.Counter += 1
        yield()
    }

    yield()

    doDraw = 1

    fader = util.MakeFadeIn(uint64(fadeSpeed), &game.Counter)

    deadline = game.Counter + delay

    quit = false
    for !quit && game.Counter < deadline {
        game.Counter += 1
        leftClick := inputmanager.LeftClick()
        if leftClick {
            quit = true
        }
        if yield() != nil {
            return
        }
    }

    fader = util.MakeFadeOut(uint64(fadeSpeed), &game.Counter)
    for range fadeSpeed {
        game.Counter += 1
        yield()
    }

    yield()

    after()
}

func (model *GameModel) doCastFloatingIsland(animator CastAnimator, player *playerlib.Player, tileX int, tileY int) {
    var applyOnce sync.Once

    apply := func() {
        applyOnce.Do(func() {
            overworldUnit := units.MakeOverworldUnitFromUnit(units.FloatingIsland, tileX, tileY, model.CurrentMap().Plane, player.Wizard.Banner, player.MakeExperienceInfo(), player.MakeUnitEnchantmentProvider())
            player.AddUnit(overworldUnit)
            player.LiftFog(tileX, tileY, 1, model.Plane)
            model.discoverWizards()
        })
    }

    update := func (x int, y int, frame int) {
        if frame == 5 {
            apply()
        }
    }

    defer apply()

    animator.DoCastOnMap(tileX, tileY, 1, 29, update)
}
