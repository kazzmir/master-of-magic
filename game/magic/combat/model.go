package combat

import (
    "image"
    "fmt"
    "slices"
    "context"
    "math"
    "math/rand/v2"
    "time"

    "github.com/kazzmir/master-of-magic/lib/fraction"
    "github.com/kazzmir/master-of-magic/lib/set"
    "github.com/kazzmir/master-of-magic/lib/log"
    "github.com/kazzmir/master-of-magic/lib/functional"
    "github.com/kazzmir/master-of-magic/lib/optional"
    "github.com/kazzmir/master-of-magic/game/magic/pathfinding"
    "github.com/kazzmir/master-of-magic/game/magic/data"
    "github.com/kazzmir/master-of-magic/game/magic/artifact"
    "github.com/kazzmir/master-of-magic/game/magic/spellbook"
    "github.com/kazzmir/master-of-magic/game/magic/units"
    "github.com/kazzmir/master-of-magic/game/magic/util"
    "github.com/kazzmir/master-of-magic/game/magic/scale"
    "github.com/kazzmir/master-of-magic/game/magic/setup"
    // playerlib "github.com/kazzmir/master-of-magic/game/magic/player"
    citylib "github.com/kazzmir/master-of-magic/game/magic/city"

    "github.com/hajimehoshi/ebiten/v2"
)

const MAX_TURNS = 50
const LostUnitsMax = 50

type DamageSource int
const (
    DamageSourceNormal DamageSource = iota
    DamageSourceHero
    DamageSourceFantastic
    DamageSourceSpell
)

type DamageType int
const (
    DamageNormal DamageType = iota
    DamageIrreversable
    DamageUndead
)

type ZoneEncounter int
const (
    ZoneNone ZoneEncounter = iota
    ZoneAncientTemple
    ZoneFallenTemple
    ZoneRuins
    ZoneAbandonedKeep
    ZoneLair
    ZoneTower
    ZoneDungeon
    ZoneChaosNode
    ZoneNatureNode
    ZoneSorceryNode
)

type ZoneType struct {
    // fighting in a city
    City *citylib.City

    // a lair or node
    Encounter ZoneEncounter
}

func (zone *ZoneType) GetMagic() data.MagicType {
    switch zone.Encounter {
        case ZoneChaosNode: return data.ChaosMagic
        case ZoneNatureNode: return data.NatureMagic
        case ZoneSorceryNode: return data.SorceryMagic
    }

    return data.MagicNone
}

type Team int

const (
    TeamAttacker Team = iota
    TeamDefender
    TeamEither
)

func (team Team) String() string {
    switch team {
        case TeamAttacker: return "Attacker"
        case TeamDefender: return "Defender"
        case TeamEither: return "Either"
    }
    return "Unknown"
}

func oppositeTeam(a Team) Team {
    if a == TeamAttacker {
        return TeamDefender
    }
    return TeamAttacker
}

type ArmyPlayer interface {
    spellbook.SpellCaster

    GetKnownSpells() spellbook.Spells
    GetWizard() *setup.WizardCustom
    FindFortressCity() *citylib.City
    MakeExperienceInfo() units.ExperienceInfo
    MakeUnitEnchantmentProvider() units.GlobalEnchantmentProvider
    HasEnchantment(data.Enchantment) bool
    GetMana() int
    UseMana(int)
    ComputeCastingSkill() int
    AddCastingSkillPower(int)
    IsHuman() bool
    IsAI() bool
}

type TileAlignment int
const (
    TileAlignMiddle TileAlignment = iota
    TileAlignBottom
)

type TileDraw func(*ebiten.Image, *util.ImageCache, *ebiten.DrawImageOptions, uint64)

type TileTop struct {
    Drawer TileDraw
    Lbx string
    Index int
    Alignment TileAlignment
}

// cost to move one tile in one of the 8 directions
func pathCost(from image.Point, to image.Point) fraction.Fraction {
    xDiff := int(math.Abs(float64(from.X - to.X)))
    yDiff := int(math.Abs(float64(from.Y - to.Y)))

    if xDiff == 0 && yDiff == 1 {
        return fraction.FromInt(1)
    }

    if xDiff == 1 && yDiff == 0 {
        return fraction.FromInt(1)
    }

    if xDiff == 1 && yDiff == 1 {
        return fraction.Make(3, 2)
    }

    if xDiff == 0 && yDiff == 0 {
        return fraction.FromInt(0)
    }

    // shouldn't ever really get here
    return fraction.Make(xDiff + yDiff, 1)
}

type FireSide int
const (
    FireSideSouth FireSide = iota
    FireSideEast
    FireSideNorth
    FireSideWest
)

type DarknessSide int
const (
    DarknessSideSouth DarknessSide = iota
    DarknessSideEast
    DarknessSideNorth
    DarknessSideWest
)

type WallKind int
const (
    WallKindNone WallKind = iota
    WallKindNorth
    WallKindEast
    WallKindSouth
    WallKindWest
    WallKindGate
)

type Tile struct {
    // a unit standing on this tile, if any
    Unit *ArmyUnit
    Lbx string
    // index of grass/floor
    Index int
    // tree/rock on top, or -1 if nothing
    ExtraObject TileTop
    Mud bool
    // whether to show fire on this tile
    Fire *set.Set[FireSide]
    // the counter when the fire was last activated
    FireActive uint64
    // whether to show wall of darkness on this tile
    Darkness *set.Set[DarknessSide]
    DarknessActive uint64

    Wall *set.Set[WallKind]
    WallDestroyed bool

    // if combat is in a city with flying fortress then this tile might be flying (in the clouds)
    Flying bool

    // true if this tile is inside the wall of fire/darkness
    InsideTown bool
    InsideFire bool
    InsideDarkness bool
    InsideWall bool
}

func (tile *Tile) HasEasternWall() bool {
    return (tile.Wall != nil && (tile.Wall.Contains(WallKindEast) || tile.Wall.Contains(WallKindGate))) ||
           (tile.Fire != nil && tile.Fire.Contains(FireSideEast)) ||
           (tile.Darkness != nil && tile.Darkness.Contains(DarknessSideEast))
}

func (tile *Tile) HasSouthernWall() bool {
    return (tile.Wall != nil && (tile.Wall.Contains(WallKindSouth))) ||
           (tile.Fire != nil && tile.Fire.Contains(FireSideSouth)) ||
           (tile.Darkness != nil && tile.Darkness.Contains(DarknessSideSouth))
}

func (tile *Tile) HasAnyWall() bool {
    return (tile.Wall != nil && !tile.Wall.IsEmpty()) ||
           (tile.Fire != nil && !tile.Fire.IsEmpty()) ||
           (tile.Darkness != nil && !tile.Darkness.IsEmpty())
}

type CombatLandscape int

const (
    CombatLandscapeGrass CombatLandscape = iota
    CombatLandscapeWater
    CombatLandscapeDesert
    CombatLandscapeMountain
    CombatLandscapeTundra
)

const TownCenterX = 11
const TownCenterY = 10

func makeTiles(width int, height int, landscape CombatLandscape, plane data.Plane, zone ZoneType) [][]Tile {

    baseLbx := "cmbgrass.lbx"

    // most tile sets have 32 possible tiles to choose from
    tileMax := 32
    tileStart := 0

    switch landscape {
        case CombatLandscapeGrass:
            if plane == data.PlaneArcanus {
                baseLbx = "cmbgrass.lbx"
            } else {
                baseLbx = "cmbgrasc.lbx"
            }
        case CombatLandscapeDesert:
            if plane == data.PlaneArcanus {
                baseLbx = "cmbdesrt.lbx"
            } else {
                baseLbx = "cmbdesrc.lbx"
            }
        case CombatLandscapeMountain:
            if plane == data.PlaneArcanus {
                baseLbx = "cmbmount.lbx"
            } else {
                baseLbx = "cmbmounc.lbx"
            }
        case CombatLandscapeTundra:
            if plane == data.PlaneArcanus {
                baseLbx = "cmbtundr.lbx"
            } else {
                baseLbx = "cmbtundc.lbx"
            }
        case CombatLandscapeWater:
            // water only has 4
            tileMax = 4
            if plane == data.PlaneArcanus {
                baseLbx = "cmbtcity.lbx"
                tileStart = 109
            } else {
                baseLbx = "chriver.lbx"
                tileStart = 12
            }
    }

    maybeExtraTile := func() TileTop {
        // water never has trees/rocks
        if landscape == CombatLandscapeWater {
            return TileTop{Index: -1}
        }

        if rand.N(10) == 0 {
            // trees/rocks
            return TileTop{
                Lbx: baseLbx,
                Index: 48 + rand.N(10),
                Alignment: TileAlignMiddle,
            }
        }
        return TileTop{Index: -1}
    }

    tiles := make([][]Tile, height)
    for y := 0; y < len(tiles); y++ {
        tiles[y] = make([]Tile, width)
        for x := 0; x < len(tiles[y]); x++ {
            tiles[y][x] = Tile{
                // Index: rand.N(48),
                Lbx: baseLbx,
                Index: tileStart + rand.N(tileMax),
                ExtraObject: maybeExtraTile(),
            }
        }
    }

    // defending city, so place city tiles around
    if zone.City != nil {

        townSquare := image.Rect(TownCenterX - 2, TownCenterY - 2, TownCenterX + 1, TownCenterY + 1)

        randTownSquare := func() (int, int) {
            x := rand.N(townSquare.Dx())
            y := rand.N(townSquare.Dy())
            return townSquare.Min.X + x, townSquare.Min.Y + y
        }

        flyingFortress := zone.City != nil && zone.City.HasEnchantment(data.CityEnchantmentFlyingFortress)

        // clear all space around the city
        for x := townSquare.Min.X; x <= townSquare.Max.X; x++ {
            for y := townSquare.Min.Y; y <= townSquare.Max.Y; y++ {
                tiles[y][x].ExtraObject.Index = -1
                tiles[y][x].InsideTown = true
                tiles[y][x].Flying = flyingFortress
            }
        }

        // add random houses
        for range 8 {
            x, y := randTownSquare()

            tiles[y][x].ExtraObject = TileTop{
                Lbx: "cmbtcity.lbx",
                Index: 2 + rand.N(5),
                Alignment: TileAlignBottom,
            }
        }

        if zone.City.HasWallOfFire() {
            createWallOfFire(tiles, TownCenterX, TownCenterY, 4, 0)
        }

        if zone.City.HasWallOfDarkness() {
            createWallOfDarkness(tiles, TownCenterX, TownCenterY, 4, 0)
        }

        if zone.City.HasWall() {
            createCityWall(tiles, TownCenterX, TownCenterY, 4)
        }

    } else {
        // FIXME: maybe put these in the sorted list in the combat screen draw method
        switch zone.Encounter {
            case ZoneTower:
                tiles[TownCenterY][TownCenterX].ExtraObject = TileTop{
                    Lbx: "cmbtcity.lbx",
                    Index: 20,
                    Alignment: TileAlignBottom,
                }
            case ZoneAbandonedKeep:
                tiles[TownCenterY][TownCenterX].ExtraObject = TileTop{
                    Lbx: "cmbtcity.lbx",
                    Index: 22,
                    Alignment: TileAlignBottom,
                }
            case ZoneAncientTemple:
                tiles[TownCenterY][TownCenterX].ExtraObject = TileTop{
                    Lbx: "cmbtcity.lbx",
                    Index: 23,
                    Alignment: TileAlignBottom,
                }
            case ZoneFallenTemple:
                tiles[TownCenterY][TownCenterX].ExtraObject = TileTop{
                    Lbx: "cmbtcity.lbx",
                    // FIXME: check on this
                    Index: 21,
                    Alignment: TileAlignBottom,
                }
            case ZoneLair:
                tiles[TownCenterY][TownCenterX].ExtraObject = TileTop{
                    Lbx: "cmbtcity.lbx",
                    Index: 19,
                    Alignment: TileAlignBottom,
                }
            case ZoneRuins, ZoneDungeon:
                tiles[TownCenterY][TownCenterX].ExtraObject = TileTop{
                    Lbx: "cmbtcity.lbx",
                    Index: 21,
                    Alignment: TileAlignBottom,
                }
            case ZoneNatureNode:
                tiles[TownCenterY][TownCenterX].ExtraObject = TileTop{
                    Lbx: "cmbtcity.lbx",
                    Index: 65,
                    Alignment: TileAlignBottom,
                }
            case ZoneSorceryNode:
                tiles[TownCenterY][TownCenterX].ExtraObject = TileTop{
                    Lbx: "cmbtcity.lbx",
                    Index: 66,
                    Alignment: TileAlignBottom,
                }
            case ZoneChaosNode:
                tiles[TownCenterY-1][TownCenterX].ExtraObject = TileTop{
                    Drawer: func(screen *ebiten.Image, imageCache *util.ImageCache, options *ebiten.DrawImageOptions, counter uint64) {
                        base, _ := imageCache.GetImageTransform("chriver.lbx", 32, 0, "crop", util.AutoCrop)
                        scale.DrawScaled(screen, base, options)

                        top, _ := imageCache.GetImage("chriver.lbx", 24 + int((counter / 4) % 8), 0)
                        var geom2 ebiten.GeoM
                        geom2.Translate(float64(16), float64(-3))
                        geom2.Concat(options.GeoM)

                        saved := options.GeoM
                        options.GeoM = geom2
                        scale.DrawScaled(screen, top, options)
                        options.GeoM = saved
                    },
                }
        }
    }

    return tiles
}

type CardinalDirection int
const (
    DirectionNorth CardinalDirection = iota
    DirectionEast
    DirectionSouth
    DirectionWest
)

func createWallArea(centerX int, centerY int, sideLength int, set func(int, int, CardinalDirection), inside func(int, int)) {
    minX := centerX - sideLength/2
    maxX := minX + sideLength - 1
    minY := centerY - sideLength/2
    maxY := minY + sideLength - 1

    for x := minX; x <= maxX; x++ {
        set(x, minY, DirectionWest)
        set(x, maxY, DirectionEast)
    }

    for y := minY; y <= maxY; y++ {
        set(minX, y, DirectionSouth)
        set(maxX, y, DirectionNorth)
    }

    for x := minX; x <= maxX; x++ {
        for y := minY; y <= maxY; y++ {
            inside(x, y)
        }
    }
}

// update the Fire set on the tiles centered around x/y with a length of sideLength
func createWallOfFire(tiles [][]Tile, centerX int, centerY int, sideLength int, activateCounter uint64) {
    set := func(x int, y int, direction CardinalDirection) {
        tile := &tiles[y][x]
        if tile.Fire == nil {
            tile.Fire = set.MakeSet[FireSide]()
        }

        tile.FireActive = activateCounter

        switch direction {
            case DirectionNorth: tile.Fire.Insert(FireSideNorth)
            case DirectionEast: tile.Fire.Insert(FireSideEast)
            case DirectionSouth: tile.Fire.Insert(FireSideSouth)
            case DirectionWest: tile.Fire.Insert(FireSideWest)
        }
    }

    inside := func(x int, y int) {
        tile := &tiles[y][x]
        tile.InsideFire = true
    }

    createWallArea(centerX, centerY, sideLength, set, inside)
}

func createCityWall(tiles [][]Tile, centerX int, centerY int, sideLength int) {
    set := func(x int, y int, direction CardinalDirection) {
        tile := &tiles[y][x]
        if tile.Wall == nil {
            tile.Wall = set.MakeSet[WallKind]()
        }

        switch direction {
            case DirectionNorth: tile.Wall.Insert(WallKindNorth)
            case DirectionEast: tile.Wall.Insert(WallKindEast)
            case DirectionSouth: tile.Wall.Insert(WallKindSouth)
            case DirectionWest: tile.Wall.Insert(WallKindWest)
        }
    }

    inside := func(x int, y int) {
        tile := &tiles[y][x]
        tile.InsideWall = true
    }

    createWallArea(centerX, centerY, sideLength, set, inside)

    // set gate tile

    minY := centerY - sideLength/2
    maxY := minY + sideLength - 1
    tiles[maxY][centerX-1].Wall.Clear()
    tiles[maxY][centerX-1].Wall.Insert(WallKindGate)
}

func createWallOfDarkness(tiles [][]Tile, centerX int, centerY int, sideLength int, activateCounter uint64) {
    set := func(x int, y int, direction CardinalDirection) {
        tile := &tiles[y][x]
        if tile.Darkness == nil {
            tile.Darkness = set.MakeSet[DarknessSide]()
        }

        tile.DarknessActive = activateCounter

        switch direction {
            case DirectionNorth: tile.Darkness.Insert(DarknessSideNorth)
            case DirectionEast: tile.Darkness.Insert(DarknessSideEast)
            case DirectionSouth: tile.Darkness.Insert(DarknessSideSouth)
            case DirectionWest: tile.Darkness.Insert(DarknessSideWest)
        }
    }

    inside := func(x int, y int) {
        tile := &tiles[y][x]
        tile.InsideDarkness = true
    }

    createWallArea(centerX, centerY, sideLength, set, inside)
}

// for units that are cursed with confusion, this is the action they will take on their turn
type ConfusionAction int
const (
    ConfusionActionNone ConfusionAction = iota
    ConfusionActionDoNothing
    ConfusionActionMoveRandomly
    ConfusionActionEnemyControl
)

type ArmyUnit struct {
    // unique id to identify the unit, for use in networked combat
    Id uint64

    Unit units.StackUnit
    Facing units.Facing
    Moving bool
    X int
    Y int
    // Health int
    MovesLeft fraction.Fraction

    Spells spellbook.Spells
    SpellCharges map[spellbook.Spell]int
    CastingSkill float32
    Casted bool

    // track total damage applied to this unit
    NormalDamage int
    IrreversableDamage int
    UndeadDamage int

    // health of the web spell cast on this unit
    WebHealth int

    Model *CombatModel

    Team Team

    // how many units were just lost due to an attack/spell/something that caused damage
    LostUnits int
    LostUnitsTime int

    // height above the ground, negative for partially below ground
    Height int
    // how much alpha to apply to the unit, 1 is invisible, 0 is fully visible
    Fade float32

    // true if this unit was summoned via a spell
    Summoned bool

    // whether this unit is currently under the effects of the Confusion curse
    ConfusionAction ConfusionAction

    // number of times this unit was attacked this turn
    Attacked int

    // number of ranged attacks remaining
    RangedAttacks int

    Attacking bool
    Defending bool

    MoveX float64
    MoveY float64
    CurrentPath pathfinding.Path

    LastTurn int

    // enchantments applied to the unit during combat, usually by a spell
    Enchantments []data.UnitEnchantment
    // separate list of enchantments cast by the opposite wizard
    Curses []data.UnitEnchantment

    // ugly to need this, but this caches paths computed for the unit
    Paths map[image.Point]pathfinding.Path
}

func (unit *ArmyUnit) GetX() int {
    return unit.X
}

func (unit *ArmyUnit) GetY() int {
    return unit.Y
}

// true if this unit can destroy walls with a ranged attack
func (unit *ArmyUnit) CanDestroyWallsRangedAttack() bool {
    attackType := unit.GetRangedAttackDamageType()

    return (attackType == units.DamageRangedPhysical || attackType == units.DamageRangedBoulder) && unit.HasAbility(data.AbilityWallCrusher)
}

func (unit *ArmyUnit) CanTeleport() bool {
    return unit.HasAbility(data.AbilityTeleporting) || unit.HasAbility(data.AbilityMerging)
}

func (unit *ArmyUnit) IsUndead() bool {
    return unit.Unit.IsUndead()
}

func (unit *ArmyUnit) SetFade(fade float32) {
    unit.Fade = fade
}

func (unit *ArmyUnit) SetHeight(height int) {
    unit.Height = height
}

func (unit *ArmyUnit) RaiseFromDead() {
    // make sure health is 0 first
    unit.Unit.AdjustHealth(-unit.GetMaxHealth())
    // then raise to 1/2
    unit.Heal(unit.GetMaxHealth()/2)
    unit.Enchantments = nil
    unit.Curses = nil
    unit.WebHealth = 0
}

func (unit *ArmyUnit) IsAsleep() bool {
    return unit.HasCurse(data.UnitCurseBlackSleep)
}

func (unit *ArmyUnit) IsWebbed() bool {
    return unit.WebHealth > 0
}

// returns a positive number of how much to reduce resistance by
func (unit *ArmyUnit) GetSpellSave() int {
    return unit.Unit.GetSpellSave()
}

func (unit *ArmyUnit) GetCastingSkill() float32 {
    return unit.CastingSkill
}

func (unit *ArmyUnit) CanRangeAttack() bool {
    if unit.GetRangedAttackDamageType() == units.DamageRangedMagical && unit.CastingSkill >= 3 {
        return true
    }

    return unit.RangedAttacks > 0
}

func (unit *ArmyUnit) UseRangeAttack() RemoteEvent {
    if unit.GetRangedAttackDamageType() == units.DamageRangedMagical && unit.CastingSkill >= 3 {
        unit.CastingSkill = max(0, unit.CastingSkill - 3)
    } else if unit.RangedAttacks > 0 {
        unit.RangedAttacks -= 1
    }

    return nil
}

func (unit *ArmyUnit) GetDamageSource() DamageSource {
    if unit.Unit.IsHero() {
        return DamageSourceHero
    }

    if unit.GetRace() == data.RaceFantastic {
        return DamageSourceFantastic
    }

    return DamageSourceNormal
}

func (unit *ArmyUnit) CanNegateWeaponImmunity() bool {
    // any non-normal weapon
    if unit.GetWeaponBonus() != data.WeaponNone {
        return true
    }

    enchantments := []data.UnitEnchantment{
        data.UnitEnchantmentEldritchWeapon,
        data.UnitEnchantmentFlameBlade,
        data.UnitEnchantmentHolyWeapon,
    }

    for _, enchantment := range enchantments {
        if unit.HasEnchantment(enchantment) {
            return true
        }
    }

    if unit.Model.IsEnchantmentActive(data.CombatEnchantmentMetalFires, unit.Team) {
        return true
    }

    return false
}

func (unit *ArmyUnit) ProcessWeb() {
    if unit.WebHealth > 0 {
        damage := max(unit.GetMeleeAttackPower(), unit.GetRangedAttackPower())
        damage += int(unit.GetAbilityValue(data.AbilityFireBreath))
        unit.WebHealth -= damage
    }
}

func (unit *ArmyUnit) ReduceInvulnerability(damage int) int {
    if unit.HasEnchantment(data.UnitEnchantmentInvulnerability) {
        return max(0, damage - 2)
    }

    return damage
}

func (unit *ArmyUnit) IsFlying() bool {
    // a webbed unit is not flying
    // a sleeping unit is also not flying
    return unit.Unit.IsFlying() && !unit.HasCurse(data.UnitCurseWeb) && !unit.IsAsleep()
}

func (unit *ArmyUnit) IsInvisible() bool {
    return unit.HasAbility(data.AbilityInvisibility) || unit.Model.IsEnchantmentActive(data.CombatEnchantmentMassInvisibility, unit.Team)
}

func (unit *ArmyUnit) CanSee(other *ArmyUnit) bool {
    if other.IsInvisible() {
        return unit.HasAbility(data.AbilityIllusionsImmunity)
    }

    return true
}

func (unit *ArmyUnit) IsSwimmer() bool {
    return unit.Unit.IsSwimmer()
}

func (unit *ArmyUnit) GetAbilities() []data.Ability {
    var enchantmentAbilities []data.Ability
    for _, enchantment := range unit.Enchantments {
        enchantmentAbilities = append(enchantmentAbilities, enchantment.Abilities()...)
    }

    return append(unit.Unit.GetAbilities(), enchantmentAbilities...)
}

func (unit *ArmyUnit) GetArtifactSlots() []artifact.ArtifactSlot {
    return unit.Unit.GetArtifactSlots()
}

func (unit *ArmyUnit) GetHeroExperienceLevel() units.HeroExperienceLevel {
    return unit.Unit.GetHeroExperienceLevel()
}

func (unit *ArmyUnit) GetExperienceLevel() units.NormalExperienceLevel {
    return unit.Unit.GetExperienceLevel()
}

func (unit *ArmyUnit) GetExperience() int {
    return unit.Unit.GetExperience()
}

func (unit *ArmyUnit) GetExperienceData() units.ExperienceData {
    return unit.Unit.GetExperienceData()
}

func (unit *ArmyUnit) GetRace() data.Race {
    return unit.Unit.GetRace()
}

func (unit *ArmyUnit) GetArtifacts() []*artifact.Artifact {
    return unit.Unit.GetArtifacts()
}

func (unit *ArmyUnit) GetBanner() data.BannerType {
    return unit.Unit.GetBanner()
}

func (unit *ArmyUnit) GetCombatIndex(facing units.Facing) int {
    return unit.Unit.GetCombatIndex(facing)
}

func (unit *ArmyUnit) GetCombatLbxFile() string {
    return unit.Unit.GetCombatLbxFile()
}

func (unit *ArmyUnit) GetCount() int {
    return unit.Unit.GetCount()
}

func (unit *ArmyUnit) GetLeadUnitHealth() int {
    health := unit.GetHealth()
    health_per_figure := unit.GetMaxHealth() / unit.GetCount()

    remaining := health % health_per_figure
    if remaining == 0 {
        return health_per_figure
    }
    return remaining
}

func (unit *ArmyUnit) GetVisibleCount() int {
    return unit.Unit.GetVisibleCount()
}

func (unit *ArmyUnit) GetBaseDefense() int {
    return unit.Unit.GetBaseDefense()
}

func (unit *ArmyUnit) GetBaseHitPoints() int {
    return unit.Unit.GetBaseHitPoints()
}

func (unit *ArmyUnit) GetBaseMeleeAttackPower() int {
    return unit.Unit.GetBaseMeleeAttackPower()
}

func (unit *ArmyUnit) GetBaseRangedAttackPower() int {
    return unit.Unit.GetBaseRangedAttackPower()
}

func (unit *ArmyUnit) GetBaseResistance() int {
    return unit.Unit.GetBaseResistance()
}

func (unit *ArmyUnit) GetFullHitPoints() int {
    base := unit.GetBaseHitPoints()
    for _, enchantment := range unit.Enchantments {
        base += unit.Unit.HitPointsEnchantmentBonus(enchantment)
    }
    return base
}

func (unit *ArmyUnit) GetHealth() int {
    return unit.GetMaxHealth() - unit.GetDamage()
}

func (unit *ArmyUnit) GetMaxHealth() int {
    return unit.GetFullHitPoints() * unit.GetCount()
}

func (unit *ArmyUnit) GetHitPoints() int {
    return (unit.GetMaxHealth() - unit.GetDamage()) / unit.GetCount()
    /*
    base := unit.Unit.GetHitPoints()

    for _, enchantment := range unit.Enchantments {
        base += unit.Unit.HitPointsEnchantmentBonus(enchantment)
    }

    return base
    */

    // return unit.Unit.GetHealth() / unit.Unit.GetCount()
}

func (unit *ArmyUnit) GetRangedAttackDamageType() units.Damage {
    return unit.Unit.GetRangedAttackDamageType()
}

func (unit *ArmyUnit) GetDamage() int {
    return unit.Unit.GetDamage()
}

func (unit *ArmyUnit) GetRangedMagicRealm() data.MagicType {
    return unit.Unit.GetRangedMagicalRealm()
}

func (unit *ArmyUnit) GetRealm() data.MagicType {
    if unit.Unit.IsUndead() {
        return data.DeathMagic
    }

    return unit.Unit.GetRealm()
}

func (unit *ArmyUnit) GetWeaponBonus() data.WeaponBonus {
    if unit.Unit.GetRace() != data.RaceFantastic && unit.Model.IsEnchantmentActive(data.CombatEnchantmentMetalFires, unit.Team) && !unit.HasEnchantment(data.UnitEnchantmentFlameBlade){
        if unit.Unit.GetWeaponBonus() == data.WeaponNone {
            return data.WeaponMagic
        }
    }

    return unit.Unit.GetWeaponBonus()
}

// true if this unit is immune to all effects from the given magic realm
func (unit *ArmyUnit) IsMagicImmune(magic data.MagicType) bool {
    if unit.HasAbility(data.AbilityMagicImmunity) {
        return true
    }

    switch magic {
        case data.DeathMagic:
            if unit.HasAbility(data.AbilityDeathImmunity) || unit.HasEnchantment(data.UnitEnchantmentRighteousness) {
                return true
            }
        case data.ChaosMagic:
            if unit.HasEnchantment(data.UnitEnchantmentRighteousness) {
                return true
            }
    }

    return false
}

// true if this unit has the same realm as the current magic node
func (unit *ArmyUnit) UnderNodeInfluence() bool {
    realm := unit.GetRealm()
    return realm != data.MagicNone && realm == unit.Model.Influence
}

func (unit *ArmyUnit) GetAbilityValue(ability data.AbilityType) float32 {
    // metal fires adds 1 to thrown attacks
    if ability == data.AbilityThrown {
        value := unit.Unit.GetAbilityValue(ability)
        if value > 0 {
            modifier := float32(0)

            if unit.UnderNodeInfluence() {
                modifier += 2
            }

            for _, enchantment := range unit.Enchantments {
                modifier += float32(unit.Unit.MeleeEnchantmentBonus(enchantment))
            }

            shattered := false

            for _, curse := range unit.Curses {
                switch curse {
                    case data.UnitCurseMindStorm: modifier -= 5
                    case data.UnitCurseShatter: shattered = true
                }
            }

            // count metal fires, but only if flame blade is not active
            if unit.Unit.GetRace() != data.RaceFantastic && unit.Model.IsEnchantmentActive(data.CombatEnchantmentMetalFires, unit.Team) && !unit.HasEnchantment(data.UnitEnchantmentFlameBlade) {
                modifier += 1
            }

            modifier += float32(unit.battlefieldAttackStrengthModifier())
            modifier += float32(unit.Model.GetLeadershipBonus(unit)) / 2

            final := value + modifier

            if shattered && final > 0 {
                return 1
            }

            return max(0, final)
        }
    }

    if ability == data.AbilityFireBreath || ability == data.AbilityLightningBreath {
        value := unit.Unit.GetAbilityValue(ability)
        if value > 0 {
            modifier := float32(0)

            shattered := false

            if unit.UnderNodeInfluence() {
                modifier += 2
            }

            for _, curse := range unit.Curses {
                switch curse {
                    case data.UnitCurseMindStorm: modifier -= 5
                    case data.UnitCurseShatter: shattered = true
                }
            }

            modifier += float32(unit.battlefieldAttackStrengthModifier())
            modifier += float32(unit.Model.GetLeadershipBonus(unit)) / 2

            final := value + modifier

            if shattered && final > 0 {
                return 1
            }

            return max(0, final)
        }

        return value
    }

    if ability == data.AbilityPoisonTouch /* || ability == data.AbilityLifeSteal */ || ability == data.AbilityStoningTouch ||
       ability == data.AbilityDispelEvil || ability == data.AbilityDeathTouch /* || ability == data.AbilityDestruction */ {

        // FIXME: how does the value get used for dispel evil, death touch, destruction?
        // FIXME: life steal is already negative, so subtracting 1 would make it even more powerful

        value := unit.Unit.GetAbilityValue(ability)
        if value > 0 {
            modifier := float32(0)

            if unit.Model.IsEnchantmentActive(data.CombatEnchantmentBlackPrayer, oppositeTeam(unit.Team)) {
                modifier -= 1
            }

            return max(0, value + modifier)
        }

        return value
    }

    // FIXME: add magic influence to doom gaze (and maybe other gazes)

    return unit.Unit.GetAbilityValue(ability)
}

func (unit *ArmyUnit) GetCounterAttackToHit(defender *ArmyUnit) int {
    base := unit.GetToHitMelee(defender)
    // if somehow the unit already has <10% tohit then just return that
    if base < 10 {
        return base
    }

    // for every 2 attacks against this unit, reduce tohit by 10%
    reduction := 10 * (unit.Attacked / 2)

    // tohit cannot go below 10%
    return max(10, base - reduction)
}

func (model *CombatModel) hasPrayer(team Team) bool {
    return model.IsEnchantmentActive(data.CombatEnchantmentHighPrayer, team) ||
        model.IsEnchantmentActive(data.CombatEnchantmentPrayer, team)
}

func (unit *ArmyUnit) GetToHitMelee(defender *ArmyUnit) int {
    return unit.getAttackToHit(defender, true)
}

func (unit *ArmyUnit) getAttackToHit(defender *ArmyUnit, melee bool) int {
    modifier := 0

    if unit.Model.hasPrayer(unit.Team) {
        modifier += 10
    }
    // Only enemy melee attacks (including counters) take Prayer's accuracy penalty.
    if melee && unit.Team != defender.Team && unit.Model.hasPrayer(defender.Team) {
        modifier -= 10
    }

    if unit.HasCurse(data.UnitCurseVertigo) {
        modifier -= 20
    }

    if defender.HasAbility(data.AbilityLucky) {
        modifier -= 10
    }

    if defender.IsInvisible() && !unit.HasAbility(data.AbilityIllusionsImmunity) {
        modifier -= 10
    }

    return max(0, unit.Unit.GetToHitMelee() + modifier - unit.warpRealityPenalty())
}

func (unit *ArmyUnit) warpRealityPenalty() int {
    // Chaos fantastic units, including Chaos-channeled units, are exempt.
    if unit.Model.IsEnchantmentActive(data.CombatEnchantmentWarpReality, TeamEither) &&
        (unit.GetRace() != data.RaceFantastic || unit.GetRealm() != data.ChaosMagic) {
        return 20
    }
    return 0
}

type UnitResistance interface {
    GetResistance() int
    HasEnchantment(data.UnitEnchantment) bool
    HasAbility(data.AbilityType) bool
}

// get the resistance of the unit, taking into account enchantments and curses that apply to the specific magic type
func GetResistanceFor(unit UnitResistance, magic data.MagicType) int {
    base := unit.GetResistance()
    modifier := 0

    if unit.HasEnchantment(data.UnitEnchantmentBless) {
        switch magic {
            case data.DeathMagic, data.ChaosMagic: modifier += 3
        }
    }

    if unit.HasEnchantment(data.UnitEnchantmentRighteousness) {
        switch magic {
            case data.DeathMagic, data.ChaosMagic: modifier += 30
        }
    }

    if unit.HasEnchantment(data.UnitEnchantmentResistMagic) {
        modifier += 5
    }

    if unit.HasEnchantment(data.UnitEnchantmentElementalArmor) {
        switch magic {
            case data.NatureMagic, data.ChaosMagic: modifier += 10
        }
    }

    if unit.HasEnchantment(data.UnitEnchantmentResistElements) {
        switch magic {
            case data.NatureMagic, data.ChaosMagic: modifier += 3
        }
    }

    if unit.HasAbility(data.AbilityDeathImmunity) && magic == data.DeathMagic {
        modifier = 50
    }

    if unit.HasAbility(data.AbilityMagicImmunity) {
        modifier = 50
    }

    return base + modifier
}

func (unit *ArmyUnit) GetResistance() int {
    modifier := 0

    // magic node influencing fantastic creatures
    if unit.UnderNodeInfluence() {
        modifier += 2
    }

    // charmed heroes have +30 resistance during battle
    if unit.HasAbility(data.AbilityCharmed) {
        modifier += 30
    }

    for _, enchantment := range unit.Enchantments {
        modifier += unit.Unit.ResistanceEnchantmentBonus(enchantment)
    }

    modifier += unit.GetHolyBonusModifier()

    for _, curse := range unit.Curses {
        switch curse {
            case data.UnitCurseMindStorm: modifier -= 5
            // FIXME: it could be the case that warp creature sets the base resistance to 0, but leaves the modifier alone
            // should the various enchantments in effect still apply if the unit has warp creature resistance?
            case data.UnitCurseWarpCreatureResistance: return 0
        }
    }

    hasRighteousness := unit.HasEnchantment(data.UnitEnchantmentRighteousness)

    if !hasRighteousness && unit.Model.IsEnchantmentActive(data.CombatEnchantmentBlackPrayer, oppositeTeam(unit.Team)) {
        modifier -= 2
    }

    if unit.Model.IsEnchantmentActive(data.CombatEnchantmentHighPrayer, unit.Team) {
        modifier += 3
    } else if unit.Model.IsEnchantmentActive(data.CombatEnchantmentPrayer, unit.Team) {
        modifier++
    }

    if unit.Unit.GetRace() == data.RaceFantastic && unit.Model.IsEnchantmentActive(data.CombatEnchantmentDarkness, TeamEither) {
        switch unit.GetRealm() {
            case data.DeathMagic: modifier += 1
            case data.LifeMagic:
                if !hasRighteousness {
                    modifier -= 1
                }
        }
    }

    if unit.Unit.GetRace() == data.RaceFantastic && unit.Model.IsEnchantmentActive(data.CombatEnchantmentTrueLight, TeamEither) {
        switch unit.GetRealm() {
            case data.LifeMagic: modifier += 1
            case data.DeathMagic: modifier -= 1
        }
    }

    return max(0, unit.Unit.GetResistance() + modifier)
}

// get defense against a specific magic type
func GetDefenseFor(unit UnitDamage, magic data.MagicType) int {
    // berserk prevents any enchantments from applying
    if unit.HasEnchantment(data.UnitEnchantmentBerserk) {
        return 0
    }

    base := unit.GetDefense()
    modifier := 0

    if unit.HasEnchantment(data.UnitEnchantmentBless) {
        switch magic {
            case data.DeathMagic, data.ChaosMagic: modifier += 3
        }
    }

    if unit.HasEnchantment(data.UnitEnchantmentElementalArmor) {
        switch magic {
            case data.NatureMagic, data.ChaosMagic: modifier += 10
        }
    }

    if unit.HasEnchantment(data.UnitEnchantmentResistElements) {
        switch magic {
            case data.NatureMagic, data.ChaosMagic: modifier += 3
        }
    }

    return base + modifier
}

func (unit *ArmyUnit) GetDefense() int {
    if unit.HasEnchantment(data.UnitEnchantmentBerserk) {
        return 0
    }

    modifier := 0

    // magic node influencing fantastic creatures
    if unit.UnderNodeInfluence() {
        modifier += 2
    }

    for _, enchantment := range unit.Enchantments {
        modifier += unit.Unit.DefenseEnchantmentBonus(enchantment)
    }

    modifier += unit.GetHolyBonusModifier()

    warpCreatureDefense := false

    for _, curse := range unit.Curses {
        switch curse {
            case data.UnitCurseMindStorm: modifier -= 5
            case data.UnitCurseVertigo: modifier -= 1
            case data.UnitCurseWarpCreatureDefense: warpCreatureDefense = true
        }
    }

    if unit.Model.IsEnchantmentActive(data.CombatEnchantmentHighPrayer, unit.Team) {
        modifier += 2
    }

    if unit.Model.IsEnchantmentActive(data.CombatEnchantmentBlackPrayer, oppositeTeam(unit.Team)) {
        modifier -= 1
    }

    if unit.Unit.GetRace() == data.RaceFantastic && unit.Model.IsEnchantmentActive(data.CombatEnchantmentDarkness, TeamEither) {
        switch unit.GetRealm() {
            case data.DeathMagic: modifier += 1
            case data.LifeMagic: modifier -= 1
        }
    }

    if unit.Unit.GetRace() == data.RaceFantastic && unit.Model.IsEnchantmentActive(data.CombatEnchantmentTrueLight, TeamEither) {
        switch unit.GetRealm() {
            case data.LifeMagic: modifier += 1
            case data.DeathMagic: modifier -= 1
        }
    }

    final := unit.Unit.GetDefense() + modifier
    if warpCreatureDefense {
        final /= 2
    }

    return max(0, final)
}

func (unit *ArmyUnit) GetRangedAttackPower() int {
    if unit.Unit.GetRangedAttackPower() == 0 {
        return 0
    }

    modifier := 0

    // magic node influencing fantastic creatures
    if unit.UnderNodeInfluence() {
        modifier += 2
    }

    for _, enchantment := range unit.Enchantments {
        modifier += unit.Unit.RangedEnchantmentBonus(enchantment)
    }

    shattered := false

    for _, curse := range unit.Curses {
        switch curse {
            case data.UnitCurseMindStorm: modifier -= 5
            case data.UnitCurseWeakness:
                if unit.Unit.GetRangedAttackDamageType() == units.DamageRangedPhysical {
                    modifier -= 2
                }
            case data.UnitCurseShatter: shattered = true
        }
    }

    if unit.Unit.GetRace() != data.RaceFantastic && unit.Model.IsEnchantmentActive(data.CombatEnchantmentMetalFires, unit.Team) && !unit.HasEnchantment(data.UnitEnchantmentFlameBlade) {
        if unit.GetRangedAttackDamageType() == units.DamageRangedPhysical {
            modifier += 1
        }
    }

    modifier += unit.battlefieldAttackStrengthModifier()
    modifier += unit.Model.GetLeadershipBonus(unit) / 2

    final := unit.Unit.GetRangedAttackPower() + modifier

    if shattered && final > 0 {
        return 1
    }

    return max(0, final)
}

// Common attack strength modifiers from Black Prayer, Darkness, and True Light.
func (unit *ArmyUnit) battlefieldAttackStrengthModifier() int {
    modifier := 0
    if unit.Model.IsEnchantmentActive(data.CombatEnchantmentBlackPrayer, oppositeTeam(unit.Team)) {
        modifier--
    }

    if unit.GetRace() == data.RaceFantastic {
        darknessBonus := 0
        switch unit.GetRealm() {
            case data.DeathMagic: darknessBonus = 1
            case data.LifeMagic: darknessBonus = -1
        }

        if unit.Model.IsEnchantmentActive(data.CombatEnchantmentDarkness, TeamEither) {
            modifier += darknessBonus
        }
        if unit.Model.IsEnchantmentActive(data.CombatEnchantmentTrueLight, TeamEither) {
            modifier -= darknessBonus
        }
    }

    return modifier
}

func (unit *ArmyUnit) GetHolyBonusModifier() int {
    holyBonus := 0
    army := unit.Model.GetArmy(unit)
    for _, unit := range army.GetUnits() {
        if unit.HasAbility(data.AbilityHolyBonus) {
            value := int(unit.GetAbilityValue(data.AbilityHolyBonus))
            holyBonus = max(holyBonus, value)
        }
    }

    return holyBonus
}

func (unit *ArmyUnit) GetMeleeAttackPower() int {
    modifier := 0

    // magic node influencing fantastic creatures
    if unit.UnderNodeInfluence() {
        modifier += 2
    }

    for _, enchantment := range unit.Enchantments {
        modifier += unit.Unit.MeleeEnchantmentBonus(enchantment)
    }

    modifier += unit.GetHolyBonusModifier()

    shattered := false
    warpCreatureMelee := false

    for _, curse := range unit.Curses {
        switch curse {
            case data.UnitCurseMindStorm: modifier -= 5
            case data.UnitCurseWeakness: modifier -= 2
            case data.UnitCurseShatter: shattered = true
            case data.UnitCurseWarpCreatureMelee: warpCreatureMelee = true
        }
    }

    if unit.Model.IsEnchantmentActive(data.CombatEnchantmentHighPrayer, unit.Team) {
        if unit.Unit.GetMeleeAttackPower() > 0 {
            modifier += 2
        }
    }

    if (unit.Unit.GetRace() == data.RaceFantastic && unit.GetRealm() == data.DeathMagic) &&
        unit.Model.IsEnchantmentActive(data.CombatEnchantmentDarkness, TeamEither) {
        modifier += 1
    }

    if (unit.Unit.GetRace() == data.RaceFantastic && unit.GetRealm() == data.LifeMagic) &&
        unit.Model.IsEnchantmentActive(data.CombatEnchantmentDarkness, TeamEither) {
        modifier -= 1
    }

    if unit.Unit.GetRace() != data.RaceFantastic && unit.Model.IsEnchantmentActive(data.CombatEnchantmentMetalFires, unit.Team) && !unit.HasEnchantment(data.UnitEnchantmentFlameBlade) {
        if unit.Unit.GetMeleeAttackPower() > 0 {
            modifier += 1
        }
    }

    if unit.Unit.GetRace() == data.RaceFantastic && unit.Model.IsEnchantmentActive(data.CombatEnchantmentTrueLight, TeamEither) {
        switch unit.GetRealm() {
            case data.LifeMagic: modifier += 1
            case data.DeathMagic: modifier -= 1
        }
    }

    if unit.Model.IsEnchantmentActive(data.CombatEnchantmentBlackPrayer, oppositeTeam(unit.Team)) {
        modifier -= 1
    }

    berserkModifier := 1
    if unit.HasEnchantment(data.UnitEnchantmentBerserk) {
        berserkModifier = 2
    }

    modifier += unit.Model.GetLeadershipBonus(unit)

    final := (unit.Unit.GetMeleeAttackPower() + modifier) * berserkModifier

    if shattered && final > 0 {
        return 1
    }

    if warpCreatureMelee {
        final /= 2
    }

    return max(0, final)
}

func (unit *ArmyUnit) HasAbility(ability data.AbilityType) bool {
    if unit.Unit.HasAbility(ability) {
        return true
    }

    for _, enchantment := range unit.Enchantments {
        for _, grantedAbility := range enchantment.Abilities() {
            if grantedAbility.Ability == ability {
                return true
            }
        }
    }

    return false
}

func (unit *ArmyUnit) HasEnchantmentOnly(enchantment data.UnitEnchantment) bool {
    return slices.Contains(unit.Enchantments, enchantment)
}

func (unit *ArmyUnit) HasEnchantment(enchantment data.UnitEnchantment) bool {
    if unit.Unit.HasEnchantment(enchantment) {
        return true
    }

    for _, check := range unit.Enchantments {
        if check == enchantment {
            return true
        }
    }

    return false
}

// roughly represents the strength of this unit, used for strategic combat
func (unit *ArmyUnit) GetPower() int {
    power := 0

    power += unit.Unit.GetMaxHealth()
    power += unit.GetDefense()
    power += unit.GetResistance()
    power += unit.GetRangedAttackPower() * unit.Figures()
    power += unit.GetMeleeAttackPower() * unit.Figures()

    return power
}

// true if this unit can move through a tile with a wall tile
func (unit *ArmyUnit) CanTraverseWall() bool {
    return unit.IsFlying() || unit.HasAbility(data.AbilityMerging) || unit.HasAbility(data.AbilityTeleporting)
}

func (unit *ArmyUnit) ignoresMud() bool {
    return unit.IsFlying() || unit.CanTeleport() || unit.IsSwimmer() || unit.Unit.IsSailing()
}

func (model *CombatModel) movementAfterStep(unit *ArmyUnit, from, to image.Point, remaining fraction.Fraction) fraction.Fraction {
    if model != nil && from != to {
        if tile := model.GetTile(to.X, to.Y); tile != nil && tile.Mud && !unit.ignoresMud() {
            return fraction.Zero()
        }
    }
    return fraction.Zero().Max(remaining.Subtract(pathCost(from, to)))
}

func (unit *ArmyUnit) CanFollowPath(path pathfinding.Path, infiniteMovement bool) bool {
    movesLeft := unit.MovesLeft

    /*
    var start image.Point
    var end image.Point
    if len(path) > 0 {
        start = path[0]
        end = path[len(path) - 1]
    }

    log.Printf("Can move from %v,%v to %v,%v path %v", start.X, start.Y, end.X, end.Y, path)
    */

    for i := 1; i < len(path); i++ {
        if !infiniteMovement {
            if movesLeft.GreaterThan(fraction.FromInt(0)) {
                movesLeft = unit.Model.movementAfterStep(unit, path[i-1], path[i], movesLeft)
            } else {
                return false
            }
        }
    }

    return true
}

func (unit *ArmyUnit) GetCurses() []data.UnitEnchantment{
    return unit.Curses
}

func (unit *ArmyUnit) HasCurse(curse data.UnitEnchantment) bool {
    return slices.Contains(unit.Curses, curse)
}

func (unit *ArmyUnit) AddCurse(curse data.UnitEnchantment) {
    // skip duplicates
    if unit.HasCurse(curse) {
        return
    }

    unit.Curses = append(unit.Curses, curse)
}

func (unit *ArmyUnit) RemoveCurse(curse data.UnitEnchantment) {
    unit.Curses = slices.DeleteFunc(unit.Curses, func(check data.UnitEnchantment) bool {
        return check == curse
    })
    if curse == data.UnitCurseWeb {
        unit.WebHealth = 0
    }
}

func (unit *ArmyUnit) GetEnchantments() []data.UnitEnchantment {
    return append(append(slices.Clone(unit.Unit.GetEnchantments()), unit.Enchantments...), unit.Curses...)
}

func (unit *ArmyUnit) RemoveEnchantment(enchantment data.UnitEnchantment) {
    unit.Enchantments = slices.DeleteFunc(unit.Enchantments, func(check data.UnitEnchantment) bool {
        return enchantment == check
    })

    unit.Unit.RemoveEnchantment(enchantment)
}

func (unit *ArmyUnit) AddEnchantment(enchantment data.UnitEnchantment) {
    // skip duplicates
    if unit.HasEnchantment(enchantment) {
        return
    }

    unit.Enchantments = append(unit.Enchantments, enchantment)
}

func (unit *ArmyUnit) CanCast() bool {
    if unit.Casted {
        return false
    }

    if unit.MovesLeft.IsZero() {
        return false
    }

    for _, charges := range unit.SpellCharges {
        if charges > 0 {
            return true
        }
    }

    for _, spell := range unit.Spells.Spells {
        if int(unit.CastingSkill) >= spell.Cost(false) {
            return true
        }
    }

    return false
}

func (unit *ArmyUnit) GetMovementSpeed() fraction.Fraction {
    modifier := fraction.Zero()
    base := unit.Unit.GetMovementSpeed(false)

    base = unit.Unit.MovementSpeedEnchantmentBonus(base, unit.Enchantments)

    if unit.Model.IsEnchantmentActive(data.CombatEnchantmentEntangle, oppositeTeam(unit.Team)) {
        unaffected := unit.IsFlying() || unit.HasAbility(data.AbilityNonCorporeal)

        if !unaffected {
            modifier = modifier.Subtract(fraction.FromInt(1))
        }
    }

    return fraction.Zero().Max(base.Add(modifier))
}

func (unit *ArmyUnit) ResetTurnData(model *CombatModel) {
    unit.MovesLeft = unit.GetMovementSpeed()
    unit.Paths = make(map[image.Point]pathfinding.Path)
    unit.Casted = false
    unit.Attacked = 0

    unit.ConfusionAction = ConfusionActionNone

    if unit.HasCurse(data.UnitCurseConfusion) && model.IsLocalUnit(unit) {
        actions := []ConfusionAction{ConfusionActionDoNothing, ConfusionActionMoveRandomly, ConfusionActionEnemyControl, ConfusionActionNone}
        unit.ConfusionAction = actions[rand.N(len(actions))]

        model.RemoteConfusionAction(unit, unit.ConfusionAction)
    }
}

type DamageModifiers struct {
    // 50% less defense
    ArmorPiercing bool
    // 100% less defense
    Illusion bool

    // any protection offered by the city wall
    WallDefense int

    NegateWeaponImmunity bool

    EldritchWeapon bool

    // if the damage comes from a specific realm (for spells or magic damage)
    Magic data.MagicType

    DamageType DamageType
}

type UnitDamage interface {
    IsAsleep() bool
    HasAbility(ability data.AbilityType) bool
    HasEnchantment(enchantment data.UnitEnchantment) bool
    GetDefense() int
    ToDefend(modifiers DamageModifiers) int
    IsMagicImmune(magic data.MagicType) bool
    // returns the number of figures lost
    TakeDamage(damage int, damageType DamageType) int
    ReduceInvulnerability(damage int) int
    // how much health the lead unit has
    GetLeadUnitHealth() int
    GetHealth() int
    GetMaxHealth() int
    GetCount() int
    Figures() int
}

func ComputeDefense(unit UnitDamage, damage units.Damage, source DamageSource, modifiers DamageModifiers) int {
    if unit.IsAsleep() {
        return 0
    }

    toDefend := unit.ToDefend(modifiers)
    var defenseRolls int

    hasImmunity := false

    switch damage {
        case units.DamageRangedMagical:
            defenseRolls = GetDefenseFor(unit, modifiers.Magic)
            if unit.HasAbility(data.AbilityLargeShield) {
                defenseRolls += 2
            }

            if unit.IsMagicImmune(modifiers.Magic) {
                hasImmunity = true
            }
        case units.DamageRangedPhysical:
            defenseRolls = unit.GetDefense()
            if unit.HasAbility(data.AbilityLargeShield) {
                defenseRolls += 2
            }

            if unit.HasAbility(data.AbilityMissileImmunity) {
                hasImmunity = true
            }
        case units.DamageImmolation:
            defenseRolls = GetDefenseFor(unit, data.ChaosMagic)
            if unit.HasAbility(data.AbilityLargeShield) {
                defenseRolls += 2
            }

            if unit.HasAbility(data.AbilityMagicImmunity) || unit.HasEnchantment(data.UnitEnchantmentRighteousness) {
                // always completely immune to immolation
                return 1000
            }

            if unit.HasAbility(data.AbilityFireImmunity) {
                hasImmunity = true
            }

        case units.DamageFire:
            defenseRolls = GetDefenseFor(unit, modifiers.Magic)
            if unit.HasAbility(data.AbilityLargeShield) {
                defenseRolls += 2
            }

            if unit.HasAbility(data.AbilityMagicImmunity) || unit.HasAbility(data.AbilityFireImmunity) {
                hasImmunity = true
            }
        case units.DamageCold:
            defenseRolls = GetDefenseFor(unit, data.NatureMagic)
            if unit.HasAbility(data.AbilityLargeShield) {
                defenseRolls += 2
            }

            if unit.HasAbility(data.AbilityMagicImmunity) || unit.HasAbility(data.AbilityColdImmunity) {
                hasImmunity = true
            }
        case units.DamageThrown:
            defenseRolls = unit.GetDefense()
            if unit.HasAbility(data.AbilityLargeShield) {
                defenseRolls += 2
            }
        default:
            defenseRolls = unit.GetDefense()
    }

    switch damage {
        case units.DamageMeleePhysical, units.DamageRangedPhysical, units.DamageThrown:
            if unit.HasAbility(data.AbilityWeaponImmunity) && !modifiers.NegateWeaponImmunity && source == DamageSourceNormal {
                defenseRolls = max(defenseRolls, 10)
            }
    }

    if modifiers.ArmorPiercing {
        defenseRolls /= 2
    }

    // after armor piercing, wall defense is applied
    switch damage {
        case units.DamageRangedMagical,
             units.DamageRangedPhysical,
             units.DamageMeleePhysical:
            defenseRolls += modifiers.WallDefense
    }

    if hasImmunity {
        defenseRolls = 50
    }

    if modifiers.Illusion && !unit.HasAbility(data.AbilityIllusionsImmunity) {
        defenseRolls = 0
    }

    // log.Info("Unit has %v defense", defenseRolls)

    defense := ComputeRoll(defenseRolls, toDefend)

    return defense
}

// returns the damage reason why this unit died, which is the largest source of damage
func (unit *ArmyUnit) DeathReason() DamageType {
    if unit.NormalDamage >= unit.IrreversableDamage && unit.NormalDamage >= unit.UndeadDamage {
        return DamageNormal
    }

    if unit.UndeadDamage >= unit.IrreversableDamage && unit.UndeadDamage >= unit.NormalDamage {

        invalid := unit.Unit.IsHero() || unit.GetRealm() == data.DeathMagic || unit.Summoned || unit.HasAbility(data.AbilityMagicImmunity)
        if !invalid {
            return DamageUndead
        }
    }

    if unit.IrreversableDamage >= unit.NormalDamage && unit.IrreversableDamage >= unit.UndeadDamage {
        return DamageIrreversable
    }

    return DamageNormal
}

func (unit *ArmyUnit) TakeDamage(damage int, damageType DamageType) int {
    // keep track of how many figures were in this unit before damage occurred, so
    // that we can show a death animation for the lost figures
    visibleFigures := unit.VisibleFigures()
    // unit.LastVisibleFigures = unit.VisibleFigures()

    // the first figure should take damage, and if it dies then the next unit takes damage, etc
    unit.Unit.AdjustHealth(-damage)

    log.Debug("Unit %v took %v damage of type %v. Health now %v/%v", unit.Unit.GetName(), damage, damageType, unit.GetHealth(), unit.GetMaxHealth())

    switch damageType {
        case DamageNormal: unit.NormalDamage += damage
        case DamageIrreversable: unit.IrreversableDamage += damage
        case DamageUndead: unit.UndeadDamage += damage
    }

    lost := visibleFigures - unit.VisibleFigures()

    if unit.LostUnitsTime == 0 {
        // length of time (in updates) to show the lost units
        unit.LostUnitsTime = LostUnitsMax
        unit.LostUnits = lost
    } else {
        unit.LostUnits += lost
    }

    return lost
}

func (unit *ArmyUnit) Heal(amount int){
    maxHeal := unit.GetDamage() - unit.IrreversableDamage
    unit.Unit.AdjustHealth(max(0, min(amount, maxHeal)))
}

// apply damage to each individual figure such that each figure gets to individually block damage.
// this could potentially allow a damage of 5 to destroy a unit with 4 figures of 1HP each
// returns damage taken and number of visible units lost
func ApplyAreaDamage(unit UnitDamage, attackStrength int, damageType units.Damage, wallDefense int) (int, int) {
    totalDamage := 0
    health_per_figure := unit.GetMaxHealth() / unit.GetCount()

    modifiers := DamageModifiers{WallDefense: wallDefense}

    for range unit.Figures() {
        // FIXME: should this toHit=30 be based on the unit's toHitMelee?
        damage := ComputeRoll(attackStrength, 30)

        defense := ComputeDefense(unit, damageType, DamageSourceSpell, modifiers)

        // can't do more damage than a single figure has HP
        figureDamage := unit.ReduceInvulnerability(min(damage - defense, health_per_figure))
        if figureDamage > 0 {
            totalDamage += figureDamage
        }
    }

    totalDamage = min(totalDamage, unit.GetHealth())
    lost := unit.TakeDamage(totalDamage, DamageNormal)
    return totalDamage, lost
}

// apply damage to lead figure, and if it dies then keep applying remaining damage to the next figure
// FIXME: its possible that the damage can be passed to ComputeRoll() to determine how much actual damage is done
// returns damage taken and the number of visible figures lost
func ApplyDamage(unit UnitDamage, damageRolls []int, damageType units.Damage, source DamageSource, modifiers DamageModifiers) (int, int) {
    isMagic := damageType == units.DamageRangedMagical || damageType == units.DamageFire || damageType == units.DamageCold
    if isMagic && unit.HasAbility(data.AbilityMagicImmunity) {
        return 0, 0
    }

    taken := 0
    lost := 0
    for _, damage := range damageRolls {
        damage = unit.ReduceInvulnerability(damage)

        for damage > 0 && unit.GetHealth() > 0 {
            // compute defense, apply damage to lead figure. if lead figure dies, apply damage to next figure
            defense := ComputeDefense(unit, damageType, source, modifiers)
            damage -= defense

            if damage > 0 {
                // log.Printf("Applying %v damage to %v. Max health %v, count %v, figures %v", damage, unit, unit.GetMaxHealth(), unit.GetCount(), unit.Figures())
                healthLeft := unit.GetLeadUnitHealth()
                take := min(healthLeft, damage)
                lost += unit.TakeDamage(take, modifiers.DamageType)
                damage -= take

                taken += take
            }
        }
    }

    return taken, lost
}

func makeSummonDemonSpell() spellbook.Spell {
    return spellbook.Spell{
        Name: "Summon Demons",
        Index: 1000,
        AiGroup: 0,
        AiValue: 0,
        SpellType: 0, // what is this
        Section: spellbook.SectionSummoning,
        Realm: 4,
        Eligibility: spellbook.EligibilityCombatOnly,
        CastCost: 20,
        ResearchCost: 100,
        Sound: 107,
        Summoned: 193, // needed??
        Magic: data.DeathMagic,
        Rarity: spellbook.SpellRarityVeryRare,
    }
}

func (unit *ArmyUnit) InitializeSpells(allSpells spellbook.Spells, player ArmyPlayer, defendingCity bool) {
    unit.CastingSkill = unit.Unit.GetCastingSkill()
    unit.SpellCharges = make(map[spellbook.Spell]int)
    for _, ability := range unit.Unit.GetAbilities() {
        switch ability.Ability {
            case data.AbilityDoomBoltSpell:
                doomBolt := allSpells.FindByName("Doom Bolt")
                unit.SpellCharges[doomBolt] = int(ability.Value)
                // unit.Spells.AddSpell(doomBolt)
                // unit.CastingSkill += float32(doomBolt.CastCost)
            case data.AbilityFireballSpell:
                fireball := allSpells.FindByName("Fireball")
                unit.SpellCharges[fireball] = int(ability.Value)
            case data.AbilityHealingSpell:
                healing := allSpells.FindByName("Healing")
                unit.SpellCharges[healing] = int(ability.Value)
            case data.AbilityWebSpell:
                web := allSpells.FindByName("Web")
                unit.SpellCharges[web] = int(ability.Value)
            case data.AbilitySummonDemons:
                summonDemons := makeSummonDemonSpell()
                unit.SpellCharges[summonDemons] = int(ability.Value)
        }
    }

    // for units that are casters
    for _, knownSpell := range unit.Unit.GetKnownSpells() {
        spell := allSpells.FindByName(knownSpell)
        if spell.Valid() {
            unit.Spells.AddSpell(spell)
        } else {
            log.Error("unable to find spell %v for %v", knownSpell, unit.Unit.GetName())
        }
    }

    if unit.Unit.IsHero() {
        unit.Spells.AddAllSpells(player.GetKnownSpells().CombatSpells(defendingCity))
        unit.SpellCharges = unit.Unit.GetSpellChargeSpells()
    } else {
        if unit.GetRealm() != data.MagicNone {
            unit.Spells.AddAllSpells(allSpells.GetSpellsByMagic(unit.GetRealm()).CombatSpells(defendingCity))
        }
    }
}

func (unit *ArmyUnit) GetRangedAttacks() int {
    return unit.RangedAttacks
}

func (unit *ArmyUnit) SetRangedAttacks(attacks int) {
    unit.RangedAttacks = attacks
}

func (unit *ArmyUnit) getRangedToHit(defender *ArmyUnit, tileDistance int) int {
    toHit := unit.getAttackToHit(defender, false)

    // FIXME: if the unit has Holy Weapon and this is a magic ranged attack then the +10% to-hit should not apply

    // Magical ranged attacks don't suffer distance penalties.
    if unit.Unit.GetRangedAttackDamageType() != units.DamageRangedMagical {

        if unit.HasAbility(data.AbilityLongRange) {
            if tileDistance >= 3 {
                toHit -= 10
            }
        } else {
            if tileDistance >= 3 && tileDistance <= 5 {
                toHit -= 10
            } else if tileDistance >= 6 && tileDistance <= 8 {
                toHit -= 20
            } else if tileDistance > 8 {
                // The long-distance minimum must not undo Warp Reality's penalty.
                toHit = max(toHit - 30, 10 - unit.warpRealityPenalty())
            }
        }
    }

    return max(0, toHit)
}

// given the distance to the target in tiles, return the amount of range damage done
func (unit *ArmyUnit) ComputeRangeDamage(defender *ArmyUnit, tileDistance int) int {
    damage := ComputeRoll(unit.GetRangedAttackPower(), unit.getRangedToHit(defender, tileDistance))
    damage = unit.Model.applyBlur(unit, defender, damage, ComputeRoll)
    return defender.ReduceInvulnerability(damage)
}

func (unit *ArmyUnit) ComputeMeleeDamage(defender *ArmyUnit, fearFigure int, counterAttack bool) ([]int, bool) {

    if unit.GetMeleeAttackPower() == 0 {
        return nil, false
    }

    var rolls []int

    hit := false
    for range unit.Figures() - fearFigure {
        // even if all figures fail to cause damage, it still counts as a hit for touch purposes
        hit = true

        toHit := unit.GetToHitMelee(defender)
        if counterAttack {
            // counter attack to-hit might be penalized
            toHit = unit.GetCounterAttackToHit(defender)
        }
        damage := ComputeRoll(unit.GetMeleeAttackPower(), toHit)
        rolls = append(rolls, unit.Model.applyBlur(unit, defender, damage, ComputeRoll))
    }

    return rolls, hit
}

// return how many units should become afraid
func (unit *ArmyUnit) CauseFear() int {
    fear := 0

    if unit.HasAbility(data.AbilityMagicImmunity) || unit.HasAbility(data.AbilityDeathImmunity) || unit.HasAbility(data.AbilityCharmed) {
        return 0
    }

    if unit.HasEnchantment(data.UnitEnchantmentRighteousness) {
        return 0
    }

    resistance := GetResistanceFor(unit, data.DeathMagic)

    for range unit.Figures() {
        if rand.N(10) + 1 > resistance {
            fear += 1
        }
    }

    return fear
}

func (unit *ArmyUnit) ToDefend(modifiers DamageModifiers) int {
    modifier := 0

    if unit.Model.hasPrayer(unit.Team) {
        modifier += 10
    }

    if modifiers.EldritchWeapon {
        modifier -= 10
    }

    return unit.Unit.GetToDefend() + modifier
}

// number of alive figures in this unit
func (unit *ArmyUnit) Figures() int {

    // health per figure = max health / figures
    // figures = health / health per figure

    health_per_figure := float64(unit.GetMaxHealth()) / float64(unit.GetCount())
    return int(math.Ceil(float64(unit.GetHealth()) / health_per_figure))
}

// lame to need another function just for visible figures
func (unit *ArmyUnit) VisibleFigures() int {
    health_per_figure := float64(unit.GetMaxHealth()) / float64(unit.GetVisibleCount())
    return int(math.Ceil(float64(unit.GetHealth()) / health_per_figure))
}

type Army struct {
    Player ArmyPlayer
    ManaPool int
    Range fraction.Fraction
    // when counter magic is cast, this field tracks how much 'counter magic' strength is available to dispel
    CounterMagic int
    units []*ArmyUnit
    KilledUnits []*ArmyUnit
    RegeneratedUnits []*ArmyUnit
    Auto bool
    Fled bool
    Casted bool
    RecalledUnits []*ArmyUnit
    Id uint64

    Enchantments []data.CombatEnchantment
    Cleanups []func()
}

func (army *Army) AddEnchantment(enchantment data.CombatEnchantment) bool {
    for _, check := range army.Enchantments {
        if check == enchantment {
            return false
        }
    }
    army.Enchantments = append(army.Enchantments, enchantment)
    return true
}

func (army *Army) HasEnchantment(enchantment data.CombatEnchantment) bool {
    return slices.ContainsFunc(army.Enchantments, func(check data.CombatEnchantment) bool {
        return check == enchantment
    })
}

func (army *Army) RemoveEnchantment(enchamtent data.CombatEnchantment) {
    army.Enchantments = slices.DeleteFunc(army.Enchantments, func(check data.CombatEnchantment) bool {
        return check == enchamtent
    })
}

// remove mutations done to the underlying stack units
func (army *Army) Cleanup() {
    for _, cleanup := range army.Cleanups {
        cleanup()
    }
}

func (army *Army) GetUnits() []*ArmyUnit {
    return army.units
}

// a number that mostly represents the strength of this army
func (army *Army) GetPower() int {
    power := 0

    for _, unit := range army.units {
        power += unit.GetPower()
    }

    return power
}

func (army *Army) IsAI() bool {
    return army.Auto || army.Player.IsAI()
}

/* must call LayoutUnits() some time after invoking AddUnit() to ensure
 * the units are laid out correctly
 */
func (army *Army) AddUnit(unit units.StackUnit) *ArmyUnit {
    armyUnit := &ArmyUnit{
        Unit: unit,
        Facing: units.FacingDownRight,
        // Health: unit.GetMaxHealth(),
    }
    // Warning: it is imperative that unit.SetEnchantmentProvider(nil) is called when combat ends
    unit.SetEnchantmentProvider(armyUnit)
    army.Cleanups = append(army.Cleanups, func(){
        unit.SetEnchantmentProvider(nil)
    })
    army.AddArmyUnit(armyUnit)
    return armyUnit
}

func (army *Army) AddArmyUnit(unit *ArmyUnit){
    army.units = append(army.units, unit)
}

func StartingLocation(team Team) (int, int) {
    switch team {
        case TeamDefender: return TownCenterX, 11
        case TeamAttacker: return TownCenterX, 17
    }

    return 0, 0
}

type LegalLocation interface {
    IsLegalLocation(x int, y int) bool
    MaxWidth() int
    MaxHeight() int
}

func (army *Army) LayoutUnits(team Team, legalLocation LegalLocation){
    x, y := StartingLocation(team)
    x -= 1
    rowDirection := -1

    facing := units.FacingDownRight

    if team == TeamAttacker {
        rowDirection = 1
        facing = units.FacingUpLeft
    }

    // cx := x
    cy := y

    columns := int(math.Round(math.Log(float64(len(army.units))) * 2))
    if columns < 4 {
        columns = 4
    }

    row := 0
    offsetX := 0

    mapWidth := legalLocation.MaxWidth()
    mapHeight := legalLocation.MaxHeight()
    if mapWidth < 1 {
        mapWidth = 1
    }
    if mapHeight < 1 {
        mapHeight = 1
    }

    occupied := make(map[image.Point]bool)

    for _, unit := range army.units {
        accept := false
        for !accept {
            newX := x + offsetX
            newY := cy

            if !occupied[image.Pt(newX, newY)] && legalLocation.IsLegalLocation(newX, newY) {
                unit.X = newX
                unit.Y = newY
                unit.Facing = facing
                occupied[image.Pt(newX, newY)] = true
                accept = true
            }

            offsetX = -offsetX
            if offsetX >= 0 {
                offsetX += 1
            }

            row += 1
            if row >= columns {
                row = 0
                offsetX = 0
                cy += rowDirection
            }

            // Off-map tiles are illegal. Without a fallback the search walks
            // Y to 30+ forever (or used to place there, then AI indexed Tiles[30]).
            if !accept && (cy < 0 || cy >= mapHeight) {
                found := false
                for ty := 0; ty < mapHeight && !found; ty++ {
                    for tx := range mapWidth {
                        if occupied[image.Pt(tx, ty)] {
                            continue
                        }
                        if legalLocation.IsLegalLocation(tx, ty) {
                            unit.X = tx
                            unit.Y = ty
                            unit.Facing = facing
                            occupied[image.Pt(tx, ty)] = true
                            found = true
                            accept = true
                            break
                        }
                    }
                }
                if !found {
                    unit.X = max(0, min(x, mapWidth-1))
                    unit.Y = max(0, min(y, mapHeight-1))
                    unit.Facing = facing
                    accept = true
                }
            }
        }
    }
}

func (army *Army) GetKilledUnitById(id uint64) *ArmyUnit {
    for _, unit := range army.KilledUnits {
        if unit.Id == id {
            return unit
        }
    }

    return nil
}

func (army *Army) RaiseDeadUnit(unit *ArmyUnit, x int, y int){
    unit.RaiseFromDead()
    unit.X = x
    unit.Y = y
    army.units = append(army.units, unit)
    army.KilledUnits = slices.DeleteFunc(army.KilledUnits, func(check *ArmyUnit) bool {
        return check == unit
    })
}

func (army *Army) KillUnit(kill *ArmyUnit){
    // units that died due to irreversable damage are gone forever
    if kill.DeathReason() != DamageIrreversable {
        army.KilledUnits = append(army.KilledUnits, kill)
    }
    army.RemoveUnit(kill)
}

func (army *Army) RemoveUnit(remove *ArmyUnit){
    army.units = slices.DeleteFunc(army.units, func(check *ArmyUnit) bool {
        return check == remove
    })
}

// a special kind of unit
type MagicVortex struct {
    Animation *util.Animation
    Moved bool
    Moving bool
    Team Team
    X int
    Y int
    Id uint64

    MoveX float64
    MoveY float64
    Selected bool
}

type ProjectileEffect func(*ArmyUnit)

type Projectile struct {
    Target *ArmyUnit
    Animation *util.Animation
    Explode *util.Animation
    Effect ProjectileEffect
    X float64
    Y float64
    Speed float64
    Angle float64
    TargetX float64
    TargetY float64
    Exploding bool
}

type CombatLogEvent struct {
    Turn int
    Text string
    AbsoluteTime time.Time
}

type CombatModel struct {
    SelectedUnit *ArmyUnit
    DefendingArmy *Army
    AttackingArmy *Army
    Tiles [][]Tile
    // when the user hovers over a unit, that unit should be shown in a little info box at the upper right
    HighlightedUnit *ArmyUnit
    MagicVortexes []*MagicVortex
    Projectiles []*Projectile
    Plane data.Plane
    Zone ZoneType
    // the type of magic that is influencing this combat because the combat takes place near a magic node
    Influence data.MagicType

    // units that became undead once combat ends
    UndeadUnits []*ArmyUnit

    Events chan CombatEvent

    TurnAttacker int
    TurnDefender int

    Cleanups []func()

    FinishState CombatState

    // track how many units were killed on each side, so experience
    // can be given out after combat ends
    DefeatedDefenders int
    DefeatedAttackers int

    // track how many units were killed when fleeing, so the number
    // can be reported after combands ends
    DiedWhileFleeing int

    Turn Team
    CurrentTurn int

    Log []CombatLogEvent
    Observer CombatObservers

    // cached location of city wall gate
    CityWallGate image.Point

    // incremented for each unit that is inside the town area (when fighting in a town)
    CollateralDamage int

    // enchantments applied to the battle usually by a town enchantment (heavenly light or cloud of darkness)
    // these enchantments cannot be removed by Dispel, but can be removed by Disenchant Area/True
    GlobalEnchantments []data.CombatEnchantment

    // cache of all spells so projectile effects that need spell data (like Dispel Magic) can access it
    AllSpells spellbook.Spells

    Remote *Remote
    // a count of the number of projectiles waiting to be resolved
    RemoteProjectiles int

    // can be negative, meaning waiting for a sync to occur, or can be positive which means a sync already has been sent
    // and the local client is waiting to hit the sync point
    Synchronization int

    LastUnitId uint64
    LastMagicVortexId uint64

    // if this is 0 then it is treated as 25, otherwise
    // whatever this is set to is the chance that cracks call will fire
    CracksCallChance int
}

// note: the caller is required to invoke remote.RunReceiveLoop() in order to receive remote events
func MakeCombatModel(allSpells spellbook.Spells, defendingArmy *Army, attackingArmy *Army, landscape CombatLandscape, plane data.Plane, zone ZoneType, influence data.MagicType, overworldX int, overworldY int, events chan CombatEvent, remote *Remote) *CombatModel {
    model := &CombatModel{
        Turn: TeamDefender,
        Plane: plane,
        SelectedUnit: nil,
        Tiles: makeTiles(30, 30, landscape, plane, zone),
        TurnAttacker: 0,
        TurnDefender: 0,
        AttackingArmy: attackingArmy,
        DefendingArmy: defendingArmy,
        CurrentTurn: 0,
        Events: events,
        Zone: zone,
        Influence: influence,
        Remote: remote,
    }

    model.AttackingArmy.LayoutUnits(TeamAttacker, model)
    model.DefendingArmy.LayoutUnits(TeamDefender, model)

    model.Initialize(allSpells, overworldX, overworldY)

    model.NextTurn()
    model.SelectedUnit = model.ChooseNextUnit(TeamDefender)

    return model
}

type TilePoint struct {
    Tile *Tile
    X int
    Y int
}

func (model *CombatModel) WallTiles() []TilePoint {
    var out []TilePoint
    for dx := -4; dx <= 4; dx++ {
        for dy := -4; dy <= 4; dy++ {
            x := TownCenterX + dx
            y := TownCenterY + dy

            if model.IsInsideMap(x, y) {
                tile := &model.Tiles[y][x]
                if tile.HasAnyWall() {
                    out = append(out, TilePoint{
                        Tile: tile,
                        X: x,
                        Y: y,
                    })
                }
            }
        }
    }

    return out
}

func (model *CombatModel) IsLegalLocation(x int, y int) bool {
    if !model.IsInsideMap(x, y) {
        return false
    }

    if model.ContainsWallTower(x, y) {
        return false
    }

    if model.Zone.City != nil {
        if x == TownCenterX && y == TownCenterY {
            return false
        }
    }

    return true
}

// do N rolls (n=strength) where each roll has 'chance' success. return number of successful rolls
func ComputeRoll(strength int, chance int) int {
    out := 0

    for range strength {
        if rand.N(100) < chance {
            out += 1
        }
    }

    return out
}

// Blur discards each point of raw enemy attack damage with a separate 10% roll,
// before the defender's damage reductions and defense rolls. Spells and special
// damage (such as Immolation or Doom Gaze) do not use this attack-only step.
func (model *CombatModel) applyBlur(attacker, defender *ArmyUnit, damage int, roll func(strength, chance int) int) int {
    if damage > 0 && attacker.Team != defender.Team && !defender.IsAsleep() &&
        model.IsEnchantmentActive(data.CombatEnchantmentBlur, defender.Team) {
        return roll(damage, 90)
    }
    return damage
}

// distance -> cost multiplier:
// 0 -> 0.5
// <=5 -> 1
// <=10 -> 1.5
// <=15 -> 2
// <=20 -> 2.5
// >20 or other plane -> 3.0
func computeRangeToFortress(plane data.Plane, x int, y int, player ArmyPlayer) fraction.Fraction {
    // channeler menas the maximum range is 1.0
    minRange := fraction.FromInt(3)
    if player.GetWizard().RetortEnabled(data.RetortChanneler) {
        minRange = fraction.FromInt(1)
    }

    fortressCity := player.FindFortressCity()
    if fortressCity == nil || fortressCity.Plane != plane {
        return fraction.FromInt(3).Min(minRange)
    }

    distance := fortressCity.TileDistance(x, y)
    switch {
        case distance == 0: return fraction.Make(1, 2)
        case distance <= 5: return fraction.FromInt(1)
        case distance <= 10: return fraction.Make(3, 2).Min(minRange)
        case distance <= 15: return fraction.Make(2, 1).Min(minRange)
        case distance <= 20: return fraction.Make(5, 2).Min(minRange)
        default: return fraction.Make(3, 1).Min(minRange)
    }
}

func (model *CombatModel) IsInsideMap(x int, y int) bool {
    return x >= 0 && y >= 0 && y < model.MaxHeight() && x < model.MaxWidth()
}

func (model *CombatModel) MaxWidth() int {
    if len(model.Tiles) == 0 {
        return 0
    }
    return len(model.Tiles[0])
}

func (model *CombatModel) MaxHeight() int {
    return len(model.Tiles)
}

func (model *CombatModel) GetTile(x int, y int) *Tile {
    if !model.IsInsideMap(x, y) {
        return nil
    }
    return &model.Tiles[y][x]
}

func (model *CombatModel) setTileUnit(x int, y int, unit *ArmyUnit) {
    if tile := model.GetTile(x, y); tile != nil {
        tile.Unit = unit
    }
}

func (model *CombatModel) Initialize(allSpells spellbook.Spells, overworldX int, overworldY int) {
    model.AllSpells = allSpells
    model.AttackingArmy.ManaPool = min(model.AttackingArmy.Player.GetMana(), model.AttackingArmy.Player.ComputeCastingSkill())
    model.DefendingArmy.ManaPool = min(model.DefendingArmy.Player.GetMana(), model.DefendingArmy.Player.ComputeCastingSkill())

    model.AttackingArmy.Id = 0
    model.DefendingArmy.Id = 1

    model.DefendingArmy.Range = computeRangeToFortress(model.Plane, overworldX, overworldY, model.DefendingArmy.Player)
    model.AttackingArmy.Range = computeRangeToFortress(model.Plane, overworldX, overworldY, model.AttackingArmy.Player)

    for _, unit := range model.DefendingArmy.units {
        unit.Id = model.NextUnitId()
        unit.Model = model
        unit.Team = TeamDefender
        unit.RangedAttacks = unit.Unit.GetRangedAttacks()
        unit.InitializeSpells(allSpells, model.DefendingArmy.Player, model.Zone.City != nil)
        model.setTileUnit(unit.X, unit.Y, unit)
    }

    for _, unit := range model.AttackingArmy.units {
        unit.Id = model.NextUnitId()
        unit.Model = model
        unit.Team = TeamAttacker
        unit.RangedAttacks = unit.Unit.GetRangedAttacks()
        unit.InitializeSpells(allSpells, model.AttackingArmy.Player, false)
        model.setTileUnit(unit.X, unit.Y, unit)
    }

    /*
    if model.Remote != nil {
        // FIXME: pass in quit context from combat screen
        go model.Remote.RunReceiveLoop(context.Background())
    }
    */
}

func (model *CombatModel) withinMeleeRange(attacker *ArmyUnit, defender *ArmyUnit) bool {
    xDiff := math.Abs(float64(attacker.X - defender.X))
    yDiff := math.Abs(float64(attacker.Y - defender.Y))

    return xDiff <= 1 && yDiff <= 1
}

func (model *CombatModel) withinArrowRange(attacker *ArmyUnit, defender *ArmyUnit) bool {
    /*
    xDiff := math.Abs(float64(attacker.X - defender.X))
    yDiff := math.Abs(float64(attacker.Y - defender.Y))

    return xDiff <= 1 && yDiff <= 1
    */
    // FIXME: what is the actual range distance?
    return true
}


func computeMoves(x1 int, y1 int, x2 int, y2 int) fraction.Fraction {
    movesNeeded := fraction.Fraction{}

    for x1 != x2 || y1 != y2 {
        // movesNeeded += 1

        xDiff := int(math.Abs(float64(x1 - x2)))
        yDiff := int(math.Abs(float64(y1 - y2)))

        // move diagonally
        if xDiff > 0 && yDiff > 0 {
            movesNeeded = movesNeeded.Add(fraction.Make(3, 2))
        } else {
            movesNeeded = movesNeeded.Add(fraction.FromInt(1))
        }

        // a move can be made in any of the 8 available directions
        if x1 < x2 {
            x1 += 1
        }
        if x1 > x2 {
            x1 -= 1
        }
        if y1 < y2 {
            y1 += 1
        }
        if y1 > y2 {
            y1 -= 1
        }
    }

    return movesNeeded
}

/* choose a unit from the given team such that
 * the unit's LastTurn is less than the current turn
 */
func (model *CombatModel) ChooseNextUnit(team Team) *ArmyUnit {

    switch team {
        case TeamAttacker:
            for range model.AttackingArmy.units {
                unit := model.AttackingArmy.units[model.TurnAttacker % len(model.AttackingArmy.units)]
                model.TurnAttacker = (model.TurnAttacker + 1) % len(model.AttackingArmy.units)

                if unit.IsAsleep() || unit.ConfusionAction == ConfusionActionDoNothing {
                    unit.LastTurn = model.CurrentTurn
                }

                if unit.LastTurn < model.CurrentTurn {

                    // spend a turn to remove the web
                    if unit.IsWebbed() {
                        unit.ProcessWeb()
                        unit.LastTurn = model.CurrentTurn
                        continue
                    }

                    if unit.MovesLeft.IsZero() {
                        continue
                    }

                    unit.Paths = make(map[image.Point]pathfinding.Path)
                    return unit
                }
            }
            return nil
        case TeamDefender:
            for range model.DefendingArmy.units {
                unit := model.DefendingArmy.units[model.TurnDefender % len(model.DefendingArmy.units)]
                model.TurnDefender = (model.TurnDefender + 1) % len(model.DefendingArmy.units)

                if unit.IsAsleep() || unit.ConfusionAction == ConfusionActionDoNothing {
                    unit.LastTurn = model.CurrentTurn
                }

                if unit.LastTurn < model.CurrentTurn {
                    if unit.IsWebbed() {
                        unit.ProcessWeb()
                        unit.LastTurn = model.CurrentTurn
                        continue
                    }

                    if unit.MovesLeft.IsZero() {
                        continue
                    }

                    unit.Paths = make(map[image.Point]pathfinding.Path)
                    return unit
                }
            }
            return nil
    }

    return nil
}

func (model *CombatModel) applyManaLeakToUnit(unit *ArmyUnit) {
    // Use the unit's original mana capacity, not the amount it has left. A
    // drained caster does not become an ammunition-based attacker.
    if unit.Unit.GetCastingSkill() > 0 {
        unit.CastingSkill = max(0, unit.CastingSkill - 5)
        model.RemoteUnitCastSkill(unit, -5)
    } else if unit.GetRangedAttackDamageType() == units.DamageRangedMagical && unit.RangedAttacks > 0 {
        unit.SetRangedAttacks(unit.RangedAttacks - 1)
        model.RemoteSetRangedAttacks(unit, unit.RangedAttacks)
    }
}

func (model *CombatModel) NextTurn() {
    model.CurrentTurn += 1

    model.DefendingArmy.Casted = false
    model.AttackingArmy.Casted = false

    defenderLeakMana := false

    for _, vortex := range model.MagicVortexes {
        vortex.Moved = false
    }

    if model.IsEnchantmentActive(data.CombatEnchantmentManaLeak, TeamAttacker) {
        model.DefendingArmy.ManaPool = max(0, model.DefendingArmy.ManaPool - 5)
        model.DefendingArmy.Player.UseMana(5)
        defenderLeakMana = true
    }

    defenderTerror := model.IsEnchantmentActive(data.CombatEnchantmentTerror, TeamAttacker)
    defenderWrack := model.IsEnchantmentActive(data.CombatEnchantmentWrack, TeamAttacker)

    /* reset movement */
    for _, unit := range slices.Clone(model.DefendingArmy.units) {
        unit.ResetTurnData(model)

        if model.IsServer() {

            if defenderLeakMana {
                model.applyManaLeakToUnit(unit)
            }

            if defenderTerror {
                if rand.N(10) + 1 > unit.GetResistance() + 1 {
                    unit.MovesLeft = fraction.Zero()
                    model.RemoteUnitMovesLeft(unit, fraction.Zero())
                }
            }

            if unit.HasAbility(data.AbilityRegeneration) {
                unit.Heal(1)
                model.RemoteHeal(unit, 1)
            }

            if defenderWrack {
                damage := 0
                for range unit.Figures() {
                    if rand.N(10) + 1 > unit.GetResistance() + 1 {
                        damage += 1
                    }
                }
                unit.TakeDamage(damage, DamageNormal)
                model.RemoteDamage(unit, DamageNormal, damage)
                if unit.GetHealth() <= 0 {
                    model.KillUnit(unit)
                }
            }
        }
    }

    attackerLeakMana := false

    if model.IsEnchantmentActive(data.CombatEnchantmentManaLeak, TeamDefender) {
        model.AttackingArmy.ManaPool = max(0, model.AttackingArmy.ManaPool - 5)
        model.AttackingArmy.Player.UseMana(5)
        attackerLeakMana = true
    }

    attackerTerror := model.IsEnchantmentActive(data.CombatEnchantmentTerror, TeamDefender)
    attackerWrack := model.IsEnchantmentActive(data.CombatEnchantmentWrack, TeamDefender)

    for _, unit := range slices.Clone(model.AttackingArmy.units) {
        // increase collateral damage to the town for each unit that is within the town area
        if model.InsideTown(unit.X, unit.Y) {
            model.CollateralDamage += 1
        }

        unit.ResetTurnData(model)

        if model.IsServer() {

            if attackerLeakMana {
                model.applyManaLeakToUnit(unit)
            }

            if attackerTerror {
                if rand.N(10) + 1 > unit.GetResistance() + 1 {
                    unit.MovesLeft = fraction.Zero()
                    model.RemoteUnitMovesLeft(unit, fraction.Zero())
                }
            }

            if unit.HasAbility(data.AbilityRegeneration) {
                unit.Heal(1)
                model.RemoteHeal(unit, 1)
            }

            if attackerWrack {
                damage := 0
                for range unit.Figures() {
                    if rand.N(10) + 1 > unit.GetResistance() + 1 {
                        damage += 1
                    }
                }
                unit.TakeDamage(damage, DamageNormal)
                model.RemoteDamage(unit, DamageNormal, damage)
                if unit.GetHealth() <= 0 {
                    model.KillUnit(unit)
                }
            }
        }
    }
}

func (model *CombatModel) IsTeamAlive(team Team) bool {
    switch team {
        case TeamDefender: return len(model.DefendingArmy.units) > 0
        case TeamAttacker: return len(model.AttackingArmy.units) > 0
    }

    return false
}

// one side finished its turn
func (model *CombatModel) FinishTurn(team Team) {
    if model.IsTeamAlive(team) && model.IsEnchantmentActive(data.CombatEnchantmentCallLightning, team) {
        switch {
            case team == TeamDefender && model.IsServer(): model.doCallLightning(model.AttackingArmy)
            case team == TeamAttacker && model.IsServer(): model.doCallLightning(model.DefendingArmy)
        }
    }
}

func (model *CombatModel) doCallLightning(army *Army) {
    /* not sure about this
    units := slices.DeleteFunc(slices.Clone(army.Units), func (unit *ArmyUnit) bool {
        // even though call lightning is a nature enchantment, the lightning bolts themselves are chaos in nature
        return unit.IsMagicImmune(data.ChaosMagic)
    })
    */

    if len(army.units) == 0 {
        return
    }

    count := rand.N(3) + 3

    for range count {
        choice := rand.N(len(army.units))

        model.Events <- &CombatEventCreateLightningBolt{
            Target: army.units[choice],
            Strength: 8,
        }

        model.RemoteCreateLightningBolt(army.units[choice])
    }
}

func (model *CombatModel) computePath(unit *ArmyUnit, targetX, targetY int, singleTurn bool) (pathfinding.Path, bool) {
    canTraverseWall, isFlying := unit.CanTraverseWall(), unit.IsFlying()
    mudSlows := !unit.ignoresMud()
    mudCost := 0.0
    if mudSlows && !singleTurn {
        // For multi-turn AI routes, estimate entering mud as using a whole turn.
        mudCost = unit.GetMovementSpeed().ToFloat()
    }

    vortexTiles := make(map[image.Point]bool)
    for _, vortex := range model.MagicVortexes {
        vortexTiles[image.Pt(vortex.X, vortex.Y)] = true
    }

    tileEmpty := func (x int, y int) bool {
        _, isVortex := vortexTiles[image.Pt(x, y)]
        return model.GetUnit(x, y) == nil && !isVortex
    }

    tileCost := func (x1, y1, x2, y2 int) float64 {
        tile := model.GetTile(x2, y2)
        if tile == nil || !tileEmpty(x2, y2) {
            return pathfinding.Infinity
        }

        cost := pathCost(image.Pt(x1, y1), image.Pt(x2, y2)).ToFloat()
        if tile.Mud && mudSlows {
            if singleTurn && (x2 != targetX || y2 != targetY) {
                return pathfinding.Infinity
            }
            cost = max(cost, mudCost)
        }
        return cost
    }

    neighbors := func(cx int, cy int) []image.Point {
        // var out []image.Point
        out := make([]image.Point, 0, 8)
        for dx := -1; dx <= 1; dx++ {
            for dy := -1; dy <= 1; dy++ {
                if dx == 0 && dy == 0 {
                    continue
                }

                x := cx + dx
                y := cy + dy

                if x >= 0 && y >= 0 && y < len(model.Tiles) && x < len(model.Tiles[y]) {

                    canMove := tileEmpty(x, y)

                    // towers are impassable to all units
                    if canMove && model.ContainsWallTower(x, y) {
                        canMove = false
                    }

                    // if the unit is not flying, then it can't move through a cloud tile
                    if canMove && !isFlying && model.IsCloudTile(x, y) != model.IsCloudTile(cx, cy) {
                        canMove = false
                    }

                    // can't move through a city wall
                    if canMove && !canTraverseWall && model.InsideCityWall(cx, cy) != model.InsideCityWall(x, y) && (model.ContainsWall(x, y) || model.ContainsWall(cx, cy)) {
                        // FIXME: handle destroyed walls here
                        if !model.IsCityWallGate(x, y) && !model.IsCityWallGate(cx, cy) {
                            canMove = false
                        }
                    }

                    // ignore non-empty tiles entirely
                    if canMove {
                        out = append(out, image.Pt(x, y))
                    }
                }
            }
        }
        return out
    }

    return pathfinding.FindPath(image.Pt(unit.X, unit.Y), image.Pt(targetX, targetY), 50, tileCost, neighbors, pathfinding.PointEqual)
}

/* return a valid path that the given unit can take to reach tile position x, y
 * this caches the path such that the next call to FindPath() will return the same path without computing it
 */
func (model *CombatModel) FindPath(unit *ArmyUnit, x int, y int, infiniteMovement bool) (pathfinding.Path, bool) {
    if infiniteMovement {
        return model.computePath(unit, x, y, false)
    }

    end := image.Pt(x, y)
    path, ok := unit.Paths[end]
    if ok {
        canMove := unit.CanFollowPath(path, infiniteMovement)
        if !canMove {
            return nil, false
        }

        return path, len(path) > 0
    }

    path, ok = model.computePath(unit, x, y, true)
    if !ok {
        unit.Paths[end] = nil
        // log.Printf("No such path from %v,%v -> %v,%v", unit.X, unit.Y, x, y)
        return nil, false
    }

    canMove := unit.CanFollowPath(path, infiniteMovement)

    unit.Paths[end] = path

    /*
    if canMove {
        unit.Paths[end] = path
    } else {
        unit.Paths[end] = nil
    }
    */

    if !canMove {
        return nil, false
    }

    return path, canMove
}

func (model *CombatModel) GetUnit(x int, y int) *ArmyUnit {
    tile := model.GetTile(x, y)
    if tile == nil {
        return nil
    }
    return tile.Unit
}

func (model *CombatModel) ContainsMagicVortex(x int, y int) bool {
    for _, vortex := range model.MagicVortexes {
        if vortex.X == x && vortex.Y == y {
            return true
        }
    }

    return false
}

func (model *CombatModel) CanMoveTo(unit *ArmyUnit, x int, y int, infiniteMovement bool) bool {

    if unit.CanTeleport() {
        return distance(float64(unit.X), float64(unit.Y), float64(x), float64(y)) <= 10
    }

    _, ok := model.FindPath(unit, x, y, infiniteMovement)
    return ok
}

func (model *CombatModel) GetObserver() CombatObserver {
    return &model.Observer
}

// do a dispel roll on all enchantments owned by the other player
// presumption: disenchantStrength should already have the runemaster bonus applied
func (model *CombatModel) DoDisenchantArea(allSpells spellbook.Spells, caster ArmyPlayer, disenchantStrength int) {
    targetArmy := model.GetOppositeArmyForPlayer(caster)

    // enemy combat enchantments
    var removedEnchantments []data.CombatEnchantment
    for _, enchantment := range targetArmy.Enchantments {
        spell := allSpells.FindByName(enchantment.SpellName())
        cost := spell.Cost(false)
        dispellChance := spellbook.ComputeDispelChance(disenchantStrength, cost, spell.Magic, targetArmy.Player.GetWizard())
        if spellbook.RollDispelChance(dispellChance) {
            removedEnchantments = append(removedEnchantments, enchantment)
        }
    }

    for _, enchantment := range removedEnchantments {
        targetArmy.RemoveEnchantment(enchantment)
        model.RemoteRemoveEnchantmentArmy(targetArmy, enchantment)
    }

    // enemy unit enchantments
    for _, unit := range targetArmy.units {
        if unit.GetHealth() > 0 {
            model.DoDisenchantUnit(allSpells, unit, targetArmy.Player, disenchantStrength)
        }
    }

    // friendly unit curses
    playerArmy := model.GetArmyForPlayer(caster)
    for _, unit := range playerArmy.units {
        if unit.GetHealth() > 0 {
            model.DoDisenchantUnitCurses(allSpells, unit, targetArmy.Player, disenchantStrength)
        }
    }
}

// only removes enchantments (not curses)
func (model *CombatModel) DoDisenchantUnit(allSpells spellbook.Spells, unit *ArmyUnit, owner ArmyPlayer, disenchantStrength int) {
    var removedEnchantments []data.UnitEnchantment

    choices := append(unit.Unit.GetEnchantments(), unit.Enchantments...)

    // if the unit has spell lock then only that spell can be dispelled. once it is dispelled then the
    // other choices become valid targets
    if unit.HasEnchantment(data.UnitEnchantmentSpellLock) {
        choices = []data.UnitEnchantment{data.UnitEnchantmentSpellLock}
    }

    for _, enchantment := range choices {
        spell := allSpells.FindByName(enchantment.SpellName())
        if spell.Invalid() && enchantment == data.UnitEnchantmentInvisibility {
            // The original spelldat.lbx misspells Invisibility.
            spell = allSpells.FindByName("Invisiblity")
        }
        cost := spell.Cost(false)
        // spell lock has a unique cost for the purposes of dispelling
        if enchantment == data.UnitEnchantmentSpellLock {
            cost = 150
        }
        dispellChance := spellbook.ComputeDispelChance(disenchantStrength, cost, spell.Magic, owner.GetWizard())
        if spellbook.RollDispelChance(dispellChance) {
            removedEnchantments = append(removedEnchantments, enchantment)
        }
    }

    for _, enchantment := range removedEnchantments {
        unit.RemoveEnchantment(enchantment)
        model.RemoteRemoveEnchantment(unit, enchantment)
    }
}

func (model *CombatModel) DoDisenchantUnitCurses(allSpells spellbook.Spells, unit *ArmyUnit, owner ArmyPlayer, disenchantStrength int) {
    var removedEnchantments []data.UnitEnchantment
    for _, enchantment := range unit.GetCurses() {
        spell := allSpells.FindByName(enchantment.SpellName())
        cost := spell.Cost(false)
        dispellChance := spellbook.ComputeDispelChance(disenchantStrength, cost, spell.Magic, owner.GetWizard())
        if spellbook.RollDispelChance(dispellChance) {
            removedEnchantments = append(removedEnchantments, enchantment)
        }
    }

    // if the unit had Creature Bind then when it is dispelled the unit should be moved to the other army
    swapArmy := false
    for _, enchantment := range removedEnchantments {
        // these enchantments will basically never be dispelled because if a wizard loses control of a unit and casts
        // disenchant on the unit, then only positive enchantments will be removed, not curses
        if enchantment == data.UnitCurseCreatureBinding || enchantment == data.UnitCursePossession {
            swapArmy = true
        }

        unit.RemoveCurse(enchantment)

        // remove confusion effects
        if enchantment == data.UnitCurseConfusion {
            unit.ConfusionAction = ConfusionActionNone
        }

        model.RemoteRemoveCurse(unit, enchantment)
    }

    if swapArmy {
        model.SwitchTeams(unit)
        model.RemoteSwitchTeams(unit)
    }
}

func (model *CombatModel) IsEnchantmentActive(enchantment data.CombatEnchantment, team Team) bool {
    // global enchantments affect both sides no matter what
    if slices.ContainsFunc(model.GlobalEnchantments, func(check data.CombatEnchantment) bool {
        return enchantment == check
    }) {
        return true
    }

    if team == TeamEither {
        return model.DefendingArmy.HasEnchantment(enchantment) || model.AttackingArmy.HasEnchantment(enchantment)
    }

    if team == TeamDefender {
        return model.DefendingArmy.HasEnchantment(enchantment)
    } else {
        return model.AttackingArmy.HasEnchantment(enchantment)
    }
}

func (model *CombatModel) AddLogEvent(text string) {
    log.Info("%s", text)
    model.Log = append(model.Log, CombatLogEvent{
        Turn: model.CurrentTurn,
        Text: text,
        AbsoluteTime: time.Now(),
    })
}

func (model *CombatModel) AddProjectile(projectile *Projectile){
    if projectile == nil {
        panic("cannot add nil projectile")
    }

    model.Projectiles = append(model.Projectiles, projectile)
}

func (model *CombatModel) AddGlobalEnchantment(enchantment data.CombatEnchantment) {
    model.GlobalEnchantments = append(model.GlobalEnchantments, enchantment)
}

func (model *CombatModel) AddEnchantment(player ArmyPlayer, enchantment data.CombatEnchantment) bool {
    if slices.Contains(model.GlobalEnchantments, enchantment) {
        return false
    }

    if player == model.DefendingArmy.Player {
        return model.DefendingArmy.AddEnchantment(enchantment)
    } else {
        return model.AttackingArmy.AddEnchantment(enchantment)
    }
}

func (model *CombatModel) summonUnit(army *Army, x int, y int, unit units.Unit, facing units.Facing, summoned bool) *ArmyUnit {
    newUnit := model.addNewUnit(army.Player, x, y, unit, facing, summoned)
    // this offset is chosen somewhat arbitrarily. maybe there is a better way to compute it, possibly based on the unit's image size?
    newUnit.SetHeight(-18)
    model.Events <- &CombatEventSummonUnit{
        Unit: newUnit,
    }
    return newUnit
}

func (model *CombatModel) addNewUnit(player ArmyPlayer, x int, y int, unit units.Unit, facing units.Facing, summoned bool) *ArmyUnit {
    newUnit := ArmyUnit{
        Unit: units.MakeOverworldUnitFromUnit(unit, 0, 0, model.Plane, player.GetWizard().Banner, player.MakeExperienceInfo(), player.MakeUnitEnchantmentProvider()),
        Facing: facing,
        Moving: false,
        X: x,
        Y: y,
        MovesLeft: fraction.FromInt(unit.MovementSpeed),
        LastTurn: model.CurrentTurn-1,
        Summoned: summoned,
        Id: model.NextUnitId(),
    }

    newUnit.Model = model
    newUnit.Unit.SetEnchantmentProvider(&newUnit)
    model.Cleanups = append(model.Cleanups, func (){
        newUnit.Unit.SetEnchantmentProvider(nil)
    })

    model.setTileUnit(x, y, &newUnit)

    if player == model.DefendingArmy.Player {
        newUnit.Team = TeamDefender
        model.DefendingArmy.units = append(model.DefendingArmy.units, &newUnit)
    } else {
        newUnit.Team = TeamAttacker
        model.AttackingArmy.units = append(model.AttackingArmy.units, &newUnit)
    }

    return &newUnit
}

func (model *CombatModel) GetKilledUnitById(id uint64) *ArmyUnit {
    unit := model.DefendingArmy.GetKilledUnitById(id)
    if unit != nil {
        return unit
    }

    return model.AttackingArmy.GetKilledUnitById(id)
}

func (model *CombatModel) GetArmyById(id uint64) *Army {
    if model.DefendingArmy.Id == id {
        return model.DefendingArmy
    }

    if model.AttackingArmy.Id == id {
        return model.AttackingArmy
    }

    return nil
}

func (model *CombatModel) GetUnitById(id uint64) *ArmyUnit {
    for _, unit := range model.DefendingArmy.units {
        if unit.Id == id {
            return unit
        }
    }

    for _, unit := range model.AttackingArmy.units {
        if unit.Id == id {
            return unit
        }
    }

    // FIXME: check killed units?

    return nil
}

func (model *CombatModel) NextMagicVortexId() uint64 {
    value := model.LastMagicVortexId
    model.LastMagicVortexId += 1
    return value
}

func (model *CombatModel) NextUnitId() uint64 {
    value := model.LastUnitId
    model.LastUnitId += 1
    return value
}

/* makes a 5x5 square of tiles have mud on them
 */
func (model *CombatModel) CreateEarthToMud(centerX int, centerY int){
    for x := centerX - 2; x <= centerX + 2; x++ {
        for y := centerY - 2; y <= centerY + 2; y++ {
            if tile := model.GetTile(x, y); tile != nil {
                tile.Mud = true
            }
        }
    }

    for _, army := range []*Army{model.AttackingArmy, model.DefendingArmy} {
        if army != nil {
            for _, unit := range army.units {
                clear(unit.Paths)
            }
        }
    }
}

type MapSide int
const (
    MapSideAttacker MapSide = iota
    MapSideDefender
    MapSideMiddle
)

func (model *CombatModel) GetSideForPlayer(player ArmyPlayer) MapSide {
    if player == model.DefendingArmy.Player {
        return MapSideDefender
    }

    return MapSideAttacker
}

// returns true if the given coordinates are on the given side
func (model *CombatModel) IsOnSide(x int, y int, side MapSide) bool {
    // FIXME: verify these coordinates
    switch side {
        case MapSideAttacker: return y >= 15
        case MapSideDefender: return y <= 12
    }

    return true
}

// Summons need a clear tile, even when the unit could move through the obstruction.
func (model *CombatModel) canPlaceSummonedUnit(x int, y int) bool {
    if !model.IsLegalLocation(x, y) {
        return false
    }

    tile := &model.Tiles[y][x]
    if tile.Unit != nil || model.ContainsWall(x, y) || model.ContainsMagicVortex(x, y) {
        return false
    }
    if (tile.Fire != nil && !tile.Fire.IsEmpty()) || (tile.Darkness != nil && !tile.Darkness.IsEmpty()) {
        return false
    }

    return true
}

func (model *CombatModel) FindEmptyTile(side MapSide) (int, int, error) {
    if model.MaxWidth() == 0 {
        return -1, -1, fmt.Errorf("unable to find a free tile")
    }

    middleX := model.MaxWidth() / 2
    middleY := model.MaxHeight() / 2

    switch side {
        case MapSideMiddle: // already set
        case MapSideAttacker:
            middleX = TownCenterX - 2
            middleY = 17
        case MapSideDefender:
            middleX = TownCenterX - 2
            middleY = 10
    }

    distance := 3
    for range 100 {
        x := middleX + rand.N(distance) - distance/2
        y := middleY + rand.N(distance) - distance/2

        if model.canPlaceSummonedUnit(x, y) {
            return x, y, nil
        }

        distance += 1
        if distance > len(model.Tiles) * 2 {
            distance = len(model.Tiles) * 2
        }
    }

    // A crowded battlefield can still have a legal tile that the random search missed.
    for y := range model.Tiles {
        for x := range model.Tiles[y] {
            if model.canPlaceSummonedUnit(x, y) {
                return x, y, nil
            }
        }
    }
    return -1, -1, fmt.Errorf("unable to find a free tile")
}

func (model *CombatModel) DoneTurn() {
    model.SelectedUnit.LastTurn = model.CurrentTurn
    model.NextUnit()
}

func (model *CombatModel) NextUnit() {

    var nextChoice *ArmyUnit
    for range 2 {
        // find a unit on the same team
        nextChoice = model.ChooseNextUnit(model.Turn)
        if nextChoice == nil {
            model.FinishTurn(model.Turn)
            // if there are no available units then the team must be out of moves, so try the next team
            model.Turn = oppositeTeam(model.Turn)
            nextChoice = model.ChooseNextUnit(model.Turn)

            if nextChoice == nil {
                // if the other team still has nothing available then the entire turn has finished
                // so go to the next turn and try again
                model.NextTurn()
                model.SelectedUnit = nil
            }
        }

        // found something so break the loop
        if nextChoice != nil {
            break
        }
    }

    model.SelectedUnit = nextChoice
}

// return true if x,y is within the bounds of the enclosed wall of fire space
func (model *CombatModel) InsideWallOfFire(x int, y int) bool {
    if x < 0 || y < 0 || y >= len(model.Tiles) || x >= len(model.Tiles[0]) {
        return false
    }

    return model.Tiles[y][x].InsideFire
}

func (model *CombatModel) InsideWallOfDarkness(x int, y int) bool {
    if x < 0 || y < 0 || y >= len(model.Tiles) || x >= len(model.Tiles[0]) {
        return false
    }

    return model.Tiles[y][x].InsideDarkness
}

func (model *CombatModel) InsideTown(x int, y int) bool {
    if x < 0 || y < 0 || y >= len(model.Tiles) || x >= len(model.Tiles[0]) {
        return false
    }

    return model.Tiles[y][x].InsideTown
}

func (model *CombatModel) InsideCityWall(x int, y int) bool {
    if x < 0 || y < 0 || y >= len(model.Tiles) || x >= len(model.Tiles[0]) {
        return false
    }

    return model.Tiles[y][x].InsideWall
}

func (model *CombatModel) ContainsWall(x int, y int) bool {
    if x < 0 || y < 0 || y >= len(model.Tiles) || x >= len(model.Tiles[0]) {
        return false
    }

    tile := &model.Tiles[y][x]
    if tile.Wall != nil && !tile.WallDestroyed && tile.Wall.Size() > 0 {
        return true
    }

    return false
}

// a wall tower is a wall with two sides
func (model *CombatModel) ContainsWallTower(x int, y int) bool {
    if x < 0 || y < 0 || y >= len(model.Tiles) || x >= len(model.Tiles[0]) {
        return false
    }

    tile := &model.Tiles[y][x]

    if tile.Wall != nil && !tile.WallDestroyed && tile.Wall.Size() == 2 {
        return true
    }

    return false
}

func (model *CombatModel) IsCityWallGate(x int, y int) bool {
    if x < 0 || y < 0 || y >= len(model.Tiles) || x >= len(model.Tiles[0]) {
        return false
    }

    tile := &model.Tiles[y][x]

    if tile.Wall != nil && !tile.WallDestroyed && tile.Wall.Contains(WallKindGate) {
        return true
    }

    return false
}

func (model *CombatModel) GetCityGateCoordinates() (int, int) {

    if !model.CityWallGate.Eq(image.Point{}) {
        return model.CityWallGate.X, model.CityWallGate.Y
    }

    for y := 0; y < len(model.Tiles); y++ {
        for x := 0; x < len(model.Tiles[y]); x++ {
            if model.IsCityWallGate(x, y) {
                model.CityWallGate = image.Pt(x, y)
                return x, y
            }
        }
    }

    return -1, -1
}

func (model *CombatModel) InsideAnyWall(x int, y int) bool {
    return model.InsideWallOfFire(x, y) || model.InsideWallOfDarkness(x, y) || model.InsideCityWall(x, y)
}

func (model *CombatModel) IsCloudTile(x int, y int) bool {
    if x < 0 || y < 0 || y >= len(model.Tiles) || x >= len(model.Tiles[0]) {
        return false
    }

    return model.Tiles[y][x].Flying
}

func distance(x1 float64, y1 float64, x2 float64, y2 float64) float64 {
    xDiff := x2 - x1
    yDiff := y2 - y1
    return math.Sqrt(xDiff * xDiff + yDiff * yDiff)
}

func (model *CombatModel) UpdateProjectiles(counter uint64, damageIndicators AddDamageIndicators, spellSystem SpellSystem) bool {
    animationSpeed := uint64(5)

    alive := len(model.Projectiles) > 0

    var projectilesOut []*Projectile
    for _, projectile := range model.Projectiles {
        keep := false
        if projectile.Exploding {
            projectile.Exploding = true
            keep = true
            if counter % animationSpeed == 0 && !projectile.Explode.Next() {
                keep = false

                if projectile.Target != nil && projectile.Effect != nil {
                    projectile.Effect(projectile.Target)
                }
            }
        } else {
            previousDistance := distance(projectile.X, projectile.Y, projectile.TargetX, projectile.TargetY)

            projectile.X += math.Cos(projectile.Angle) * projectile.Speed
            projectile.Y += math.Sin(projectile.Angle) * projectile.Speed

            newDistance := distance(projectile.X, projectile.Y, projectile.TargetX, projectile.TargetY)

            // when the distance between the projectile and its target increases then we know the projectile has gone too far,
            // so it should explode
            if newDistance > previousDistance {
                // possibly just set projectile.X/Y to TargetX/Y?
                projectile.Exploding = true
            }

            if counter % animationSpeed == 0 {
                projectile.Animation.Next()
            }
            keep = true
        }

        if keep {
            projectilesOut = append(projectilesOut, projectile)
        }
    }

    model.Projectiles = projectilesOut

    if model.Remote != nil {
        return model.RemoteProjectiles > 0 || alive
    }

    return alive
}

func (model *CombatModel) doBreathAttack(attacker *ArmyUnit, defender *ArmyUnit) ([]func() int , bool) {
    damage := []func() int {}
    hit := false

    if attacker.HasAbility(data.AbilityFireBreath) {
        strength := int(attacker.GetAbilityValue(data.AbilityFireBreath))
        hit = true

        // FIXME: the tohit value here should not include the Holy Weapon bonus

        damage = append(damage, func() int {
            fireDamage := 0
            lost := 0
            // one breath attack per figure
            for range attacker.Figures() {
                attackerDamage := ComputeRoll(strength, attacker.getAttackToHit(defender, false))
                attackerDamage = model.applyBlur(attacker, defender, attackerDamage, ComputeRoll)
                moreDamage, moreLost := ApplyDamage(defender, []int{attackerDamage}, units.DamageFire, attacker.GetDamageSource(), DamageModifiers{Magic: data.ChaosMagic})
                fireDamage += moreDamage
                lost += moreLost
            }
            model.RemoteDamage(defender, DamageNormal, fireDamage)
            model.AddLogEvent(fmt.Sprintf("%v uses fire breath on %v for %v damage", attacker.Unit.GetName(), defender.Unit.GetName(), fireDamage))
            // damage += fireDamage
            model.Observer.FireBreathAttack(attacker, defender, fireDamage)
            return fireDamage
        })
    }

    if attacker.HasAbility(data.AbilityLightningBreath) {
        strength := int(attacker.GetAbilityValue(data.AbilityLightningBreath))
        hit = true

        damage = append(damage, func() int {
            lightningDamage := 0
            lost := 0
            for range attacker.Figures() {
                attackerDamage := ComputeRoll(strength, attacker.getAttackToHit(defender, false))
                attackerDamage = model.applyBlur(attacker, defender, attackerDamage, ComputeRoll)
                moreLightningDamage, mostLost := ApplyDamage(defender, []int{attackerDamage}, units.DamageRangedMagical, attacker.GetDamageSource(), DamageModifiers{ArmorPiercing: true, Magic: data.ChaosMagic})
                lightningDamage += moreLightningDamage
                lost += mostLost
            }
            model.RemoteDamage(defender, DamageNormal, lightningDamage)
            model.AddLogEvent(fmt.Sprintf("%v uses lightning breath on %v for %v damage", attacker.Unit.GetName(), defender.Unit.GetName(), lightningDamage))
            // damage += lightningDamage
            model.Observer.LightningBreathAttack(attacker, defender, lightningDamage)
            return lightningDamage
        })
    }

    return damage, hit
}

// returns normal damage, irreversable damage, and whether or not the attack hit
func (model *CombatModel) doGazeAttack(attacker *ArmyUnit, defender *ArmyUnit) (int, int, bool) {
    // FIXME: take into account the attack strength of the unit, and modifiers from spells/magic nodes

    irreversableDamage := 0
    damage := 0
    hit := false
    if attacker.HasAbility(data.AbilityStoningGaze) {
        if !defender.HasAbility(data.AbilityStoningImmunity) && !defender.HasAbility(data.AbilityMagicImmunity) {
            resistance := int(attacker.GetAbilityValue(data.AbilityStoningGaze))

            stoneDamage := 0

            for range defender.Figures() {
                if rand.N(10) + 1 > GetResistanceFor(defender, data.NatureMagic) - resistance {
                    stoneDamage += defender.GetHitPoints()
                }
            }

            irreversableDamage += stoneDamage
            hit = true

            model.Observer.StoneGazeAttack(attacker, defender, stoneDamage)

            model.AddLogEvent(fmt.Sprintf("%v uses stone gaze on %v for %v damage", attacker.Unit.GetName(), defender.Unit.GetName(), stoneDamage))
        }
    }

    if attacker.HasAbility(data.AbilityDeathGaze) {
        if !defender.HasAbility(data.AbilityDeathImmunity) && !defender.HasAbility(data.AbilityMagicImmunity) {
            resistance := int(attacker.GetAbilityValue(data.AbilityDeathGaze))

            deathDamage := 0

            for range defender.Figures() {
                if rand.N(10) + 1 > GetResistanceFor(defender, data.DeathMagic) - resistance {
                    deathDamage += defender.GetHitPoints()
                }
            }

            damage += deathDamage
            hit = true

            model.Observer.DeathGazeAttack(attacker, defender, deathDamage)

            model.AddLogEvent(fmt.Sprintf("%v uses death gaze on %v for %v damage", attacker.Unit.GetName(), defender.Unit.GetName(), deathDamage))
        }
    }

    if attacker.HasAbility(data.AbilityDoomGaze) {
        doomDamage := int(attacker.GetAbilityValue(data.AbilityDoomGaze))
        damage += doomDamage
        hit = true
        model.Observer.DoomGazeAttack(attacker, defender, doomDamage)
        model.AddLogEvent(fmt.Sprintf("%v uses doom gaze on %v for %v damage", attacker.Unit.GetName(), defender.Unit.GetName(), doomDamage))
    }

    return damage, irreversableDamage, hit
}

func (model *CombatModel) doThrowAttack(attacker *ArmyUnit, defender *ArmyUnit) ([]int, bool) {
    if attacker.HasAbility(data.AbilityThrown) {
        strength := int(attacker.GetAbilityValue(data.AbilityThrown))
        var rolls []int
        for range attacker.Figures() {
            if rand.N(100) < attacker.getAttackToHit(defender, false) {
                rolls = append(rolls, model.applyBlur(attacker, defender, strength, ComputeRoll))
            }
        }

        return rolls, true
    }

    return nil, false
}

func (model *CombatModel) immolationDamage(attacker *ArmyUnit, defender *ArmyUnit) int {
    if attacker.HasAbility(data.AbilityImmolation) {
        damage := 4
        model.Observer.ImmolationAttack(attacker, defender, damage)
        return damage
    }

    return 0
}

func (model *CombatModel) doTouchAttack(attacker *ArmyUnit, defender *ArmyUnit, fearFigure int) []func() int {
    damageFuncs := []func() int {}

    if attacker.HasAbility(data.AbilityPoisonTouch) && !defender.HasAbility(data.AbilityPoisonImmunity) {
        damage := 0
        for range int(attacker.GetAbilityValue(data.AbilityPoisonTouch)) {
            if rand.N(10) + 1 > defender.GetResistance() {
                damage += 1
            }
        }

        damageType := DamageNormal
        if attacker.HasAbility(data.AbilityCreateUndead) {
            damageType = DamageUndead
        }

        damageFuncs = append(damageFuncs, func() int {
            defender.TakeDamage(damage, damageType)
            model.RemoteDamage(defender, damageType, damage)
            model.Observer.PoisonTouchAttack(attacker, defender, damage)
            model.AddLogEvent(fmt.Sprintf("%v is poisoned for %v damage. HP now %v", defender.Unit.GetName(), damage, defender.GetHealth()))

            return damage
        })
    }

    if attacker.HasAbility(data.AbilityLifeSteal) {
        if !defender.HasAbility(data.AbilityDeathImmunity) && !defender.HasAbility(data.AbilityMagicImmunity) {
            modifier := int(attacker.GetAbilityValue(data.AbilityLifeSteal))
            // if vampiric, modifier will just be 0
            damage := 0
            defenderResistance := GetResistanceFor(defender, data.DeathMagic)

            for range attacker.Figures() - fearFigure {
                more := rand.N(10) + 1 - (defenderResistance + modifier)
                if more > 0 {
                    damage += more
                }
            }

            if damage > 0 {
                // cannot steal more life than the target has
                damage = min(damage, defender.GetHealth())

                damageFuncs = append(damageFuncs, func() int {
                    defender.TakeDamage(damage, DamageUndead)
                    model.RemoteDamage(defender, DamageUndead, damage)
                    attacker.Heal(damage)
                    model.RemoteHeal(attacker, damage)
                    model.AddLogEvent(fmt.Sprintf("%v steals %v life from %v. HP now %v", attacker.Unit.GetName(), damage, defender.Unit.GetName(), defender.GetHealth()))

                    model.Observer.LifeStealTouchAttack(attacker, defender, damage)
                    return damage
                })
            }
        }
    }

    if attacker.HasAbility(data.AbilityStoningTouch) {
        if !defender.HasAbility(data.AbilityStoningImmunity) && !defender.HasAbility(data.AbilityMagicImmunity) {
            damage := 0

            defenderResistance := GetResistanceFor(defender, data.NatureMagic)

            modifier := int(attacker.GetAbilityValue(data.AbilityStoningTouch))

            // for each failed resistance roll, the defender takes damage equal to one figure's hit points
            for range attacker.Figures() - fearFigure {
                if rand.N(10) + 1 > defenderResistance - modifier {
                    damage += defender.GetHitPoints()
                }
            }

            damageFuncs = append(damageFuncs, func() int {
                defender.TakeDamage(damage, DamageIrreversable)
                model.RemoteDamage(defender, DamageIrreversable, damage)

                model.AddLogEvent(fmt.Sprintf("%v turns %v to stone for %v damage. HP now %v", attacker.Unit.GetName(), defender.Unit.GetName(), damage, defender.GetHealth()))

                model.Observer.StoningTouchAttack(attacker, defender, damage)
                return damage
            })
        }
    }

    if attacker.HasAbility(data.AbilityDispelEvil) {
        immune := true

        if defender.Unit.GetRace() == data.RaceFantastic {
            if defender.GetRealm() == data.ChaosMagic || defender.GetRealm() == data.DeathMagic {
                immune = false
            }
        }

        if defender.HasAbility(data.AbilityMagicImmunity) {
            immune = true
        }

        if !immune {
            damage := 0

            defenderResistance := GetResistanceFor(defender, data.LifeMagic)
            if defender.Unit.IsUndead() {
                defenderResistance -= 9
            } else {
                defenderResistance -= 4
            }

            for range attacker.Figures() - fearFigure {
                if rand.N(10) + 1 > defenderResistance {
                    damage += defender.GetHitPoints()
                }
            }

            damageFuncs = append(damageFuncs, func() int {
                defender.TakeDamage(damage, DamageIrreversable)
                model.RemoteDamage(defender, DamageIrreversable, damage)
                model.AddLogEvent(fmt.Sprintf("%v dispels evil from %v for %v damage. HP now %v", attacker.Unit.GetName(), defender.Unit.GetName(), damage, defender.GetHealth()))

                model.Observer.DispelEvilTouchAttack(attacker, defender, damage)
                return damage
            })
        }
    }

    if attacker.HasAbility(data.AbilityDeathTouch) {
        if !defender.HasAbility(data.AbilityDeathImmunity) && !defender.HasAbility(data.AbilityMagicImmunity) {
            damage := 0
            defenderResistance := GetResistanceFor(defender, data.DeathMagic)
            modifier := 3

            for range attacker.Figures() - fearFigure {
                if rand.N(10) + 1 > defenderResistance - modifier {
                    damage += defender.GetHitPoints()
                }
            }

            damageFuncs = append(damageFuncs, func() int {
                defender.TakeDamage(damage, DamageNormal)
                model.RemoteDamage(defender, DamageNormal, damage)

                model.AddLogEvent(fmt.Sprintf("%v uses death touch on %v for %v damage. HP now %v", attacker.Unit.GetName(), defender.Unit.GetName(), damage, defender.GetHealth()))

                model.Observer.DeathTouchAttack(attacker, defender, damage)
                return damage
            })
        }
    }

    if attacker.Unit.HasItemAbility(data.ItemAbilityDestruction) {
        if !defender.HasAbility(data.AbilityMagicImmunity) {
            defenderResistance := GetResistanceFor(defender, data.ChaosMagic)

            damage := 0
            for range attacker.Figures() - fearFigure {
                if rand.N(10) + 1 > defenderResistance {
                    damage += defender.GetHitPoints()
                }
            }

            damageFuncs = append(damageFuncs, func() int {
                defender.TakeDamage(damage, DamageIrreversable)
                model.RemoteDamage(defender, DamageIrreversable, damage)
                model.AddLogEvent(fmt.Sprintf("%v uses destruction on %v for %v damage. HP now %v", attacker.Unit.GetName(), defender.Unit.GetName(), damage, defender.GetHealth()))

                model.Observer.DestructionAttack(attacker, defender, damage)
                return damage
            })
        }
    }

    return damageFuncs
}

// if defender is in city wall but attacker is outside, then defense is
//  1 if defender is not adjacent a wall
//  3 if defender is adjacent to a wall
func (model *CombatModel) ComputeWallDefense(attacker *ArmyUnit, defender *ArmyUnit) int {
    if model.InsideCityWall(defender.X, defender.Y) && !model.InsideCityWall(attacker.X, attacker.Y) {

        tile := model.GetTile(defender.X, defender.Y)
        if tile != nil && tile.Wall != nil && !tile.WallDestroyed {
            if tile.Wall.Contains(WallKindGate) {
                return 1
            }

            return 3
        }

        return 1
    }

    return 0
}

func (model *CombatModel) ApplyImmolationDamage(defender *ArmyUnit, immolationDamage int) int {
    if immolationDamage > 0 {
        hurt, _ := ApplyAreaDamage(defender, immolationDamage, units.DamageImmolation, 0)
        model.RemoteDamage(defender, DamageNormal, hurt)
        model.AddLogEvent(fmt.Sprintf("%v is immolated for %v damage. HP now %v", defender.Unit.GetName(), hurt, defender.GetHealth()))
        return hurt
    }
    
    return 0
}

func (model *CombatModel) ApplyMeleeDamage(attacker *ArmyUnit, defender *ArmyUnit, damageRolls []int) int {
    modifiers := DamageModifiers{
        WallDefense: model.ComputeWallDefense(attacker, defender),
        ArmorPiercing: attacker.HasAbility(data.AbilityArmorPiercing),
        Illusion: attacker.HasAbility(data.AbilityIllusion),
        NegateWeaponImmunity: attacker.CanNegateWeaponImmunity(),
        EldritchWeapon: attacker.HasEnchantment(data.UnitEnchantmentEldritchWeapon),
        DamageType: DamageNormal,
    }

    if attacker.HasAbility(data.AbilityCreateUndead) {
        modifiers.DamageType = DamageUndead
    }

    hurt, _ := ApplyDamage(defender, damageRolls, units.DamageMeleePhysical, attacker.GetDamageSource(), modifiers)
    model.RemoteDamage(defender, modifiers.DamageType, hurt)
    model.AddLogEvent(fmt.Sprintf("%v damage rolls %v, %v took %v damage. HP now %v", attacker.Unit.GetName(), damageRolls, defender.Unit.GetName(), hurt, defender.GetHealth()))
    return hurt
}

func (model *CombatModel) ApplyWallOfFireDamage(defender *ArmyUnit) int {
    hurt := model.ApplyImmolationDamage(defender, 5)
    model.Observer.WallOfFire(defender, 5)
    return hurt
}

func (model *CombatModel) canRangeAttack(attacker *ArmyUnit, defender *ArmyUnit) bool {
    if attacker == defender {
        return false
    }

    if attacker.IsAsleep() {
        return false
    }

    hasRangedAttacks := attacker.RangedAttacks > 0
    hasCastingAttacks := attacker.GetRangedAttackDamageType() == units.DamageRangedMagical && attacker.CastingSkill >= 3

    if attacker.GetRangedAttackDamageType() == units.DamageRangedMagical && defender.HasAbility(data.AbilityMagicImmunity) {
        return false
    }

    if !hasRangedAttacks && !hasCastingAttacks {
        return false
    }

    if attacker.GetRangedAttackPower() <= 0 {
        return false
    }

    if attacker.MovesLeft.LessThanEqual(fraction.FromInt(0)) {
        return false
    }

    if attacker.Team == defender.Team && attacker.ConfusionAction != ConfusionActionEnemyControl {
        return false
    }

    if defender.IsInvisible() && !attacker.HasAbility(data.AbilityIllusionsImmunity) {
        return false
    }

    if model.InsideWallOfDarkness(defender.X, defender.Y) && !model.InsideWallOfDarkness(attacker.X, attacker.Y) {
        // attacker can't target a defender inside a wall of darkness, unless the attacker has True Sight or Illusions Immunity

        if attacker.HasAbility(data.AbilityIllusionsImmunity) {
            return true
        }

        return false
    }

    return true
}

func (model *CombatModel) canMeleeAttack(attacker *ArmyUnit, defender *ArmyUnit, considerWall bool) bool {
    if attacker == defender {
        return false
    }

    if attacker.IsAsleep() {
        return false
    }

    if attacker.MovesLeft.LessThanEqual(fraction.FromInt(0)) {
        return false
    }

    if attacker.GetMeleeAttackPower() <= 0 {
        return false
    }

    if !attacker.IsFlying() && model.IsCloudTile(attacker.X, attacker.Y) != model.IsCloudTile(defender.X, defender.Y) {
        return false
    }

    containsWall := func(x int, y int) bool {
        tile := model.GetTile(x, y)
        return tile != nil && tile.Wall != nil && !tile.WallDestroyed && !tile.Wall.Contains(WallKindGate)
    }

    containsGate := func(x int, y int) bool {
        tile := model.GetTile(x, y)
        return tile != nil && tile.Wall != nil && !tile.WallDestroyed && tile.Wall.Contains(WallKindGate)
    }

    // cannot attack through a wall
    if considerWall && model.InsideCityWall(attacker.X, attacker.Y) != model.InsideCityWall(defender.X, defender.Y) && (model.ContainsWall(attacker.X, attacker.Y) || model.ContainsWall(defender.X, defender.Y)) {
        // if the attacker normally cannot move through the wall, then they can only attack if either the attacker or defender
        // is adjacent to the gate
        if !attacker.CanTraverseWall() {
            var insideWall *ArmyUnit
            var outsideWall *ArmyUnit

            if containsGate(attacker.X, attacker.Y) || containsGate(defender.X, defender.Y) {
                return true
            }

            if model.InsideCityWall(attacker.X, attacker.Y) {
                insideWall = attacker
                outsideWall = defender
            } else {
                insideWall = defender
                outsideWall = attacker
            }

            // north
            if outsideWall.X == insideWall.X && outsideWall.Y + 1 == insideWall.Y {
                if containsWall(insideWall.X, insideWall.Y) {
                    return false
                }
            }

            // north east
            if outsideWall.X + 1 == insideWall.X && outsideWall.Y + 1 == insideWall.Y {
                if containsWall(insideWall.X, insideWall.Y) || model.ContainsWallTower(insideWall.X, insideWall.Y) {
                    return false
                }
            }

            // east
            if outsideWall.X + 1 == insideWall.X && outsideWall.Y == insideWall.Y {
                if containsWall(insideWall.X, insideWall.Y) {
                    return false
                }
            }

            // south east
            if outsideWall.X + 1 == insideWall.X && outsideWall.Y - 1 == insideWall.Y {
                if containsWall(insideWall.X, insideWall.Y) || model.ContainsWallTower(insideWall.X, insideWall.Y) {
                    return false
                }
            }

            // south
            if outsideWall.X == insideWall.X && outsideWall.Y - 1 == insideWall.Y {
                if containsWall(insideWall.X, insideWall.Y) {
                    return false
                }
            }

            // south west
            if outsideWall.X - 1 == insideWall.X && outsideWall.Y - 1 == insideWall.Y {
                if containsWall(insideWall.X, insideWall.Y) || model.ContainsWallTower(insideWall.X, insideWall.Y) {
                    return false
                }
            }

            // west
            if outsideWall.X - 1 == insideWall.X && outsideWall.Y == insideWall.Y {
                if containsWall(insideWall.X, insideWall.Y) {
                    return false
                }
            }

            // north west
            if outsideWall.X - 1 == insideWall.X && outsideWall.Y + 1 == insideWall.Y {
                if containsWall(insideWall.X, insideWall.Y) || model.ContainsWallTower(insideWall.X, insideWall.Y) {
                    return false
                }
            }
        }
    }

    if defender.IsFlying() && !attacker.IsFlying() {
        // a unit with Thrown can attack a flying unit
        if attacker.HasAbility(data.AbilityThrown) ||
           attacker.HasAbility(data.AbilityFireBreath) ||
           attacker.HasAbility(data.AbilityLightningBreath) {
        } else {
            return false
        }
    }

    if attacker.Team == defender.Team && attacker.ConfusionAction != ConfusionActionEnemyControl {
        return false
    }

    return true
}

func (model *CombatModel) meleeAttackWall(attacker *ArmyUnit, x int, y int) {
    pointsUsed := attacker.GetMovementSpeed().Divide(fraction.FromInt(2))
    if pointsUsed.LessThan(fraction.FromInt(1)) {
        pointsUsed = fraction.FromInt(1)
    }

    attacker.MovesLeft = attacker.MovesLeft.Subtract(pointsUsed)
    if attacker.MovesLeft.LessThan(fraction.FromInt(0)) {
        attacker.MovesLeft = fraction.FromInt(0)
    }

    if model.IsServer() && attacker.HasAbility(data.AbilityWallCrusher) && rand.N(2) == 0 {
        if model.DestroyWall(x, y) {
            model.RemoteDestroyWall(x, y)
            // since a wall went away, new paths need to be computed if the attacker still has moves left
            attacker.Paths = make(map[image.Point]pathfinding.Path)
        }
    }
}

/* attacker is performing a physical melee attack against defender
 * returns total damage done by attacker and total damage done by defender
 */
func (model *CombatModel) meleeAttack(attacker *ArmyUnit, defender *ArmyUnit) (int, int){
    // attacking takes 50% of movement points
    // FIXME: in some cases an extra 0.5 movements points is lost, possibly due to counter attacks?
    pointsUsed := attacker.GetMovementSpeed().Divide(fraction.FromInt(2))
    if pointsUsed.LessThan(fraction.FromInt(1)) {
        pointsUsed = fraction.FromInt(1)
    }

    attacker.MovesLeft = attacker.MovesLeft.Subtract(pointsUsed)
    if attacker.MovesLeft.LessThan(fraction.FromInt(0)) {
        attacker.MovesLeft = fraction.FromInt(0)
    }

    // for each figure in attacker, choose a random number from 1-100, if lower than the ToHit percent then
    // add 1 damage point. do this random roll for however much the melee attack power is

    // number of attacking units in fear
    attackerFear := 0
    // number of defending units in fear
    defenderFear := 0

    totalAttackerDamage := 0
    totalDefenderDamage := 0

    doRound := func (round int) {
        switch round {
            case 0:
                attacks := 1
                if attacker.HasEnchantment(data.UnitEnchantmentHaste) {
                    attacks = 2
                }

                immolationDamage := 0
                var throwRolls []int
                damageFuncs := []func() int{}

                for range attacks {
                    var throwHit bool
                    throwRolls, throwHit = model.doThrowAttack(attacker, defender)
                    if throwHit {
                        immolationDamage += model.immolationDamage(attacker, defender)
                        if attacker.Unit.CanTouchAttack(units.DamageMeleePhysical) {
                            damageFuncs = append(damageFuncs, model.doTouchAttack(attacker, defender, 0)...)
                        }
                    }

                    breathFuncs, breathHit := model.doBreathAttack(attacker, defender)
                    damageFuncs = append(damageFuncs, breathFuncs...)

                    if breathHit {
                        immolationDamage += model.immolationDamage(attacker, defender)
                        if attacker.Unit.CanTouchAttack(units.DamageMeleePhysical) {
                            damageFuncs = append(damageFuncs, model.doTouchAttack(attacker, defender, 0)...)
                        }
                    }
                }

                gazeDamage, gazeIrreversableDamage, hit := model.doGazeAttack(attacker, defender)
                if hit {
                    immolationDamage += model.immolationDamage(attacker, defender)
                    if attacker.Unit.CanTouchAttack(units.DamageMeleePhysical) {
                        damageFuncs = append(damageFuncs, model.doTouchAttack(attacker, defender, 0)...)
                    }
                }

                if len(throwRolls) > 0 {
                    modifiers := DamageModifiers{
                        ArmorPiercing: attacker.HasAbility(data.AbilityArmorPiercing),
                        NegateWeaponImmunity: attacker.CanNegateWeaponImmunity(),
                        EldritchWeapon: attacker.HasEnchantment(data.UnitEnchantmentEldritchWeapon),
                    }

                    damage, _ := ApplyDamage(defender, throwRolls, units.DamageThrown, attacker.GetDamageSource(), modifiers)
                    model.RemoteDamage(defender, modifiers.DamageType, damage)

                    totalAttackerDamage += damage

                    model.Observer.ThrowAttack(attacker, defender, damage)
                    model.AddLogEvent(fmt.Sprintf("%v throws %v at %v. HP now %v", attacker.Unit.GetName(), damage, defender.Unit.GetName(), defender.GetHealth()))
                }

                totalAttackerDamage += model.ApplyImmolationDamage(defender, immolationDamage)

                for _, f := range damageFuncs {
                    totalAttackerDamage += f()
                }
                totalAttackerDamage += gazeDamage
                totalAttackerDamage += gazeIrreversableDamage

                defender.TakeDamage(gazeDamage, DamageNormal)
                defender.TakeDamage(gazeIrreversableDamage, DamageIrreversable)

                model.RemoteDamage(defender, DamageNormal, gazeDamage)
                model.RemoteDamage(defender, DamageIrreversable, gazeIrreversableDamage)

            case 1:
                immolationDamage := 0
                damageFuncs := []func() int {}

                gazeDamage, gazeIrreversableDamage, hit := model.doGazeAttack(defender, attacker)
                if hit {
                    immolationDamage += model.immolationDamage(defender, attacker)
                    if defender.Unit.CanTouchAttack(units.DamageMeleePhysical) {
                        damageFuncs = append(damageFuncs, model.doTouchAttack(defender, attacker, 0)...)
                    }
                }

                totalDefenderDamage += model.ApplyImmolationDamage(attacker, immolationDamage)
                for _, f := range damageFuncs {
                    totalDefenderDamage += f()
                }
                totalDefenderDamage += gazeDamage
                totalDefenderDamage += gazeIrreversableDamage

                attacker.TakeDamage(gazeDamage, DamageNormal)
                attacker.TakeDamage(gazeIrreversableDamage, DamageIrreversable)

                model.RemoteDamage(attacker, DamageNormal, gazeDamage)
                model.RemoteDamage(attacker, DamageIrreversable, gazeIrreversableDamage)

            case 2:

                // if attacker is outside the wall of fire and the defender is inside (or vice-versa), then both side take immolation damage.
                // if either side is flying then they do not take damage.
                // for this to be false, either both are inside the wall of fire, or both are outside.
                if model.InsideWallOfFire(defender.X, defender.Y) != model.InsideWallOfFire(attacker.X, attacker.Y) {
                    if !attacker.IsFlying() {
                        totalDefenderDamage += model.ApplyWallOfFireDamage(attacker)
                    }

                    if !defender.IsFlying() {
                        totalAttackerDamage += model.ApplyWallOfFireDamage(defender)
                    }
                }

            case 3:
                if !defender.IsAsleep() && defender.HasAbility(data.AbilityCauseFear) {
                    attackerFear = attacker.CauseFear()
                    model.AddLogEvent(fmt.Sprintf("%v causes fear in %v for %v figures", defender.Unit.GetName(), attacker.Unit.GetName(), attackerFear))
                    model.Observer.CauseFear(defender, attacker, attackerFear)
                }
            case 4:
                if attacker.HasAbility(data.AbilityFirstStrike) && !defender.HasAbility(data.AbilityNegateFirstStrike) {
                    attackerDamageRolls, hit := attacker.ComputeMeleeDamage(defender, attackerFear, false)

                    // asleep units take full attack power as damage
                    if defender.IsAsleep() {
                        hit = true
                        var newRolls []int
                        for range attackerDamageRolls {
                            newRolls = append(newRolls, attacker.GetMeleeAttackPower())
                        }
                        attackerDamageRolls = newRolls
                    }

                    immolationDamage := 0

                    damageFuncs := []func() int {}

                    if hit {
                        model.Observer.MeleeAttack(attacker, defender, attackerDamageRolls)
                        immolationDamage += model.immolationDamage(attacker, defender)
                        if attacker.Unit.CanTouchAttack(units.DamageMeleePhysical) {
                            damageFuncs = append(damageFuncs, model.doTouchAttack(attacker, defender, attackerFear)...)
                        }

                        meleeDamage := model.ApplyMeleeDamage(attacker, defender, attackerDamageRolls)
                        immolationDamage := model.ApplyImmolationDamage(defender, immolationDamage)

                        totalAttackerDamage += meleeDamage
                        totalAttackerDamage += immolationDamage
                        for _, f := range damageFuncs {
                            totalAttackerDamage += f()
                        }
                    }
                }
            case 5:
                // attacker fear attack
                if attacker.HasAbility(data.AbilityCauseFear) {
                    defenderFear = defender.CauseFear()
                    model.AddLogEvent(fmt.Sprintf("%v causes fear in %v for %v figures", attacker.Unit.GetName(), defender.Unit.GetName(), defenderFear))
                    model.Observer.CauseFear(attacker, defender, defenderFear)
                }
            case 6:
                didFirstStrike := attacker.HasAbility(data.AbilityFirstStrike) && !defender.HasAbility(data.AbilityNegateFirstStrike)

                attacks := 1

                if didFirstStrike {
                    if attacker.HasEnchantment(data.UnitEnchantmentHaste) {
                        attacks = 1
                    } else {
                        // already melee attacked and doesn't have haste, so no more melee attacks
                        attacks = 0
                    }
                } else {
                    // didn't do first strike for whatever reason (either the attacker doesn't have the ability or the defender negated it)
                    if attacker.HasEnchantment(data.UnitEnchantmentHaste) {
                        attacks = 2
                    }
                }

                defenderImmolationDamage := 0
                var defenderDamageRolls []int
                var attackerDamageRolls []int

                var attackerDamageFuncs []func() int
                var defenderDamageFuncs []func() int

                // attacker has not melee attacked yet, so let them do it now, or they have haste so they can attack again
                for range attacks {
                    attackerDamage, hit := attacker.ComputeMeleeDamage(defender, attackerFear, false)

                    if defender.IsAsleep() {
                        hit = true
                        var newRolls []int
                        for range attackerDamage {
                            newRolls = append(newRolls, attacker.GetMeleeAttackPower())
                        }
                        attackerDamage = newRolls
                    }

                    attackerDamageRolls = append(attackerDamageRolls, attackerDamage...)

                    if hit {
                        model.Observer.MeleeAttack(attacker, defender, attackerDamage)
                        defenderImmolationDamage += model.immolationDamage(attacker, defender)
                        if attacker.Unit.CanTouchAttack(units.DamageMeleePhysical) {
                            attackerDamageFuncs = append(attackerDamageFuncs, model.doTouchAttack(attacker, defender, attackerFear)...)
                        }
                    }
                }

                counters := 1
                if defender.HasEnchantment(data.UnitEnchantmentHaste) {
                    counters = 2
                }

                attackerImmolationDamage := 0

                if !defender.IsAsleep() {
                    // defender does counter-attack
                    for range counters {
                        defenderDamage, hit := defender.ComputeMeleeDamage(attacker, defenderFear, true)

                        // attacker can't possibly be asleep, so no need to check here

                        defenderDamageRolls = append(defenderDamageRolls, defenderDamage...)

                        if hit {
                            model.Observer.MeleeAttack(defender, attacker, defenderDamage)
                            attackerImmolationDamage += model.immolationDamage(defender, attacker)
                            if defender.Unit.CanTouchAttack(units.DamageMeleePhysical) {
                                defenderDamageFuncs = append(defenderDamageFuncs, model.doTouchAttack(defender, attacker, defenderFear)...)
                            }
                        }
                    }
                }

                totalAttackerDamage += model.ApplyImmolationDamage(defender, defenderImmolationDamage)
                totalAttackerDamage += model.ApplyMeleeDamage(attacker, defender, attackerDamageRolls)

                totalDefenderDamage += model.ApplyImmolationDamage(attacker, attackerImmolationDamage)
                totalDefenderDamage += model.ApplyMeleeDamage(defender, attacker, defenderDamageRolls)

                for _, f := range attackerDamageFuncs {
                    totalAttackerDamage += f()
                }

                for _, f := range defenderDamageFuncs {
                    totalDefenderDamage += f()
                }
            }
    }

    for round := range 7 {
        doRound(round)
        end := false
        if defender.GetHealth() <= 0 {
            model.AddLogEvent(fmt.Sprintf("%v %v is killed", defender.Unit.GetRace(), defender.Unit.GetName()))
            model.KillUnit(defender)
            end = true
            model.Observer.UnitKilled(defender)
        }

        if attacker.GetHealth() <= 0 {
            model.AddLogEvent(fmt.Sprintf("%v %v is killed", attacker.Unit.GetRace(), attacker.Unit.GetName()))
            model.KillUnit(attacker)
            end = true
            model.Observer.UnitKilled(attacker)
        }

        if end {
            break
        }
    }

    defender.Attacked += 1

    model.meleeAttackWall(attacker, defender.X, defender.Y)

    return totalAttackerDamage, totalDefenderDamage
}

func (model *CombatModel) doKillUnit(unit *ArmyUnit) {
    if unit.Team == TeamDefender {
        model.DefeatedDefenders += 1
        model.DefendingArmy.KillUnit(unit)
    } else {
        model.DefeatedAttackers += 1
        model.AttackingArmy.KillUnit(unit)
    }

    model.setTileUnit(unit.X, unit.Y, nil)
}

// killed units go into a killed units list so they can possibly be revived later
func (model *CombatModel) KillUnit(unit *ArmyUnit){
    model.RemoteKillUnit(unit)

    model.doKillUnit(unit)

    if unit == model.SelectedUnit && !model.IsRemoteUnit(unit) {
        model.RemoteDoneTurn(unit)
        model.NextUnit()
    }
}

func (model *CombatModel) doRemoveUnit(unit *ArmyUnit) {
    // FIXME: should defeated defenders/attackers always go up by 1?
    if unit.Team == TeamDefender {
        model.DefeatedDefenders += 1
        model.DefendingArmy.RemoveUnit(unit)
    } else {
        model.DefeatedAttackers += 1
        model.AttackingArmy.RemoveUnit(unit)
    }

    model.setTileUnit(unit.X, unit.Y, nil)
}

// removing a unit removes it outright from battle, with no chance to be brought back
func (model *CombatModel) RemoveUnit(unit *ArmyUnit){
    log.Debug("Remove unit %v (%v), is remote %v", unit.Unit.GetName(), unit.Id, model.IsRemoteUnit(unit))

    model.RemoteRemoveUnit(unit)

    model.doRemoveUnit(unit)

    if unit == model.SelectedUnit && !model.IsRemoteUnit(unit) {
        model.RemoteDoneTurn(unit)
        model.NextUnit()
    }
}

func (model *CombatModel) RecallUnit(unit *ArmyUnit) {
    if unit.Team == TeamDefender {
        model.DefendingArmy.RecalledUnits = append(model.DefendingArmy.RecalledUnits, unit)
    } else {
        model.AttackingArmy.RecalledUnits = append(model.AttackingArmy.RecalledUnits, unit)
    }
    model.RemoveUnit(unit)
}

func (model *CombatModel) IsRemoteUnit(unit *ArmyUnit) bool {
    remoteDefender := (model.Remote != nil && !model.Remote.Attacker)
    remoteAttacker := (model.Remote != nil && model.Remote.Attacker)

    isConfused := unit.ConfusionAction == ConfusionActionEnemyControl

    if unit.Team == TeamDefender {
        return (remoteDefender && !isConfused) || (remoteAttacker && isConfused)
    } else {
        return (remoteAttacker && !isConfused) || (remoteDefender && isConfused)
    }
}

func (model *CombatModel) IsServer() bool {
    if model.Remote != nil {
        return !model.Remote.IsServer
    }

    return true
}

func (model *CombatModel) IsLocalUnit(unit *ArmyUnit) bool {
    return model.IsLocalTeam(unit.Team)
}

func (model *CombatModel) IsLocalTeam(team Team) bool {
    if model.Remote != nil {
        if model.Remote.Attacker {
            return team == TeamDefender
        }

        return team == TeamAttacker
    }

    return true
}

func (model *CombatModel) PlayerControls(unit *ArmyUnit, player ArmyPlayer) bool {
    return model.GetArmyForPlayer(player) == model.GetArmy(unit)
}

func (model *CombatModel) InControl(player ArmyPlayer) bool {
    if model.SelectedUnit != nil {
        return model.PlayerControls(model.SelectedUnit, player)
    }

    return false
}

func (model *CombatModel) IsAIControlled(unit *ArmyUnit) bool {
    isConfused := unit.ConfusionAction == ConfusionActionEnemyControl

    remoteDefender := (model.Remote != nil && !model.Remote.Attacker)
    remoteAttacker := (model.Remote != nil && model.Remote.Attacker)

    if unit.Team == TeamDefender {
        return ((model.DefendingArmy.IsAI() || remoteDefender) && !isConfused) || ((model.AttackingArmy.IsAI() || remoteAttacker) && isConfused)
    } else {
        return ((model.AttackingArmy.IsAI() || remoteAttacker) && !isConfused) || ((model.DefendingArmy.IsAI() || remoteDefender) && isConfused)
    }
}

func (model *CombatModel) IsAdjacentToEnemy(unit *ArmyUnit) bool {
    for dx := -1; dx <= 1; dx++ {
        for dy := -1; dy <= 1; dy++ {
            x := unit.X + dx
            y := unit.Y + dy

            otherUnit := model.GetUnit(x, y)
            // confused units can see their own teammates
            if otherUnit != nil && (otherUnit.ConfusionAction == ConfusionActionEnemyControl || otherUnit.Team != unit.Team) {
                return true
            }
        }
    }

    return false
}

func (model *CombatModel) GetArmyForPlayer(player ArmyPlayer) *Army {
    if model.DefendingArmy.Player == player {
        return model.DefendingArmy
    }

    return model.AttackingArmy
}

func (model *CombatModel) GetOppositeArmyForPlayer(player ArmyPlayer) *Army {
    if model.DefendingArmy.Player == player {
        return model.AttackingArmy
    }

    return model.DefendingArmy
}

func (model *CombatModel) GetArmyForTeam(team Team) *Army {
    if team == TeamDefender {
        return model.DefendingArmy
    }

    return model.AttackingArmy
}

func (model *CombatModel) GetOppositeArmyForTeam(team Team) *Army {
    if team == TeamDefender {
        return model.AttackingArmy
    }

    return model.DefendingArmy
}

func (model *CombatModel) GetTeamForArmy(army *Army) Team {
    if army == model.DefendingArmy {
        return TeamDefender
    }

    return TeamAttacker
}

func (model *CombatModel) GetArmy(unit *ArmyUnit) *Army {
    if unit.Team == TeamDefender {
        return model.DefendingArmy
    }

    return model.AttackingArmy
}

func (model *CombatModel) GetOtherArmy(unit *ArmyUnit) *Army {
    if unit.Team == TeamDefender {
        return model.AttackingArmy
    }

    return model.DefendingArmy
}

// predicts the outcome of a battle just by comparing the relative power level of each army
func DoStrategicCombat(attackingArmy *Army, defendingArmy *Army) (CombatState, int, int) {
    fakeModel := CombatModel{
        AttackingArmy: attackingArmy,
        DefendingArmy: defendingArmy,
    }

    for _, unit := range attackingArmy.units {
        unit.Model = &fakeModel
    }

    for _, unit := range defendingArmy.units {
        unit.Model = &fakeModel
    }

    attackingPower := attackingArmy.GetPower()
    defendingPower := defendingArmy.GetPower()

    log.Info("strategic combat: attacking power: %v, defending power: %v", attackingPower, defendingPower)

    // FIXME: Allow fleeing?

    if attackingPower > defendingPower {
        for _, unit := range defendingArmy.units {
            unit.TakeDamage(unit.GetMaxHealth(), DamageNormal)
        }

        return CombatStateAttackerWin, 0, len(defendingArmy.units)
    } else {
        for _, unit := range attackingArmy.units {
            unit.TakeDamage(unit.GetMaxHealth(), DamageNormal)
        }

        return CombatStateDefenderWin, len(attackingArmy.units), 0
    }
}

func (model *CombatModel) flee(army *Army) {
    for _, unit := range slices.Clone(army.units) {
        // FIXME: units unable to move always die

        // heroes have a 25% chance to die, normal units 50%
        chance := 50
        if unit.Unit.IsHero() {
            chance = 25
        }

        // units that are still under the web will always be lost
        if unit.IsWebbed() {
            chance = 100
        }

        if rand.IntN(100) < chance {
            unit.TakeDamage(unit.GetHealth(), DamageNormal)
            model.RemoveUnit(unit)
            model.DiedWhileFleeing += 1
        }
    }
}

// called when the battle ends
func (model *CombatModel) FinishCombat(state CombatState) {
    model.FinishState = state
    // kill all units that are bound or possessed, or summoned units
    // also regenerate units with the regeneration ability
    killUnits := func(army *Army, team Team) {
        wonBattle := state.IsWinner(team)

        for _, unit := range army.units {
            if wonBattle && unit.HasAbility(data.AbilityRegeneration) {
                unit.Heal(unit.GetMaxHealth())
            }

            if unit.GetHealth() > 0 {
                if unit.HasCurse(data.UnitCurseCreatureBinding) || unit.HasCurse(data.UnitCursePossession) || unit.Summoned {
                    unit.TakeDamage(unit.GetHealth(), DamageNormal)
                }
            }
        }

        var regeneratedUnits []*ArmyUnit
        var undeadUnits []*ArmyUnit

        var stillKilledUnits []*ArmyUnit

        for _, unit := range army.KilledUnits {
            killed := true
            if wonBattle && unit.HasAbility(data.AbilityRegeneration) {
                unit.Heal(unit.GetMaxHealth())
                regeneratedUnits = append(regeneratedUnits, unit)
                killed = false
            }

            if !wonBattle {
                // raise unit as an undead unit for the opposing team
                if unit.DeathReason() == DamageUndead && unit.GetRace() != data.RaceHero {
                    model.UndeadUnits = append(model.UndeadUnits, unit)
                    killed = false
                    undeadUnits = append(undeadUnits, unit)
                }
            }

            if killed {
                stillKilledUnits = append(stillKilledUnits, unit)
            }
        }

        army.KilledUnits = stillKilledUnits
        army.RegeneratedUnits = regeneratedUnits
    }

    killUnits(model.DefendingArmy, TeamDefender)
    killUnits(model.AttackingArmy, TeamAttacker)

    for _, unit := range model.UndeadUnits {
        unit.Unit.SetUndead()
        unit.Unit.AdjustHealth(unit.GetMaxHealth())
    }

    model.DefendingArmy.Cleanup()
    model.AttackingArmy.Cleanup()

    for _, cleanups := range model.Cleanups {
        cleanups()
    }
}

func (model *CombatModel) InsideMagicNode() bool {
    return model.Zone.GetMagic() != data.MagicNone
}

// returns true if the spell should be dispelled (due to counter magic, magic nodes, etc)
func (model *CombatModel) CheckDispel(spell spellbook.Spell, caster ArmyPlayer) bool {
    // FIXME: what should come first, counter magic or node dispel?
    if model.InsideMagicNode() && !caster.GetWizard().RetortEnabled(data.RetortNodeMastery) {
        nodeMagic := model.Zone.GetMagic()
        if spell.Magic != nodeMagic {
            chance := spellbook.ComputeDispelChance(50, spell.Cost(false), spell.Magic, caster.GetWizard())
            if spellbook.RollDispelChance(chance) {
                return true
            }
        }
    }

    opposite := model.GetOppositeArmyForPlayer(caster)
    if opposite.CounterMagic > 0 {
        // FIXME: should runemaster add to the counter magic dispel strength?
        chance := spellbook.ComputeDispelChance(opposite.CounterMagic, spell.Cost(false), spell.Magic, caster.GetWizard())
        opposite.CounterMagic = max(0, opposite.CounterMagic - 5)

        model.RemoteCounterMagic(opposite, opposite.CounterMagic)

        if opposite.CounterMagic == 0 {
            opposite.RemoveEnchantment(data.CombatEnchantmentCounterMagic)
            model.RemoteRemoveEnchantmentArmy(opposite, data.CombatEnchantmentCounterMagic)
        }

        return spellbook.RollDispelChance(chance)
    }

    return false
}

func (model *CombatModel) SwitchTeams(target *ArmyUnit) {
    newArmy := model.GetOtherArmy(target)
    oldArmy := model.GetArmy(target)
    oldArmy.RemoveUnit(target)

    newArmy.AddArmyUnit(target)
    target.Team = model.GetTeamForArmy(newArmy)
}

func (model *CombatModel) ApplyCreatureBinding(target *ArmyUnit){
    model.ApplyCurse(target, data.UnitCurseCreatureBinding)
    model.RemoteCurse(target, data.UnitCurseCreatureBinding)
    model.SwitchTeams(target)
    model.RemoteSwitchTeams(target)
}

func (model *CombatModel) ApplyPossession(target *ArmyUnit){
    model.ApplyCurse(target, data.UnitCursePossession)
    model.RemoteCurse(target, data.UnitCursePossession)
    model.SwitchTeams(target)
    model.RemoteSwitchTeams(target)
}

/* let the user select a target, then cast the spell on that target
 */
func (model *CombatModel) DoTargetUnitSpell(army *Army, spell spellbook.Spell, targetKind Targeting, onTarget func(*ArmyUnit), canTarget func(*ArmyUnit) bool) {
    teamAttacked := TeamAttacker

    selecter := TeamAttacker
    if army == model.DefendingArmy {
        selecter = TeamDefender
    }

    if targetKind == TargetFriend {
        /* if the player is the defender and we are targeting a friend then the team should be the defenders */
        if model.DefendingArmy == army {
            teamAttacked = TeamDefender
        }
    } else if targetKind == TargetEnemy {
        /* if the player is the attacker and we are targeting an enemy then the team should be the defenders */
        if model.AttackingArmy == army {
            teamAttacked = TeamDefender
        }
    } else if targetKind == TargetEither {
        teamAttacked = TeamEither
    }

    if army.IsAI() {
        model.DoAITargetUnitSpell(army.Player, spell, selecter, teamAttacked, canTarget, onTarget)
    } else {
        event := &CombatEventSelectUnit{
            Selecter: selecter,
            Spell: spell,
            SelectTeam: teamAttacked,
            CanTarget: canTarget,
            SelectTarget: onTarget,
        }

        select {
            case model.Events <- event:
            default:
        }
    }
}

func (model *CombatModel) DoAITargetUnitSpell(player ArmyPlayer, spell spellbook.Spell, selecter Team, selectTeam Team, canTarget func(*ArmyUnit) bool, onTarget func(*ArmyUnit)){
    var units []*ArmyUnit
    if selectTeam == TeamAttacker {
        units = model.AttackingArmy.units
    } else if selectTeam == TeamDefender {
        units = model.DefendingArmy.units
    } else if selectTeam == TeamEither {
        units = append(units, model.AttackingArmy.units...)
        units = append(units, model.DefendingArmy.units...)
    }

    // only have to check this once
    canSeeInvisible := functional.Memoize0(func() bool {
        army := model.GetArmyForPlayer(player)

        for _, unit := range army.units {
            if unit.HasAbility(data.AbilityIllusionsImmunity) {
                return true
            }
        }

        return false
    })

    canSee := func(unit *ArmyUnit) bool {
        if !unit.IsInvisible() {
            return true
        }

        // check if any unit can see invisible units
        return canSeeInvisible()
    }

    for _, i := range rand.Perm(len(units)) {
        unit := units[i]
        if shouldAITargetUnit(unit, spell) && canTarget(unit) && canSee(unit) {
            onTarget(unit)
            return
        }
    }
}

func (model *CombatModel) DoAITargetTileSpell(player ArmyPlayer, spell spellbook.Spell, selecter Team, canTarget func(int, int) bool, onTarget func(int, int)){
    x, y := StartingLocation(selecter)
    for _, dx := range rand.Perm(10) {
        for _, dy := range rand.Perm(10) {
            tx := x + dx - 5
            ty := y + dy - 5

            if tx >= 0 && tx < model.MaxWidth() && ty >= 0 && ty < model.MaxHeight() {
                if canTarget(tx, ty) {
                    onTarget(tx, ty)
                    return
                }
            }
        }
    }
}

func (model *CombatModel) DoTargetTileSpell(army *Army, spell spellbook.Spell, canTarget func(int, int) bool, onTarget func(int, int)){
    selecter := TeamAttacker
    if army == model.DefendingArmy {
        selecter = TeamDefender
    }

    if army.IsAI() {
        model.DoAITargetTileSpell(army.Player, spell, selecter, canTarget, onTarget)
    } else {
        event := &CombatEventSelectTile{
            Selecter: selecter,
            Spell: spell,
            SelectTile: onTarget,
            CanTarget: canTarget,
        }

        select {
            case model.Events <- event:
            default:
        }
    }
}

/* create projectiles on all units immediately, no targeting required
 */
func (model *CombatModel) DoAllUnitsSpell(army *Army, spell spellbook.Spell, targetKind Targeting, onTarget func(*ArmyUnit), canTarget func(*ArmyUnit) bool) {
    var units []*ArmyUnit

    if army == model.DefendingArmy && targetKind == TargetEnemy {
        units = model.AttackingArmy.units
    } else if army == model.AttackingArmy && targetKind == TargetEnemy {
        units = model.DefendingArmy.units
    } else if army == model.DefendingArmy && targetKind == TargetFriend {
        units = model.DefendingArmy.units
    } else if army == model.AttackingArmy && targetKind == TargetFriend {
        units = model.AttackingArmy.units
    }

    for _, unit := range units {
        if canTarget(unit){
            onTarget(unit)
        }
    }
}

type SpellSystem interface {
    CreateFireballProjectile(target *ArmyUnit, cost int) *Projectile
    CreateIceBoltProjectile(target *ArmyUnit, cost int) *Projectile
    CreateStarFiresProjectile(target *ArmyUnit) *Projectile
    CreatePsionicBlastProjectile(target *ArmyUnit, cost int) *Projectile
    CreateDoomBoltProjectile(target *ArmyUnit) *Projectile
    CreateFireBoltProjectile(target *ArmyUnit, cost int) *Projectile
    CreateLightningBoltProjectile(target *ArmyUnit, cost int) *Projectile
    CreateWarpLightningProjectile(target *ArmyUnit) *Projectile
    CreateFlameStrikeProjectile(target *ArmyUnit) *Projectile
    CreateLifeDrainProjectile(target *ArmyUnit, reduceResistance int, player ArmyPlayer, unitCaster *ArmyUnit) *Projectile
    CreateDispelEvilProjectile(target *ArmyUnit, reduceResistance int) *Projectile
    CreateHealingProjectile(target *ArmyUnit) *Projectile
    CreateHolyWordProjectile(target *ArmyUnit, reduceResistance int) *Projectile
    CreateRecallHeroProjectile(target *ArmyUnit) *Projectile
    CreateCracksCallProjectile(target *ArmyUnit) *Projectile
    CreateWebProjectile(target *ArmyUnit) *Projectile
    CreateBanishProjectile(target *ArmyUnit, reduceResistance int) *Projectile
    CreateDispelMagicProjectile(target *ArmyUnit, caster ArmyPlayer, dispelStrength int) *Projectile
    CreateWordOfRecallProjectile(target *ArmyUnit) *Projectile
    CreateDisintegrateProjectile(target *ArmyUnit, reduceResistance int) *Projectile
    CreateDisruptProjectile(x int, y int) *Projectile
    CreateMagicVortex(team Team, x int, y int) *MagicVortex
    CreateWarpWoodProjectile(target *ArmyUnit) *Projectile
    CreateDeathSpellProjectile(target *ArmyUnit, reduceResistance int) *Projectile
    CreateWordOfDeathProjectile(target *ArmyUnit, reduceResistance int) *Projectile
    CreateSummoningCircle(x int, y int) *Projectile
    CreateMindStormProjectile(target *ArmyUnit) *Projectile
    CreateBlessProjectile(target *ArmyUnit) *Projectile
    CreateWeaknessProjectile(target *ArmyUnit, reduceResistance int) *Projectile
    CreateBlackSleepProjectile(target *ArmyUnit, reduceResistance int) *Projectile
    CreateVertigoProjectile(target *ArmyUnit, reduceResistance int) *Projectile
    CreateShatterProjectile(target *ArmyUnit, reduceResistance int) *Projectile
    CreateWarpCreatureProjectile(target *ArmyUnit, reduceResistance int) *Projectile
    CreateConfusionProjectile(target *ArmyUnit, reduceResistance int) *Projectile
    CreatePossessionProjectile(target *ArmyUnit, reduceResistance int) *Projectile
    CreateCreatureBindingProjectile(target *ArmyUnit, reduceResistance int) *Projectile
    CreatePetrifyProjectile(target *ArmyUnit, reduceResistance int) *Projectile
    CreateChaosChannelsProjectile(target *ArmyUnit) *Projectile
    CreateHeroismProjectile(target *ArmyUnit) *Projectile
    CreateHolyArmorProjectile(target *ArmyUnit) *Projectile
    CreateHolyWeaponProjectile(target *ArmyUnit) *Projectile
    CreateInvulnerabilityProjectile(target *ArmyUnit) *Projectile
    CreateLionHeartProjectile(target *ArmyUnit) *Projectile
    CreateRighteousnessProjectile(target *ArmyUnit) *Projectile
    CreateTrueSightProjectile(target *ArmyUnit) *Projectile
    CreateElementalArmorProjectile(target *ArmyUnit) *Projectile
    CreateGiantStrengthProjectile(target *ArmyUnit) *Projectile
    CreateIronSkinProjectile(target *ArmyUnit) *Projectile
    CreateStoneSkinProjectile(target *ArmyUnit) *Projectile
    CreateRegenerationProjectile(target *ArmyUnit) *Projectile
    CreateResistElementsProjectile(target *ArmyUnit) *Projectile
    CreateFlightProjectile(target *ArmyUnit) *Projectile
    CreateGuardianWindProjectile(target *ArmyUnit) *Projectile
    CreateHasteProjectile(target *ArmyUnit) *Projectile
    CreateInvisibilityProjectile(target *ArmyUnit) *Projectile
    CreateMagicImmunityProjectile(target *ArmyUnit) *Projectile
    CreateResistMagicProjectile(target *ArmyUnit) *Projectile
    CreateSpellLockProjectile(target *ArmyUnit) *Projectile
    CreateEldritchWeaponProjectile(target *ArmyUnit) *Projectile
    CreateFlameBladeProjectile(target *ArmyUnit) *Projectile
    CreateImmolationProjectile(target *ArmyUnit) *Projectile
    CreateBerserkProjectile(target *ArmyUnit) *Projectile
    CreateCloakOfFearProjectile(target *ArmyUnit) *Projectile
    CreateWraithFormProjectile(target *ArmyUnit) *Projectile

    PlaySound(spell spellbook.Spell)
}

// how much extra resistance reduction should be applied
// this comes from the spell save power from the caster's items
func getSpellSave(caster *ArmyUnit) int {
    if caster == nil {
        return 0
    }

    return caster.GetSpellSave()
}

func (model *CombatModel) doTileTargetSpell(spellSystem SpellSystem, spell spellbook.Spell, x int, y int) {
    switch spell.Name{
        case "Earth to Mud":
            model.CreateEarthToMud(x, y)
        case "Disrupt":
            model.AddProjectile(spellSystem.CreateDisruptProjectile(x, y))
    }
}

func (model *CombatModel) doUnitTargetSpell(spellSystem SpellSystem, target *ArmyUnit, spell spellbook.Spell, unitCaster *ArmyUnit, army *Army) {
    switch spell.Name {
        case "Fireball":
            model.AddProjectile(spellSystem.CreateFireballProjectile(target, spell.Cost(false) / 3))
        case "Ice Bolt":
            model.AddProjectile(spellSystem.CreateIceBoltProjectile(target, spell.Cost(false)))
        case "Star Fires":
            model.AddProjectile(spellSystem.CreateStarFiresProjectile(target))
        case "Psionic Blast":
            model.AddProjectile(spellSystem.CreatePsionicBlastProjectile(target, spell.Cost(false) / 2))
        case "Doom Bolt":
            model.AddProjectile(spellSystem.CreateDoomBoltProjectile(target))
        case "Fire Bolt":
            model.AddProjectile(spellSystem.CreateFireBoltProjectile(target, spell.Cost(false)))
        case "Lightning Bolt":
            model.AddProjectile(spellSystem.CreateLightningBoltProjectile(target, spell.Cost(false) - 5))
        case "Warp Lightning":
            model.AddProjectile(spellSystem.CreateWarpLightningProjectile(target))
        case "Life Drain":
            model.AddProjectile(spellSystem.CreateLifeDrainProjectile(target, spell.SpentAdditionalCost(false) / 5 + getSpellSave(unitCaster), army.Player, unitCaster))
        case "Dispel Evil":
            model.AddProjectile(spellSystem.CreateDispelEvilProjectile(target, getSpellSave(unitCaster)))
        case "Healing", "Mass Healing":
            model.AddProjectile(spellSystem.CreateHealingProjectile(target))
        case "Cracks Call":
            model.AddProjectile(spellSystem.CreateCracksCallProjectile(target))
        case "Web":
            model.AddProjectile(spellSystem.CreateWebProjectile(target))
        case "Banish":
            model.AddProjectile(spellSystem.CreateBanishProjectile(target, spell.SpentAdditionalCost(false) / 15 + getSpellSave(unitCaster)))
        case "Dispel Magic True":
            disenchantStrength := spell.Cost(false) * 3

            if army.Player.GetWizard().RetortEnabled(data.RetortRunemaster) {
                disenchantStrength *= 2
            }

            model.AddProjectile(spellSystem.CreateDispelMagicProjectile(target, army.Player, disenchantStrength))
        case "Dispel Magic":
            disenchantStrength := spell.Cost(false)

            if army.Player.GetWizard().RetortEnabled(data.RetortRunemaster) {
                disenchantStrength *= 2
            }

            model.AddProjectile(spellSystem.CreateDispelMagicProjectile(target, army.Player, disenchantStrength))
        case "Disintegrate":
            model.AddProjectile(spellSystem.CreateDisintegrateProjectile(target, getSpellSave(unitCaster)))
        case "Warp Wood":
            model.AddProjectile(spellSystem.CreateWarpWoodProjectile(target))
        case "Word of Death":
            model.AddProjectile(spellSystem.CreateWordOfDeathProjectile(target, getSpellSave(unitCaster)))
        case "Creature Binding":
            model.AddProjectile(spellSystem.CreateCreatureBindingProjectile(target, getSpellSave(unitCaster)))
        case "Mind Storm":
            model.AddProjectile(spellSystem.CreateMindStormProjectile(target))
        case "Bless":
            model.AddProjectile(spellSystem.CreateBlessProjectile(target))
        case "Weakness":
            model.AddProjectile(spellSystem.CreateWeaknessProjectile(target, getSpellSave(unitCaster)))
        case "Black Sleep":
            model.AddProjectile(spellSystem.CreateBlackSleepProjectile(target, getSpellSave(unitCaster)))
        case "Vertigo":
            model.AddProjectile(spellSystem.CreateVertigoProjectile(target, getSpellSave(unitCaster)))
        case "Shatter":
            model.AddProjectile(spellSystem.CreateShatterProjectile(target, getSpellSave(unitCaster)))
        case "Warp Creature":
            model.AddProjectile(spellSystem.CreateWarpCreatureProjectile(target, getSpellSave(unitCaster)))
        case "Confusion":
            model.AddProjectile(spellSystem.CreateConfusionProjectile(target, getSpellSave(unitCaster)))
        case "Possession":
            model.AddProjectile(spellSystem.CreatePossessionProjectile(target, getSpellSave(unitCaster)))
        case "Petrify":
            model.AddProjectile(spellSystem.CreatePetrifyProjectile(target, getSpellSave(unitCaster)))
        case "Chaos Channels":
            model.AddProjectile(spellSystem.CreateChaosChannelsProjectile(target))
        case "Heroism":
            model.AddProjectile(spellSystem.CreateHeroismProjectile(target))
        case "Holy Armor":
            model.AddProjectile(spellSystem.CreateHolyArmorProjectile(target))
        case "Holy Weapon":
            model.AddProjectile(spellSystem.CreateHolyWeaponProjectile(target))
        case "Invulnerability":
            model.AddProjectile(spellSystem.CreateInvulnerabilityProjectile(target))
        case "Lionheart":
            model.AddProjectile(spellSystem.CreateLionHeartProjectile(target))
        case "Righteousness":
            model.AddProjectile(spellSystem.CreateRighteousnessProjectile(target))
        case "True Sight":
            model.AddProjectile(spellSystem.CreateTrueSightProjectile(target))
        case "Elemental Armor":
            model.AddProjectile(spellSystem.CreateElementalArmorProjectile(target))
        case "Giant Strength":
            model.AddProjectile(spellSystem.CreateGiantStrengthProjectile(target))
        case "Iron Skin":
            model.AddProjectile(spellSystem.CreateIronSkinProjectile(target))
        case "Regeneration":
            model.AddProjectile(spellSystem.CreateRegenerationProjectile(target))
        case "Resist Elements":
            model.AddProjectile(spellSystem.CreateResistElementsProjectile(target))
        case "Stone Skin":
            model.AddProjectile(spellSystem.CreateStoneSkinProjectile(target))
        case "Flight":
            model.AddProjectile(spellSystem.CreateFlightProjectile(target))
        case "Guardian Wind":
            model.AddProjectile(spellSystem.CreateGuardianWindProjectile(target))
        case "Haste":
            model.AddProjectile(spellSystem.CreateHasteProjectile(target))
        case "Invisiblity":
            model.AddProjectile(spellSystem.CreateInvisibilityProjectile(target))
        case "Magic Immunity":
            model.AddProjectile(spellSystem.CreateMagicImmunityProjectile(target))
        case "Resist Magic":
            model.AddProjectile(spellSystem.CreateResistMagicProjectile(target))
        case "Spell Lock":
            model.AddProjectile(spellSystem.CreateSpellLockProjectile(target))
        case "Eldritch Weapon":
            model.AddProjectile(spellSystem.CreateEldritchWeaponProjectile(target))
        case "Flame Blade":
            model.AddProjectile(spellSystem.CreateFlameBladeProjectile(target))
        case "Immolation":
            model.AddProjectile(spellSystem.CreateImmolationProjectile(target))
        case "Berserk":
            model.AddProjectile(spellSystem.CreateBerserkProjectile(target))
        case "Cloak of Fear":
            model.AddProjectile(spellSystem.CreateCloakOfFearProjectile(target))
        case "Wraith Form":
            model.AddProjectile(spellSystem.CreateWraithFormProjectile(target))
        case "Flame Strike":
            model.AddProjectile(spellSystem.CreateFlameStrikeProjectile(target))
        case "Holy Word":
            model.AddProjectile(spellSystem.CreateHolyWordProjectile(target, getSpellSave(unitCaster)))
        case "Death Spell":
            model.AddProjectile(spellSystem.CreateDeathSpellProjectile(target, getSpellSave(unitCaster)))
    }
}

func (model *CombatModel) doUnitCast(caster *ArmyUnit, spell spellbook.Spell) {
    charge, hasCharge := caster.SpellCharges[spell]
    if hasCharge && charge > 0 {
        caster.SpellCharges[spell] -= 1
    } else {
        // units pay the full cost of a spell with no modifiers
        caster.CastingSkill -= float32(spell.Cost(false))
    }
    caster.Casted = true

    // just by virtue of setting the moves to 0 will cause the next unit to be selected
    caster.MovesLeft = fraction.FromInt(0)

    // I think this is an event rather than just calling model.DoneTurn()
    // so that the projectiles can fire before the next unit gets a chance to act
    /*
    select {
        case model.Events <- &CombatEventNextUnit{}:
            model.RemoteDoneTurn(caster)
        default:
    }
    */
    // model.DoneTurn()
}

func (model *CombatModel) doAnimateDeadUnit(army *Army, killedUnit *ArmyUnit, x int, y int) {
    ownerArmy := model.GetArmy(killedUnit)
    ownerArmy.KilledUnits = slices.DeleteFunc(ownerArmy.KilledUnits, func (unit *ArmyUnit) bool {
        return unit == killedUnit
    })
    army.AddArmyUnit(killedUnit)
    killedUnit.Unit.SetUndead()
    killedUnit.Heal(killedUnit.GetMaxHealth())
    killedUnit.X = x
    killedUnit.Y = y
    killedUnit.Team = model.GetTeamForArmy(army)
    killedUnit.Model = model
    killedUnit.Enchantments = nil
    killedUnit.Curses = nil
    killedUnit.WebHealth = 0
    model.setTileUnit(x, y, killedUnit)
}

// playerCasted is true if the player cast the spell, or false if a unit cast the spell
func (model *CombatModel) InvokeSpell(spellSystem SpellSystem, army *Army, unitCaster *ArmyUnit, spell spellbook.Spell, castedCallback func(bool)){
    if spell.Name == "Recall Hero" {
        city := model.Zone.City
        if city != nil && city.HasSummoningCircle() && city.GetBanner() == army.Player.GetWizard().Banner {
            if !army.IsAI() {
                model.Events <- &CombatEventMessage{Message: "Recall Hero cannot be cast in the town containing your Summoning Circle."}
            }
            return
        }
    }

    if model.CheckDispel(spell, army.Player) {
        if !army.IsAI() {
            model.Events <- &CombatEventMessage{
                Message: fmt.Sprintf("%v fizzled", spell.Name),
            }
        }
        castedCallback(false)
        return
    }

    // shared eligible functions

    // any target is eligible
    targetAny := func (target *ArmyUnit) bool { return true }

    // only fantastic units are eligible
    targetFantastic := func (target *ArmyUnit) bool {
        return target != nil && target.Unit.GetRace() == data.RaceFantastic
    }

    targetHero := func (target *ArmyUnit) bool {
        return target.Unit.IsHero()
    }

    // anything non-death related
    targetNonDeath := func (target *ArmyUnit) bool {
        return target.GetRealm() != data.DeathMagic
    }

    targetNotImmune := func (target *ArmyUnit) bool {
        return !target.IsMagicImmune(spell.Magic)
    }

    healingTarget := targetNonDeath
    chaosChannelsTarget := func (target *ArmyUnit) bool {
        return target.Unit.GetRace() != data.RaceFantastic
    }

    warpCreatureTarget := func (target *ArmyUnit) bool {
        if target.GetRace() == data.RaceFantastic {
            return false
        }

        if target.IsMagicImmune(spell.Magic) {
            return false
        }

        // warp creature can be cast on the same unit multiple times, where a different curse effect
        // is applied each time. if a unit has all 3 curses then potentially we could return false here

        return true
    }

    fireBoltTarget := targetNotImmune
    warpLightningTarget := targetNotImmune
    doomBoltTarget := targetNotImmune
    disintegrateTarget := targetNotImmune

    calledCallback := false

    standardUnitTarget := func(target *ArmyUnit){
        model.doUnitTargetSpell(spellSystem, target, spell, unitCaster, army)
        model.RemoteUnitTargetSpell(target, spell, unitCaster, army)

        // make sure callback is called once
        if !calledCallback {
            castedCallback(true)
            calledCallback = true
        }
    }

    targetFantasticDeathOrChaos := func (target *ArmyUnit) bool {
        realm := target.Unit.GetRealm()
        if target.Unit.GetRace() == data.RaceFantastic && (realm == data.ChaosMagic || realm == data.DeathMagic) {
            return true
        }

        return false
    }

    standardSummonUnit := func (unit units.Unit) func(int, int) {
        return func(x int, y int){
            model.summonUnit(army, x, y, unit, units.FacingDown, true)
            model.RemoteSummonUnit(army, x, y, unit)
            castedCallback(true)
        }
    }

    switch spell.Name {
        case "Fireball":
            model.DoTargetUnitSpell(army, spell, TargetEnemy, standardUnitTarget, targetNotImmune)
        case "Ice Bolt":
            model.DoTargetUnitSpell(army, spell, TargetEnemy, standardUnitTarget, targetAny)
        case "Star Fires":
            model.DoTargetUnitSpell(army, spell, TargetEnemy, standardUnitTarget, targetFantasticDeathOrChaos)
        case "Psionic Blast":
            model.DoTargetUnitSpell(army, spell, TargetEnemy, standardUnitTarget, targetAny)
        case "Doom Bolt":
            model.DoTargetUnitSpell(army, spell, TargetEnemy, standardUnitTarget, doomBoltTarget)
        case "Fire Bolt":
            model.DoTargetUnitSpell(army, spell, TargetEnemy, standardUnitTarget, fireBoltTarget)
        case "Lightning Bolt":
            model.DoTargetUnitSpell(army, spell, TargetEnemy, standardUnitTarget, targetNotImmune)
        case "Warp Lightning":
            model.DoTargetUnitSpell(army, spell, TargetEnemy, standardUnitTarget, warpLightningTarget)
        case "Flame Strike":
            model.DoAllUnitsSpell(army, spell, TargetEnemy, standardUnitTarget, targetAny)
        case "Life Drain":
            model.DoTargetUnitSpell(army, spell, TargetEnemy, standardUnitTarget, targetNotImmune)
        case "Dispel Evil":
            model.DoTargetUnitSpell(army, spell, TargetEnemy, standardUnitTarget, targetFantasticDeathOrChaos)
        case "Healing":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, healingTarget)
        case "Holy Word":
            model.DoAllUnitsSpell(army, spell, TargetEnemy, standardUnitTarget, targetFantastic)
        case "Recall Hero":
            // TODO: remote
            model.DoTargetUnitSpell(army, spell, TargetFriend, func(target *ArmyUnit){
                model.AddProjectile(spellSystem.CreateRecallHeroProjectile(target))
                castedCallback(true)
            }, targetHero)
        case "Mass Healing":
            model.DoAllUnitsSpell(army, spell, TargetFriend, standardUnitTarget, targetNonDeath)
        case "Cracks Call":
            model.DoTargetUnitSpell(army, spell, TargetEnemy, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.IsFlying() {
                    return false
                }

                if target.HasAbility(data.AbilityNonCorporeal) {
                    return false
                }

                if target.HasAbility(data.AbilityMerging) {
                    return false
                }

                return true
            })
        case "Earth to Mud":
            model.DoTargetTileSpell(army, spell, func (x int, y int) bool { return true }, func (x int, y int){
                model.CreateEarthToMud(x, y)
                model.RemoteTileTargetSpell(spell, x, y)
                castedCallback(true)
            })
        case "Web":
            model.DoTargetUnitSpell(army, spell, TargetEnemy, standardUnitTarget, func (target *ArmyUnit) bool {
                return !target.HasAbility(data.AbilityNonCorporeal)
            })
        case "Banish":
            model.DoTargetUnitSpell(army, spell, TargetEnemy, standardUnitTarget, targetFantastic)
        case "Dispel Magic True":
            model.DoTargetUnitSpell(army, spell, TargetEither, standardUnitTarget, targetAny)
        case "Dispel Magic":
            model.DoTargetUnitSpell(army, spell, TargetEither, standardUnitTarget, targetAny)
        case "Word of Recall":
            // TODO: remote
            // FIXME: check planar seal and summoning circle?
            model.DoTargetUnitSpell(army, spell, TargetFriend, func(target *ArmyUnit){
                model.AddProjectile(spellSystem.CreateWordOfRecallProjectile(target))
                castedCallback(true)
            }, func (target *ArmyUnit) bool {
                if target.Summoned {
                    return false
                }

                return true
            })
        case "Disintegrate":
            model.DoTargetUnitSpell(army, spell, TargetEnemy, standardUnitTarget, disintegrateTarget)
        case "Disrupt":
            model.DoTargetTileSpell(army, spell, model.ContainsWall, func (x int, y int){
                model.AddProjectile(spellSystem.CreateDisruptProjectile(x, y))
                model.RemoteTileTargetSpell(spell, x, y)
                castedCallback(true)
            })
        case "Magic Vortex":
            // TODO: remote
            // FIXME: should this also take walls into account?
            unoccupied := func (x int, y int) bool {
                return model.GetUnit(x, y) == nil && !model.ContainsMagicVortex(x, y)
            }

            model.DoTargetTileSpell(army, spell, unoccupied, func (x int, y int){
                vortex := spellSystem.CreateMagicVortex(model.GetTeamForArmy(army), x, y)
                vortex.Id = model.NextMagicVortexId()
                model.MagicVortexes = append(model.MagicVortexes, vortex)
                model.RemoteCreateMagicVortex(vortex.Team, x, y)
                castedCallback(true)
            })
        case "Warp Wood":
            model.DoTargetUnitSpell(army, spell, TargetEnemy, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.IsMagicImmune(spell.Magic) {
                    return false
                }

                if target.GetRangedAttacks() > 0 && target.GetRangedAttackDamageType() == units.DamageRangedPhysical {
                    return true
                }

                return false
            })
        case "Death Spell":
            model.DoAllUnitsSpell(army, spell, TargetEnemy, standardUnitTarget, targetNotImmune)
        case "Word of Death":
            model.DoTargetUnitSpell(army, spell, TargetEnemy, standardUnitTarget, targetNotImmune)
        case "Phantom Warriors":
            model.DoSummoningSpell(spellSystem, army, spell, standardSummonUnit(units.PhantomWarrior))
        case "Phantom Beast":
            model.DoSummoningSpell(spellSystem, army, spell, standardSummonUnit(units.PhantomBeast))
        case "Summon Demons":
            model.DoSummoningSpell(spellSystem, army, spell, standardSummonUnit(units.Demon))
        case "Earth Elemental":
            model.DoSummoningSpell(spellSystem, army, spell, standardSummonUnit(units.EarthElemental))
        case "Air Elemental":
            model.DoSummoningSpell(spellSystem, army, spell, standardSummonUnit(units.AirElemental))
        case "Fire Elemental":
            model.DoSummoningSpell(spellSystem, army, spell, standardSummonUnit(units.FireElemental))
        case "Summon Demon":
            // the position is automatically chosen for the user
            x, y, err := model.FindEmptyTile(MapSideMiddle)
            if err == nil {
                spellSystem.CreateSummoningCircle(x, y)
                model.RemoteSummoningCircle(x, y)
                model.summonUnit(army, x, y, units.Demon, units.FacingDown, true)
                model.RemoteSummonUnit(army, x, y, units.Demon)
                castedCallback(true)
            }
        case "Disenchant Area", "Disenchant True":
            // show some animation and play sound

            model.Events <- &CombatEventGlobalSpell{
                Caster: army.Player,
                Magic: spell.Magic,
                Name: spell.Name,
            }

            model.RemoteGlobalSpell(army, spell.Magic, spell.Name)

            disenchantStrength := spell.Cost(false)
            if spell.Name == "Disenchant True" {
                // strength is 3x mana spent
                disenchantStrength = spell.Cost(false) * 3
            }

            if army.Player.GetWizard().RetortEnabled(data.RetortRunemaster) {
                disenchantStrength *= 2
            }

            model.DoDisenchantArea(model.AllSpells, army.Player, disenchantStrength)

            castedCallback(true)

        case "High Prayer":
            model.CastEnchantment(army, data.CombatEnchantmentHighPrayer, castedCallback)
        case "Prayer":
            model.CastEnchantment(army, data.CombatEnchantmentPrayer, castedCallback)
        case "True Light":
            model.CastEnchantment(army, data.CombatEnchantmentTrueLight, castedCallback)
        case "Call Lightning":
            model.CastEnchantment(army, data.CombatEnchantmentCallLightning, castedCallback)
        case "Entangle":
            model.CastEnchantment(army, data.CombatEnchantmentEntangle, castedCallback)
        case "Blur":
            model.CastEnchantment(army, data.CombatEnchantmentBlur, castedCallback)
        case "Counter Magic":
            model.CastEnchantment(army, data.CombatEnchantmentCounterMagic, castedCallback)
            // set counter magic counter for the player to be the spell strength
            army.CounterMagic = spell.Cost(false)
            model.RemoteCounterMagic(army, army.CounterMagic)

        case "Mass Invisibility":
            model.CastEnchantment(army, data.CombatEnchantmentMassInvisibility, castedCallback)
        case "Metal Fires":
            model.CastEnchantment(army, data.CombatEnchantmentMetalFires, castedCallback)
        case "Warp Reality":
            model.CastEnchantment(army, data.CombatEnchantmentWarpReality, castedCallback)
        case "Black Prayer":
            model.CastEnchantment(army, data.CombatEnchantmentBlackPrayer, castedCallback)
        case "Darkness":
            model.CastEnchantment(army, data.CombatEnchantmentDarkness, castedCallback)
        case "Mana Leak":
            model.CastEnchantment(army, data.CombatEnchantmentManaLeak, castedCallback)
        case "Terror":
            model.CastEnchantment(army, data.CombatEnchantmentTerror, castedCallback)
        case "Wrack":
            model.CastEnchantment(army, data.CombatEnchantmentWrack, castedCallback)

        case "Creature Binding":
            selectable := func(target *ArmyUnit) bool {
                if target == nil {
                    return false
                }

                if target.Unit.GetRace() == data.RaceFantastic {
                    if target.HasAbility(data.AbilityIllusionsImmunity) {
                        return false
                    }

                    if target.HasAbility(data.AbilityMagicImmunity) {
                        return false
                    }

                    return true
                }

                return false
            }

            model.DoTargetUnitSpell(army, spell, TargetEnemy, standardUnitTarget, selectable)

        case "Mind Storm":
            selectable := func(target *ArmyUnit) bool {
                if target != nil {
                    if target.HasAbility(data.AbilityIllusionsImmunity) || target.HasAbility(data.AbilityMagicImmunity) {
                        return false
                    }

                    return true
                }

                return false
            }

            model.DoTargetUnitSpell(army, spell, TargetEnemy, standardUnitTarget, selectable)

        case "Bless":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, targetAny)
        case "Weakness":
            model.DoTargetUnitSpell(army, spell, TargetEnemy, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.HasCurse(data.UnitCurseWeakness) {
                    return false
                }

                if target.IsMagicImmune(spell.Magic) {
                    return false
                }

                if target.HasAbility(data.AbilityCharmed) {
                    return false
                }

                return true
            })
        case "Black Sleep":
            model.DoTargetUnitSpell(army, spell, TargetEnemy, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.HasCurse(data.UnitCurseBlackSleep) {
                    return false
                }

                if target.IsMagicImmune(spell.Magic) {
                    return false
                }

                if target.HasEnchantment(data.UnitEnchantmentRighteousness) {
                    return false
                }

                if target.HasAbility(data.AbilityCharmed) {
                    return false
                }

                return true
            })
        case "Vertigo":
            model.DoTargetUnitSpell(army, spell, TargetEnemy, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.HasCurse(data.UnitCurseVertigo) {
                    return false
                }

                if target.HasAbility(data.AbilityIllusionsImmunity) || target.IsMagicImmune(spell.Magic) {
                    return false
                }

                return true
            })
        case "Shatter":
            model.DoTargetUnitSpell(army, spell, TargetEnemy, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.GetRace() == data.RaceFantastic {
                    return false
                }

                if target.IsMagicImmune(spell.Magic) {
                    return false
                }

                if target.HasCurse(data.UnitCurseShatter) {
                    return false
                }

                return true
            })
        case "Warp Creature":
            model.DoTargetUnitSpell(army, spell, TargetEnemy, standardUnitTarget, warpCreatureTarget)
        case "Confusion":
            model.DoTargetUnitSpell(army, spell, TargetEnemy, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.HasAbility(data.AbilityIllusionsImmunity) || target.IsMagicImmune(spell.Magic) {
                    return false
                }

                if target.HasCurse(data.UnitCurseConfusion) {
                    return false
                }

                return true
            })
        case "Possession":
            model.DoTargetUnitSpell(army, spell, TargetEnemy, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.Unit.IsHero() || target.GetRace() == data.RaceFantastic {
                    return false
                }

                if target.IsMagicImmune(spell.Magic) {
                    return false
                }

                return true
            })
        case "Petrify":
            model.DoTargetUnitSpell(army, spell, TargetEnemy, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.IsMagicImmune(spell.Magic) || target.HasAbility(data.AbilityStoningImmunity) {
                    return false
                }

                return true
            })
        case "Call Chaos":
            otherArmy := model.GetOppositeArmyForPlayer(army.Player)
            for _, unit := range otherArmy.units {
                switch rand.N(8) {
                    // nothing
                    case 0:

                    // healing
                    case 1:
                        if healingTarget(unit) {
                            model.AddProjectile(spellSystem.CreateHealingProjectile(unit))
                            model.RemoteUnitTargetSpell(unit, spellbook.Spell{Name: "Healing"}, nil, army)
                        }

                    // chaos channels
                    case 2:
                        if chaosChannelsTarget(unit) {
                            model.AddProjectile(spellSystem.CreateChaosChannelsProjectile(unit))
                            model.RemoteUnitTargetSpell(unit, spellbook.Spell{Name: "Chaos Channels"}, nil, army)
                        }

                    // warp creature
                    case 3:
                        if warpCreatureTarget(unit) {
                            model.AddProjectile(spellSystem.CreateWarpCreatureProjectile(unit, 0))
                            model.RemoteUnitTargetSpell(unit, spellbook.Spell{Name: "Warp Creature"}, nil, army)
                        }

                    // fire bolt
                    case 4:
                        if fireBoltTarget(unit) {
                            model.AddProjectile(spellSystem.CreateFireBoltProjectile(unit, 15))
                            model.RemoteUnitTargetSpell(unit, spellbook.Spell{Name: "Fire Bolt", OverrideCost: 15}, nil, army)
                        }

                    // warp lightning
                    case 5:
                        if warpLightningTarget(unit) {
                            model.AddProjectile(spellSystem.CreateWarpLightningProjectile(unit))
                            model.RemoteUnitTargetSpell(unit, spellbook.Spell{Name: "Warp Lightning"}, nil, army)
                        }

                    // doom bolt
                    case 6:
                        if doomBoltTarget(unit) {
                            model.AddProjectile(spellSystem.CreateDoomBoltProjectile(unit))
                            model.RemoteUnitTargetSpell(unit, spellbook.Spell{Name: "Doom Bolt"}, nil, army)
                        }

                    // disintegrate
                    case 7:
                        if disintegrateTarget(unit) {
                            model.AddProjectile(spellSystem.CreateDisintegrateProjectile(unit, 0))
                            model.RemoteUnitTargetSpell(unit, spellbook.Spell{Name: "Disintegrate"}, nil, army)
                        }
                }
            }

            castedCallback(true)
        case "Raise Dead":
            failed := true

            doRaiseDead := func (killedUnit *ArmyUnit){
                model.DoSummoningSpell(spellSystem, army, spell, func(x int, y int){
                    // shouldn't really be necessary because the model should already be set, but just in case
                    killedUnit.Model = model
                    army.RaiseDeadUnit(killedUnit, x, y)
                    model.RemoteRaiseDeadUnit(army, killedUnit, x, y)
                    model.setTileUnit(x, y, killedUnit)
                    castedCallback(true)
                })

            }

            if len(army.KilledUnits) > 0 {
                if len(army.KilledUnits) == 1 {

                    killedUnit := army.KilledUnits[0]

                    if killedUnit.GetRace() != data.RaceFantastic {
                        failed = false
                        doRaiseDead(killedUnit)
                    }
                } else {
                    // show selection box to choose a dead unit

                    var targets []*ArmyUnit
                    for _, killedUnit := range army.KilledUnits {
                        if killedUnit.GetRace() != data.RaceFantastic {
                            targets = append(targets, killedUnit)
                        }
                    }

                    if len(targets) > 0 {
                        failed = false
                        model.Events <- &CombatSelectTargets{
                            Title: "Select a unit to Revive",
                            Targets: targets,
                            Select: func (target *ArmyUnit){
                                doRaiseDead(target)
                            },
                            Army: army,
                        }
                    }
                }
            }

            if failed {
                if !army.IsAI() {
                    model.Events <- &CombatEventMessage{
                        Message: "There are no available units to revive.",
                    }
                }
            }
        case "Animate Dead":
            // first filter possible candidates to revive
            allKilledUnits := slices.DeleteFunc(slices.Clone(append(model.AttackingArmy.KilledUnits, model.DefendingArmy.KilledUnits...)), func (unit *ArmyUnit) bool {
                if unit.Unit.IsHero() {
                    return true
                }

                if unit.GetRealm() == data.DeathMagic {
                    return true
                }

                if unit.Summoned {
                    return true
                }

                return false
            })

            // remove unit from the army's killed units list
            // add unit to caster's army
            // make unit undead
            // restore health
            doAnimateDead := func (killedUnit *ArmyUnit){
                x, y, err := model.FindEmptyTile(model.GetSideForPlayer(army.Player))
                if err != nil {
                    log.Warn("Unable to find empty tile to animate unit")
                    return
                }
                model.AddProjectile(spellSystem.CreateSummoningCircle(x, y))
                model.RemoteSummoningCircle(x, y)

                model.doAnimateDeadUnit(army, killedUnit, x, y)
                model.RemoteAnimateDeadUnit(army, killedUnit, x, y)
            }

            if len(allKilledUnits) > 0 {
                if len(allKilledUnits) == 1 {
                    raised := allKilledUnits[0]
                    doAnimateDead(raised)
                    castedCallback(true)
                } else {
                    model.Events <- &CombatSelectTargets{
                        Title: "Select a unit to Animate",
                        Targets: allKilledUnits,
                        Select: func (target *ArmyUnit){
                            doAnimateDead(target)
                            castedCallback(true)
                        },
                        Army: army,
                    }
                }
            } else {
                if !army.IsAI() {
                    model.Events <- &CombatEventMessage{
                        Message: "There are no available units to raise.",
                    }
                }
            }

        case "Heroism":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.GetRace() == data.RaceFantastic {
                    return false
                }

                if target.GetRealm() == data.DeathMagic {
                    return false
                }

                // elite level for both units and heroes is 3
                if target.GetExperienceData().ToInt() >= 3 {
                    return false
                }

                if target.HasEnchantment(data.UnitEnchantmentHeroism) {
                    return false
                }

                return true
            })
        case "Holy Armor":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.GetRace() == data.RaceFantastic {
                    return false
                }

                if target.GetRealm() == data.DeathMagic {
                    return false
                }

                if target.HasEnchantment(data.UnitEnchantmentHolyArmor) {
                    return false
                }

                return true
            })
        case "Holy Weapon":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.GetRace() == data.RaceFantastic {
                    return false
                }

                if target.GetRealm() == data.DeathMagic {
                    return false
                }

                if target.HasEnchantment(data.UnitEnchantmentHolyWeapon) {
                    return false
                }

                return true
            })
        case "Invulnerability":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.GetRealm() == data.DeathMagic {
                    return false
                }

                if target.HasEnchantment(data.UnitEnchantmentInvulnerability) {
                    return false
                }

                return true
            })
        case "Lionheart":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.GetRealm() == data.DeathMagic {
                    return false
                }

                if target.HasEnchantment(data.UnitEnchantmentLionHeart) {
                    return false
                }

                return true
            })
        case "Righteousness":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.GetRealm() == data.DeathMagic {
                    return false
                }

                if target.HasEnchantment(data.UnitEnchantmentRighteousness) {
                    return false
                }

                return true
            })
        case "True Sight":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.GetRealm() == data.DeathMagic {
                    return false
                }

                if target.HasEnchantment(data.UnitEnchantmentTrueSight) {
                    return false
                }

                return true
            })
        case "Elemental Armor":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.HasEnchantment(data.UnitEnchantmentElementalArmor) {
                    return false
                }

                return true
            })
        case "Giant Strength":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.HasEnchantment(data.UnitEnchantmentGiantStrength) {
                    return false
                }

                return true
            })
        case "Iron Skin":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, func (target *ArmyUnit) bool {
                // if a target has stone skin they cannot also have iron skin
                if target.HasEnchantment(data.UnitEnchantmentIronSkin) || target.HasEnchantment(data.UnitEnchantmentStoneSkin) {
                    return false
                }

                return true
            })
        case "Regeneration":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.HasAbility(data.AbilityRegeneration){
                    return false
                }

                return true
            })
        case "Resist Elements":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.HasEnchantment(data.UnitEnchantmentResistElements) {
                    return false
                }

                return true
            })
        case "Stone Skin":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, func (target *ArmyUnit) bool {
                // if a target has iron skin they cannot also have stone skin
                if target.HasEnchantment(data.UnitEnchantmentIronSkin) || target.HasEnchantment(data.UnitEnchantmentStoneSkin) {
                    return false
                }

                return true
            })
        case "Flight":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, func (target *ArmyUnit) bool {
                // we could check if the unit has the flight ability, but the Flight spell also grants
                // 3 movement, so its still worthwhile to cast Flight on a unit that has less than 3 movement speed
                if target.HasEnchantment(data.UnitEnchantmentFlight) {
                    return false
                }

                return true
            })
        case "Guardian Wind":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.HasEnchantment(data.UnitEnchantmentGuardianWind) {
                    return false
                }

                return true
            })
        case "Haste":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.HasEnchantment(data.UnitEnchantmentHaste) {
                    return false
                }

                return true
            })
        case "Invisiblity":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.HasEnchantment(data.UnitEnchantmentInvisibility) {
                    return false
                }

                return true
            })
        case "Magic Immunity":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.HasAbility(data.AbilityMagicImmunity) {
                    return false
                }

                return true
            })
        case "Resist Magic":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.HasEnchantment(data.UnitEnchantmentResistMagic) {
                    return false
                }

                return true
            })
        case "Spell Lock":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.HasEnchantment(data.UnitEnchantmentSpellLock) {
                    return false
                }

                return true
            })
        case "Eldritch Weapon":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.GetRace() == data.RaceFantastic {
                    return false
                }

                if target.HasEnchantment(data.UnitEnchantmentEldritchWeapon) {
                    return false
                }

                return true
            })
        case "Flame Blade":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.GetRace() == data.RaceFantastic {
                    return false
                }

                if target.HasEnchantment(data.UnitEnchantmentFlameBlade) {
                    return false
                }

                return true
            })
        case "Immolation":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.HasAbility(data.AbilityImmolation) {
                    return false
                }

                return true
            })
        case "Berserk":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.HasEnchantment(data.UnitEnchantmentBerserk) {
                    return false
                }

                if target.GetRealm() == data.LifeMagic {
                    return false
                }

                return true
            })
        case "Cloak of Fear":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.HasEnchantment(data.UnitEnchantmentCloakOfFear) {
                    return false
                }

                if target.GetRealm() == data.LifeMagic {
                    return false
                }

                return true
            })
        case "Wraith Form":
            model.DoTargetUnitSpell(army, spell, TargetFriend, standardUnitTarget, func (target *ArmyUnit) bool {
                if target.HasEnchantment(data.UnitEnchantmentWraithForm) {
                    return false
                }

                if target.GetRealm() == data.LifeMagic {
                    return false
                }

                return true
            })

        case "Wall of Fire":
            model.Events <- &CombatCreateWallOfFire{
            }
            castedCallback(true)
            model.RemoteCreateWall(RemoteWallFire)
        case "Wall of Darkness":
            model.Events <- &CombatCreateWallOfDarkness{
            }
            castedCallback(true)
            model.RemoteCreateWall(RemoteWallDarkness)
        default:
            log.Error("Unhandled spell %v", spell.Name)
    }
}


func (model *CombatModel) RemoteUnitCastSpell(caster *ArmyUnit, spell spellbook.Spell) error {
    if model.Remote != nil {
        event := RemoteUnitCastSpellEvent{
            Id: caster.Id,
            Type: RemoteUnitCastSpellType,
            Spell: spell.Name,
            OverrideCost: spell.OverrideCost,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote unit cast spell event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteSpellFailed(spell spellbook.Spell) error {
    if model.Remote != nil {
        event := RemoteSpellFailedEvent{
            Type: RemoteSpellFailedType,
            Spell: spell.Name,
            OverrideCost: spell.OverrideCost,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote unit target spell event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteDestroyWall(x int, y int) error {
    if model.Remote != nil {
        event := RemoteDestroyWallEvent{
            Type: RemoteDestroyWallType,
            X: x,
            Y: y,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote earth to mud spell event: %v", err)
        }

        return err

    }

    return nil

}

func (model *CombatModel) RemoteGlobalSpell(army *Army, magic data.MagicType, name string) error {
    if model.Remote != nil {
        event := RemoteGlobalSpellEvent{
            Type: RemoteGlobalSpellType,
            Army: army.Id,
            Magic: magic,
            Name: name,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote earth to mud spell event: %v", err)
        }

        return err

    }

    return nil

}

func (model *CombatModel) RemoteSummoningCircle(x int, y int) error {
    if model.Remote != nil {
        event := RemoteSummoningCircleEvent{
            Type: RemoteSummoningCircleType,
            X: x,
            Y: y,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote earth to mud spell event: %v", err)
        }

        return err

    }

    return nil
}

func (model *CombatModel) RemoteSummonUnit(army *Army, x int, y int, unit units.Unit) error {
    if model.Remote != nil {
        event := RemoteSummonUnitEvent{
            Type: RemoteSummonUnitType,
            ArmyId: army.Id,
            X: x,
            Y: y,
            Unit: unit.GetId(),
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote earth to mud spell event: %v", err)
        }

        return err

    }

    return nil
}

func (model *CombatModel) RemoteTileTargetSpell(spell spellbook.Spell, x int, y int) error {
    if model.Remote != nil {
        event := RemoteTileTargetSpellEvent{
            Type: RemoteTileTargetSpellType,
            Spell: spell.Name,
            X: x,
            Y: y,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote earth to mud spell event: %v", err)
        }

        return err

    }

    return nil
}

func (model *CombatModel) RemoteUnitTargetSpell(target *ArmyUnit, spell spellbook.Spell, caster *ArmyUnit, army *Army) error {
    if model.Remote != nil {
        // a little ugly but this means there is no caster
        casterId := uint64(9999999)
        if caster != nil {
            casterId = caster.Id
        }

        event := RemoteUnitTargetSpellEvent{
            TargetId: target.Id,
            Type: RemoteUnitTargetSpellType,
            Spell: spell.Name,
            OverrideCost: spell.OverrideCost,
            CasterId: casterId,
            ArmyId: army.Id,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote unit target spell event: %v", err)
        }

        return err
    }

    return nil
}

func shouldAITargetUnit(unit *ArmyUnit, spell spellbook.Spell) bool {
    switch spell.Name {
        case "Healing":
            return unit.GetHealth() > 0 && float64(unit.GetHealth()) < float64(unit.GetMaxHealth()) * 4 / 5
        case "Word of Recall":
            // FIXME: figure out when its a good idea for AI to cast this
            return false
        case "Chaos Channels":
            return true
        case "Web":
            // its always ok to re-web a unit
            return true
        case "Flight":
            if unit.IsFlying() {
                return false
            }
        case "Dispel Magic True", "Dispel Magic":
            // if the unit has no enchantments or curses then no need to cast dispel magic
            if len(unit.GetEnchantments()) == 0 && len(unit.GetCurses()) == 0 {
                return false
            }
    }

    // any enchantment/curse should not be cast on a unit that already has the enchantment/curse
    enchantment := spell.GetUnitEnchantment()
    if enchantment != data.UnitEnchantmentNone {
        if unit.HasEnchantment(enchantment) {
            return false
        }

        // if the enchantment provides an ability and the unit has all those abilities then no need to cast it
        count := 0
        abilities := enchantment.Abilities()
        for _, ability := range abilities {
            if unit.HasAbility(ability.Ability) {
                count += 1
            }
        }

        // if the unit is missing abilities
        return len(abilities) == 0 || count < len(abilities)
    }

    curse := spell.GetUnitCurse()
    if curse != data.UnitEnchantmentNone {
        return !unit.HasCurse(curse)
    }

    return true
}

func (model *CombatModel) IsAttackingArmy(army *Army) bool {
    return army == model.AttackingArmy
}

func (model *CombatModel) IsDefendingArmy(army *Army) bool {
    return army == model.DefendingArmy
}

func (model *CombatModel) AnyTile(predicate func(*Tile) bool) bool {
    // don't cast if there are already tiles with fire in them on the battlefield
    for x := range model.Tiles[0] {
        for y := range model.Tiles {
            if predicate(&model.Tiles[y][x]) {
                return true
            }
        }
    }

    return false
}

// take the current situation into consideration when deciding whether to cast a spell
func (model *CombatModel) shouldAICastSpell(army *Army, spell spellbook.Spell) bool {
    switch spell.Name {
        // for now ai never tries to recall a hero
        case "Recall Hero":
            return false
        case "Wall of Fire":
            // don't cast if we are attacking, because only the defender has a town
            if model.IsAttackingArmy(army) {
                return false
            }

            if model.AnyTile(func (tile *Tile) bool {
                return tile.Fire != nil
            }) {
                return false
            }
        case "Wall of Darkness":
            // don't cast if we are attacking, because only the defender has a town
            if model.IsAttackingArmy(army) {
                return false
            }

            if model.AnyTile(func (tile *Tile) bool {
                return tile.Darkness != nil
            }) {
                return false
            }

        case "Wall of Stone":
            // don't cast if we are attacking, because only the defender has a town
            if model.IsAttackingArmy(army) {
                return false
            }

            if model.AnyTile(func (tile *Tile) bool {
                return tile.Wall != nil
            }) {
                return false
            }

        case "Mass Healing":
            for _, unit := range army.units {
                if unit.GetHealth() > 0 && float64(unit.GetHealth()) < float64(unit.GetMaxHealth()) * 4 / 5 {
                    return true
                }
            }

            return false
    }

    return true
}

func (model *CombatModel) doAiCast(spellSystem SpellSystem, army *Army) bool {
    if army.Casted {
        return false
    }

    tryCast := 40

    // if casting in a magic zone, decrease the chance of casting a spell because
    // most likely we will just waste mana
    if model.Zone.GetMagic() != data.MagicNone {
        tryCast = 10
    }

    if rand.N(100) > tryCast {
        return false
    }

    casted := false

    defendingCity := model.Zone.City != nil && model.GetTeamForArmy(army) == TeamDefender

    knownSpells := army.Player.GetKnownSpells()
    for _, i := range rand.Perm(len(knownSpells.Spells)) {
        spell := knownSpells.Spells[i]

        if !spell.Eligibility.CanCastInCombat(defendingCity) {
            continue
        }

        // FIXME: if the spell allows the caster to add mana to it (e.g. fireball) then
        // add some random amount of mana to the spell here

        spellCost := army.Player.ComputeEffectiveSpellCost(spell, false)

        minimumMana := min(army.ManaPool, int(float64(army.Player.GetMana()) / army.Range.ToFloat()))
        if minimumMana >= spellCost {

            if model.shouldAICastSpell(army, spell) {

                if spell.IsVariableCost() {
                    extraStrength := spell.Cost(false) * 4
                    for spellCost + extraStrength > minimumMana {
                        extraStrength -= 1
                    }

                    if extraStrength > 0 {
                        use := rand.N(extraStrength + 1)
                        spellCost += use
                        spell.OverrideCost = use
                    }
                }

                // try to cast this spell
                model.InvokeSpell(spellSystem, army, nil, spell, func(success bool){
                    mana := int(float64(spellCost) * army.Range.ToFloat())
                    army.ManaPool -= spellCost
                    army.Player.UseMana(mana)
                    army.Casted = true

                    model.RemoteUseMana(army, spellCost, mana)

                    casted = true

                    if success {
                        log.Info("AI cast %v with strength %v", spell.Name, spell.Cost(false))
                        spellSystem.PlaySound(spell)
                    }
                })
            }

            if army.Casted {
                break
            }
        }
    }

    return casted
}

func (model *CombatModel) DoSummoningSpell(spellSystem SpellSystem, army *Army, spell spellbook.Spell, onTarget func(int, int)){

    side := model.GetSideForPlayer(army.Player)

    allowed := func (x int, y int) bool {
        return model.IsOnSide(x, y, side) && model.canPlaceSummonedUnit(x, y)
    }

    model.DoTargetTileSpell(army, spell, allowed, func (x int, y int){
        if !allowed(x, y) {
            return
        }
        model.AddProjectile(spellSystem.CreateSummoningCircle(x, y))
        model.RemoteSummoningCircle(x, y)
        // FIXME: there should be a delay between the summoning circle appearing and when the unit appears
        onTarget(x, y)
    })
}

func (model *CombatModel) CastEnchantment(army *Army, enchantment data.CombatEnchantment, castedCallback func(bool)){
    if model.AddEnchantment(army.Player, enchantment) {
        model.Events <- &CombatEventGlobalSpell{
            Caster: army.Player,
            Magic: enchantment.Magic(),
            Name: enchantment.Name(),
        }
        model.RemoteGlobalSpell(army, enchantment.Magic(), enchantment.Name())
        model.RemoteAddArmyEnchantment(army, enchantment)
        castedCallback(true)
    } else {
        if !army.IsAI() {
            model.Events <- &CombatEventMessage{
                Message: "That combat enchantment is already in effect",
            }
        }
    }
}

func (model *CombatModel) GetHumanArmy() *Army {
    if model.AttackingArmy.Player.IsHuman() {
        return model.AttackingArmy
    } else {
        return model.DefendingArmy
    }
}

// get leadership bonus for the given team, which is some positive integer if
// there is an alive hero on the team with the leadership ability
// dont apply bonus to fantastic creatures or units that already have leadership ability
func (model *CombatModel) GetLeadershipBonus(unit *ArmyUnit) int {
    if unit.GetRace() == data.RaceFantastic {
        return 0
    }

    army := model.GetArmy(unit)
    bonus := 0
    for _, unit := range army.units {
        bonus = max(bonus, int(unit.GetAbilityValue(data.AbilityLeadership)), int(unit.GetAbilityValue(data.AbilitySuperLeadership)))
    }

    return bonus
}

func (model *CombatModel) FinalState() CombatState {

    if model.CurrentTurn >= MAX_TURNS {
        model.AddLogEvent("Combat exceeded maximum number of turns, defender wins")
        model.FinishCombat(CombatStateDefenderWin)
        return CombatStateDefenderWin
    }

    if model.AttackingArmy.Fled {
        model.flee(model.AttackingArmy)
        model.FinishCombat(CombatStateAttackerFlee)
        return CombatStateAttackerFlee
    }

    if model.DefendingArmy.Fled {
        model.flee(model.DefendingArmy)
        model.FinishCombat(CombatStateDefenderFlee)
        return CombatStateDefenderFlee
    }

    if len(model.AttackingArmy.units) == 0 {
        model.AddLogEvent("Defender wins!")
        model.FinishCombat(CombatStateDefenderWin)
        return CombatStateDefenderWin
    }

    if len(model.DefendingArmy.units) == 0 {
        model.AddLogEvent("Attacker wins!")
        model.FinishCombat(CombatStateAttackerWin)
        return CombatStateAttackerWin
    }

    return CombatStateRunning
}

func (model *CombatModel) TileIsEmpty(x int, y int) bool {
    unit := model.GetUnit(x, y)
    if unit != nil && unit.GetHealth() > 0 {
        return false
    }
    /*
    for _, unit := range combat.DefendingArmy.Units {
        if unit.Health > 0 && unit.X == x && unit.Y == y {
            return false
        }
    }

    for _, unit := range combat.AttackingArmy.Units {
        if unit.Health > 0 && unit.X == x && unit.Y == y {
            return false
        }
    }
    */

    return true
}

type CombatActionsInterface interface {
    AIUnitActionsInterface

    ExtraControl() bool
    SingleAuto() bool
}

func (model *CombatModel) HandleConfusedUnit(actions CombatActionsInterface) {
    if model.IsRemoteUnit(model.SelectedUnit) {
        return
    }

    confusedUnit := model.SelectedUnit

    // keep moving randomly until the unit is out of moves
    for confusedUnit.MovesLeft.GreaterThan(fraction.Zero()) {
        var points []image.Point
        for x := -1; x <= 1; x++ {
            for y := -1; y <= 1; y++ {
                if x == 0 && y == 0 {
                    continue
                }

                points = append(points, image.Pt(confusedUnit.X + x, confusedUnit.Y + y))
            }
        }

        moved := false
        for _, index := range rand.Perm(len(points)) {
            point := points[index]
            if model.TileIsEmpty(point.X, point.Y) && model.CanMoveTo(confusedUnit, point.X, point.Y, false) {
                path, _ := model.FindPath(confusedUnit, point.X, point.Y, false)
                path = path[1:]

                model.RemoteMove(confusedUnit, path)
                actions.MoveUnit(confusedUnit, path)

                // the unit might have died due to walking over fire
                if confusedUnit.GetHealth() == 0 {
                    return
                }

                moved = true
                break
            }
        }

        // unable to move, just quit the loop
        if !moved {
            break
        }
    }

    if model.SelectedUnit == confusedUnit {
        model.RemoteDoneTurn(model.SelectedUnit)
        model.DoneTurn()
    }
}

func (model *CombatModel) Update(spellSystem SpellSystem, actions CombatActionsInterface, actionSelect bool, actionTileX int, actionTileY int) {
    // not sure exactly where this should be
    if model.Remote != nil {
        select {
            case event := <-model.Remote.Events:
                switch event.GetType() {
                    case RemoteMoveType:
                        event := event.(*RemoteMoveEvent)
                        path := event.Path
                        id := event.Id
                        unit := model.GetUnitById(id)
                        if unit != nil {
                            actions.MoveUnit(unit, path)
                        }
                    case RemoteRangeAttackType:
                        event := event.(*RemoteRangeAttackEvent)
                        attackerId := event.AttackerId
                        defenderId := event.DefenderId
                        attacker := model.GetUnitById(attackerId)
                        defender := model.GetUnitById(defenderId)

                        if attacker != nil && defender != nil {
                            actions.RangeAttack(attacker, defender)
                        }

                    case RemoteRangeAttackWallType:
                        event := event.(*RemoteRangeAttackWallEvent)
                        unit := model.GetUnitById(event.AttackerId)
                        if unit != nil {
                           actions.RangeAttack(unit, &WallTarget{X: event.X, Y: event.Y})
                        }

                    case RemoteMeleeAttackWallType:
                        event := event.(*RemoteMeleeAttackWallEvent)
                        unit := model.GetUnitById(event.AttackerId)
                        if unit != nil {
                            actions.MeleeAttackWall(unit, event.X, event.Y)
                        }

                    case RemoteMeleeAttackType:
                        event := event.(*RemoteMeleeAttackEvent)
                        attackerId := event.AttackerId
                        defenderId := event.DefenderId
                        attacker := model.GetUnitById(attackerId)
                        defender := model.GetUnitById(defenderId)
                        if attacker != nil && defender != nil {
                            actions.MeleeAttack(attacker, defender)
                        }
                    case RemoteTeleportType:
                        event := event.(*RemoteTeleportEvent)
                        id := event.Id
                        unit := model.GetUnitById(id)
                        if unit != nil {
                            actions.Teleport(unit, event.X, event.Y, unit.HasAbility(data.AbilityMerging))
                        }
                    default:
                        model.HandleRemoteEvent(optional.Of(spellSystem), optional.Empty[AddDamageIndicators](), event)

                }
            default:
        }
    }

    if model.SelectedUnit != nil && model.SelectedUnit.ConfusionAction == ConfusionActionMoveRandomly {
        model.HandleConfusedUnit(actions)
        return
    }

    if model.SelectedUnit != nil && (model.IsAIControlled(model.SelectedUnit) || actions.SingleAuto()) {
        aiUnit := model.SelectedUnit

        aiArmy := model.GetArmy(aiUnit)

        // remote side will send an update
        if model.IsAIControlled(aiUnit) && model.IsRemoteUnit(aiUnit) {
            return
        }

        // don't let a single auto unit cast wizard spells
        if model.IsAIControlled(aiUnit) {
            casted := model.doAiCast(spellSystem, aiArmy)
            if casted {
                actions.DoProjectiles()
            }
        }

        // keep making choices until the unit runs out of moves
        for aiUnit.MovesLeft.GreaterThan(fraction.FromInt(0)) && aiUnit.GetHealth() > 0 {
            doAI(model, spellSystem, actions, aiUnit)
        }

        // the aiunit might have died by now
        if aiUnit == model.SelectedUnit {
            model.RemoteDoneTurn(aiUnit)
            model.DoneTurn()
        }

        return
    }

    // dont allow clicks into the hud area
    // also don't allow clicks into the game if the ui is showing some overlay
    if actionSelect {
        if model.TileIsEmpty(actionTileX, actionTileY) && model.CanMoveTo(model.SelectedUnit, actionTileX, actionTileY, actions.ExtraControl()) {
            if model.SelectedUnit.CanTeleport() {
                model.RemoteTeleport(model.SelectedUnit, actionTileX, actionTileY)
                actions.Teleport(model.SelectedUnit, actionTileX, actionTileY, model.SelectedUnit.HasAbility(data.AbilityMerging))
            } else {
                path, _ := model.FindPath(model.SelectedUnit, actionTileX, actionTileY, actions.ExtraControl())
                path = path[1:]
                model.RemoteMove(model.SelectedUnit, path)
                actions.MoveUnit(model.SelectedUnit, path)
            }
        } else {

           defender := model.GetUnit(actionTileX, actionTileY)
           attacker := model.SelectedUnit

           if defender != nil {
               // try a ranged attack first
               if model.withinArrowRange(attacker, defender) && model.canRangeAttack(attacker, defender) {
                   model.RemoteRangeAttack(attacker, defender)
                   actions.RangeAttack(attacker, defender)
               // then fall back to melee
               } else if model.withinMeleeRange(attacker, defender) && model.canMeleeAttack(attacker, defender, true){
                   model.RemoteMeleeAttack(attacker, defender)
                   actions.MeleeAttack(attacker, defender)
                   attacker.Paths = make(map[image.Point]pathfinding.Path)
               }
           } else if attacker.GetRangedAttacks() > 0 && attacker.CanDestroyWallsRangedAttack() && model.ContainsWall(actionTileX, actionTileY) {
               model.RemoteRangeAttackWall(attacker, actionTileX, actionTileY)
               actions.RangeAttack(attacker, &WallTarget{X: actionTileX, Y: actionTileY})
           } else if attacker.GetMeleeAttackPower() > 0 && attacker.HasAbility(data.AbilityWallCrusher) && model.ContainsWall(actionTileX, actionTileY) && computeTileDistance(attacker.X, attacker.Y, actionTileX, actionTileY) == 1 {
               model.RemoteMeleeAttackWall(attacker, actionTileX, actionTileY)
               actions.MeleeAttackWall(attacker, actionTileX, actionTileY)
           }
       }
    }

    // the unit died or is out of moves
    if model.SelectedUnit != nil && (model.SelectedUnit.GetHealth() <= 0 || model.SelectedUnit.MovesLeft.LessThanEqual(fraction.FromInt(0))) {
        model.RemoteDoneTurn(model.SelectedUnit)
        model.DoneTurn()
    }
}

func (model *CombatModel) HandleRemoteEvent(spellSystem optional.Optional[SpellSystem], damageIndicators optional.Optional[AddDamageIndicators], event RemoteEvent) {
    switch event.GetType() {
        case RemoteDoneTurnType:
            event := event.(*RemoteDoneTurnEvent)
            id := event.Id
            unit := model.GetUnitById(id)
            if unit != nil {
                model.DoneTurn()
            }
        case RemoteNextUnitType:
            event := event.(*RemoteNextUnitEvent)
            unit := model.GetUnitById(event.Id)
            if unit != nil {
                model.NextUnit()
            }
        case RemoteDamageType:
            event := event.(*RemoteDamageEvent)
            unit := model.GetUnitById(event.Id)
            if unit != nil {
                unit.TakeDamage(event.Damage, event.DamageKind)
            }
        case RemoteHealType:
            event := event.(*RemoteHealEvent)
            unit := model.GetUnitById(event.Id)
            if unit != nil {
                unit.Heal(event.Heal)
            }
        case RemoteSyncType:
            model.Synchronization -= 1

        case RemoteKillUnitType:
            event := event.(*RemoteKillUnitEvent)
            unit := model.GetUnitById(event.Id)
            if unit != nil {
                model.doKillUnit(unit)
                if unit == model.SelectedUnit {
                    model.DoneTurn()
                }
            }
        case RemoteUnitCastSpellType:
            event := event.(*RemoteUnitCastSpellEvent)
            unit := model.GetUnitById(event.Id)
            if unit != nil {
                spell := model.AllSpells.FindByName(event.Spell)
                if spell.Valid() {
                    spell.OverrideCost = event.OverrideCost
                    model.doUnitCast(unit, spell)
                }
            }

        case RemoteConfusionActionType:
            event := event.(*RemoteConfusionActionEvent)
            unit := model.GetUnitById(event.Id)
            if unit != nil {
                unit.ConfusionAction = event.Action
            }

        case RemoteCurseUnitType:
            event := event.(*RemoteCurseUnitEvent)

            unit := model.GetUnitById(event.Id)
            curse := event.Curse
            if unit != nil {
                model.ApplyCurse(unit, curse)
            }

        case RemoteUseManaType:
            event := event.(*RemoteUseManaEvent)
            army := model.GetArmyById(event.ArmyId)
            if army != nil {
                army.ManaPool = max(0, army.ManaPool - event.Skill)
                army.Player.UseMana(event.Mana)
            }

        case RemoteUnitCastSkillType:
            event := event.(*RemoteUnitCastSkillEvent)
            unit := model.GetUnitById(event.Id)
            if unit != nil {
                unit.CastingSkill = max(0, unit.CastingSkill + float32(event.Delta))
            }
        case RemoteUnitMovesLeftType:
            event := event.(*RemoteUnitMovesLeftEvent)
            unit := model.GetUnitById(event.Id)
            if unit != nil {
                unit.MovesLeft = event.Moves
            }

        case RemoteCreateMagicVortexType:
            event := event.(*RemoteCreateMagicVortexEvent)
            spellSystem.With(func (spellSystem SpellSystem) {
                vortex := spellSystem.CreateMagicVortex(event.Team, event.X, event.Y)
                vortex.Id = model.NextMagicVortexId()
                model.MagicVortexes = append(model.MagicVortexes, vortex)
            })

        case RemoteCounterMagicType:
            event := event.(*RemoteCounterMagicEvent)
            army := model.GetArmyById(event.ArmyId)
            army.CounterMagic = event.Value

        case RemoteCastingSkillPowerType:
            event := event.(*RemoteCastingSkillPowerEvent)
            if army := model.GetArmyById(event.ArmyId); army != nil {
                army.addCastingSkillPower(event.Power)
            }

        case RemoteAnimateDeadUnitType:
            event := event.(*RemoteAnimateDeadUnitEvent)

            army := model.GetArmyById(event.ArmyId)
            unit := model.GetKilledUnitById(event.UnitId)

            if army != nil && unit != nil {
                model.doAnimateDeadUnit(army, unit, event.X, event.Y)
            }

        case RemoteCreateLightningBoltType:
            event := event.(*RemoteCreateLightningBoltEvent)

            unit := model.GetUnitById(event.Id)

            if unit != nil {
                spellSystem.With(func (spellSystem SpellSystem) {
                    // create a projectile that has no effect
                    // the remote side will produce a projectile that causes damage
                    projectile := spellSystem.CreateLightningBoltProjectile(unit, 0)
                    projectile.Effect = model.createRemoteProjectileEffect(func (_ *ArmyUnit) {})
                    model.AddProjectile(projectile)
                })
            }

        case RemoteSummoningCircleType:
            event := event.(*RemoteSummoningCircleEvent)
            spellSystem.With(func (spellSystem SpellSystem) {
                model.AddProjectile(spellSystem.CreateSummoningCircle(event.X, event.Y))
            })

        case RemoteSummonUnitType:
            event := event.(*RemoteSummonUnitEvent)
            army := model.GetArmyById(event.ArmyId)
            if army != nil {
                unit := units.GetUnitById(event.Unit)
                if !unit.IsNone() {
                    model.summonUnit(army, event.X, event.Y, unit, units.FacingDown, true)
                } else {
                    log.Error("Remote summon unit event with invalid unit id %v", event.Unit)
                }
            }

        case RemoteTileTargetSpellType:
            event := event.(*RemoteTileTargetSpellEvent)
            spellSystem.With(func (spellSystem SpellSystem) {
                spell := model.AllSpells.FindByName(event.Spell)
                model.doTileTargetSpell(spellSystem, spell, event.X, event.Y)
            })

        case RemoteRaiseDeadUnitType:
            event := event.(*RemoteRaiseDeadUnitEvent)

            army := model.GetArmyById(event.ArmyId)
            unit := army.GetKilledUnitById(event.UnitId)
            if unit != nil {
                army.RaiseDeadUnit(unit, event.X, event.Y)
                model.setTileUnit(event.X, event.Y, unit)
            }

        case RemoteGlobalSpellType:
            event := event.(*RemoteGlobalSpellEvent)

            army := model.GetArmyById(event.Army)

            combatEvent := CombatEventGlobalSpell{
                Caster: army.Player,
                Magic: event.Magic,
                Name: event.Name,
            }

            select {
                case model.Events <- &combatEvent:
                default:
            }

        case RemoteEnchantmentUnitType:
            event := event.(*RemoteEnchantmentUnitEvent)
            unit := model.GetUnitById(event.Id)
            enchantment := event.Enchantment
            if unit != nil {
                unit.AddEnchantment(enchantment)
            }

        case RemoteRemoveArmyEnchantmentType:
            event := event.(*RemoteRemoveArmyEnchantmentEvent)
            army := model.GetArmyById(event.ArmyId)
            enchantment := event.Enchantment
            army.RemoveEnchantment(enchantment)

        case RemoteAddArmyEnchantmentType:
            event := event.(*RemoteAddArmyEnchantmentEvent)
            army := model.GetArmyById(event.ArmyId)
            enchantment := event.Enchantment
            army.AddEnchantment(enchantment)

        case RemoteRemoveUnitEnchantmentType:
            event := event.(*RemoteRemoveUnitEnchantmentEvent)

            unit := model.GetUnitById(event.Id)
            enchantment := event.Enchantment

            if unit != nil {
                unit.RemoveEnchantment(enchantment)
            }

        case RemoteDestroyWallType:
            event := event.(*RemoteDestroyWallEvent)
            model.DestroyWall(event.X, event.Y)

        case RemoteRemoveUnitCurseType:
            event := event.(*RemoteRemoveUnitCurseEvent)

            unit := model.GetUnitById(event.Id)
            curse := event.Curse

            if unit != nil {
                unit.RemoveCurse(curse)
            }
        case RemoteRemoveUnitType:
            event := event.(*RemoteRemoveUnitEvent)
            unit := model.GetUnitById(event.Id)

            if unit != nil {
                model.doRemoveUnit(unit)
            }

        case RemoteSetRangedAttacksType:
            event := event.(*RemoteSetRangedAttacksEvent)
            unit := model.GetUnitById(event.Id)
            attacks := event.Attacks

            if unit != nil {
                unit.SetRangedAttacks(attacks)
            }

        case RemoteSwitchTeamsType:
            event := event.(*RemoteSwitchTeamsEvent)
            unit := model.GetUnitById(event.Id)

            if unit != nil {
                model.SwitchTeams(unit)
            }

        case RemoteCreateWallType:
            event := event.(*RemoteCreateWallEvent)
            switch event.Kind {
                case RemoteWallFire:
                    model.Events <- &CombatCreateWallOfFire{}
                case RemoteWallDarkness:
                    model.Events <- &CombatCreateWallOfDarkness{}
            }

        case RemoteUnitTargetSpellType:
            spellSystem.With(func (spellSystem SpellSystem) {
                event := event.(*RemoteUnitTargetSpellEvent)
                unit := model.GetUnitById(event.TargetId)
                if unit != nil {
                    spell := model.AllSpells.FindByName(event.Spell)
                    if spell.Valid() {
                        spell.OverrideCost = event.OverrideCost

                        army := model.GetArmyById(event.ArmyId)
                        caster := model.GetUnitById(event.CasterId)

                        model.doUnitTargetSpell(spellSystem, unit, spell, caster, army)
                    }
                }
            })
        case RemoteProjectileFinishedType:
            model.RemoteProjectiles -= 1
        case RemoteDamageIndicatorType:
            event := event.(*RemoteDamageIndicatorEvent)
            unit := model.GetUnitById(event.Id)
            if unit != nil {
                damageIndicators.With(func(damageIndicators AddDamageIndicators) {
                    damageIndicators.AddDamageIndicator(unit, event.Damage)
                })
            }
    }
}

func (model *CombatModel) RemoteSetRangedAttacks(unit *ArmyUnit, attacks int) error {
    if model.Remote != nil {
        event := RemoteSetRangedAttacksEvent{
            Type: RemoteSetRangedAttacksType,
            Id: unit.Id,
            Attacks: attacks,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote set ranged attacks event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteRemoveUnit(unit *ArmyUnit) error {
    if model.Remote != nil {
        event := RemoteRemoveUnitEvent{
            Type: RemoteRemoveUnitType,
            Id: unit.Id,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote remove unit event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteKillUnit(unit *ArmyUnit) error {
    if model.Remote != nil {
        event := RemoteKillUnitEvent{
            Type: RemoteKillUnitType,
            Id: unit.Id,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote kill unit event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteNextUnit(unit *ArmyUnit) error {
    if model.Remote != nil {
        event := RemoteNextUnitEvent{
            Type: RemoteNextUnitType,
            Id: unit.Id,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote done turn event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteDoneTurn(unit *ArmyUnit) error {
    if model.Remote != nil {
        event := RemoteDoneTurnEvent{
            Type: RemoteDoneTurnType,
            Id: unit.Id,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote done turn event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteMeleeAttack(attacker *ArmyUnit, defender *ArmyUnit) error {
    if model.Remote != nil {
        event := RemoteMeleeAttackEvent{
            Type: RemoteMeleeAttackType,
            AttackerId: attacker.Id,
            DefenderId: defender.Id,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote melee attack event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteMeleeAttackWall(attacker *ArmyUnit, x int, y int) error {
    if model.Remote != nil {
        event := RemoteMeleeAttackWallEvent{
            Type: RemoteMeleeAttackWallType,
            AttackerId: attacker.Id,
            X: x,
            Y: y,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote range attack event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteRangeAttackWall(attacker *ArmyUnit, x int, y int) error {
    if model.Remote != nil {
        event := RemoteRangeAttackWallEvent{
            Type: RemoteRangeAttackWallType,
            AttackerId: attacker.Id,
            X: x,
            Y: y,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote range attack event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteRangeAttack(attacker *ArmyUnit, defender *ArmyUnit) error {
    if model.Remote != nil {
        event := RemoteRangeAttackEvent{
            Type: RemoteRangeAttackType,
            AttackerId: attacker.Id,
            DefenderId: defender.Id,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote range attack event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteFinishMeleeAttack() error {
    if model.Remote != nil {
        event := RemoteFinishMeleeAttackEvent{
            Type: RemoteFinishMeleeAttackType,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote melee finish event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteDamageIndicator(unit *ArmyUnit, damage int) error {
    if model.Remote != nil {
        event := RemoteDamageIndicatorEvent{
            Id: unit.Id,
            Type: RemoteDamageIndicatorType,
            Damage: damage,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote damage indicator event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteCastingSkillPower(army *Army, power int) error {
    if model.Remote != nil {
        event := RemoteCastingSkillPowerEvent{
            Type: RemoteCastingSkillPowerType,
            ArmyId: army.Id,
            Power: power,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote casting skill power event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteHeal(unit *ArmyUnit, heal int) error {
    if model.Remote != nil {
        event := RemoteHealEvent{
            Id: unit.Id,
            Type: RemoteHealType,
            Heal: heal,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote damage event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteSwitchTeams(unit *ArmyUnit) error {
    if model.Remote != nil {
        event := RemoteSwitchTeamsEvent{
            Id: unit.Id,
            Type: RemoteSwitchTeamsType,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote switch teams event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteRemoveCurse(unit *ArmyUnit, curse data.UnitEnchantment) error {
    if model.Remote != nil {
        event := RemoteRemoveUnitCurseEvent{
            Id: unit.Id,
            Type: RemoteRemoveUnitCurseType,
            Curse: curse,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote remove curse event: %v", err)
        }

        return err

    }

    return nil
}

func (model *CombatModel) RemoteAddArmyEnchantment(army *Army, enchantment data.CombatEnchantment) error {
    if model.Remote != nil {
        event := RemoteAddArmyEnchantmentEvent{
            Type: RemoteAddArmyEnchantmentType,
            Enchantment: enchantment,
            ArmyId: army.Id,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote remove enchantment event: %v", err)
        }

        return err
    }

    return nil
}

// set counter magic value of army
func (model *CombatModel) RemoteCounterMagic(army *Army, value int) error {
    if model.Remote != nil {
        event := RemoteCounterMagicEvent{
            Type: RemoteCounterMagicType,
            ArmyId: army.Id,
            Value: value,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote remove enchantment event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteRemoveEnchantmentArmy(army *Army, enchantment data.CombatEnchantment) error {
    if model.Remote != nil {
        event := RemoteRemoveArmyEnchantmentEvent{
            Type: RemoteRemoveArmyEnchantmentType,
            Enchantment: enchantment,
            ArmyId: army.Id,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote remove enchantment event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteRemoveEnchantment(unit *ArmyUnit, enchantment data.UnitEnchantment) error {
    if model.Remote != nil {
        event := RemoteRemoveUnitEnchantmentEvent{
            Id: unit.Id,
            Type: RemoteRemoveUnitEnchantmentType,
            Enchantment: enchantment,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote remove enchantment event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteEnchantment(unit *ArmyUnit, enchantment data.UnitEnchantment) error {
    if model.Remote != nil {
        event := RemoteEnchantmentUnitEvent{
            Id: unit.Id,
            Type: RemoteEnchantmentUnitType,
            Enchantment: enchantment,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote curse event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteRaiseDeadUnit(army *Army, unit *ArmyUnit, x int, y int) error {
    if model.Remote != nil {
        event := RemoteRaiseDeadUnitEvent{
            Type: RemoteRaiseDeadUnitType,
            UnitId: unit.Id,
            ArmyId: army.Id,
            X: x,
            Y: y,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote curse event: %v", err)
        }

        return err
    }

    return nil
}


func (model *CombatModel) RemoteCreateLightningBolt(unit *ArmyUnit) error {
    if model.Remote != nil {
        event := RemoteCreateLightningBoltEvent{
            Type: RemoteCreateLightningBoltType,
            Id: unit.Id,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote curse event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteAnimateDeadUnit(army *Army, killedUnit *ArmyUnit, x int, y int) error {
    if model.Remote != nil {
        event := RemoteAnimateDeadUnitEvent{
            Type: RemoteAnimateDeadUnitType,
            UnitId: killedUnit.Id,
            ArmyId: army.Id,
            X: x,
            Y: y,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote curse event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteUnitMovesLeft(unit *ArmyUnit, moves fraction.Fraction) error {
    if model.Remote != nil {
        event := RemoteUnitMovesLeftEvent{
            Type: RemoteUnitMovesLeftType,
            Id: unit.Id,
            Moves: moves,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote curse event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteUseMana(army *Army, skill int, mana int) error {
    if model.Remote != nil {
        event := RemoteUseManaEvent{
            Type: RemoteUseManaType,
            ArmyId: army.Id,
            Skill: mana,
            Mana: mana,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote curse event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteUnitCastSkill(unit *ArmyUnit, delta int) error {
    if model.Remote != nil {
        event := RemoteUnitCastSkillEvent{
            Type: RemoteUnitCastSkillType,
            Id: unit.Id,
            Delta: delta,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote curse event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteCreateMagicVortex(team Team, x int, y int) error {
    if model.Remote != nil {
        event := RemoteCreateMagicVortexEvent{
            Type: RemoteCreateMagicVortexType,
            Team: team,
            X: x,
            Y: y,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote curse event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteMagicVortexFinished(vortex *MagicVortex) error {
    if model.Remote != nil {
        event := RemoteMagicVortexFinishedEvent{
            Type: RemoteMagicVortexFinishedType,
            VortexId: vortex.Id,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote curse event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteMoveMagicVortex(vortex *MagicVortex, path pathfinding.Path) error {
    if model.Remote != nil {
        event := RemoteMagicVortexMoveEvent{
            Type: RemoteMagicVortexMoveType,
            VortexId: vortex.Id,
            Path: path,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote curse event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteConfusionAction(unit *ArmyUnit, action ConfusionAction) error {
    if model.Remote != nil {
        event := RemoteConfusionActionEvent{
            Type: RemoteConfusionActionType,
            Id: unit.Id,
            Action: action,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote curse event: %v", err)
        }

        return err
    }

    return nil

}

func (model *CombatModel) RemoteWallOfFireDamageDone(unit *ArmyUnit) error {
    if model.Remote != nil {
        event := RemoteWallOfFireDamageDoneEvent{
            Type: RemoteWallOfFireDamageDoneType,
            Id: unit.Id,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote curse event: %v", err)
        }

        return err
    }

    return nil

}

func (model *CombatModel) RemoteCurse(unit *ArmyUnit, curse data.UnitEnchantment) error {
    if model.Remote != nil {
        event := RemoteCurseUnitEvent{
            Id: unit.Id,
            Type: RemoteCurseUnitType,
            Curse: curse,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote curse event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteCreateWall(kind RemoteWallKind) error {
    if model.Remote != nil {
        event := RemoteCreateWallEvent{
            Type: RemoteCreateWallType,
            Kind: kind,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote wall event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteDamage(unit *ArmyUnit, kind DamageType, damage int) error {
    if model.Remote != nil {
        event := RemoteDamageEvent{
            Id: unit.Id,
            Type: RemoteDamageType,
            DamageKind: kind,
            Damage: damage,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote damage event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteTeleport(unit *ArmyUnit, x int, y int) error {
    // send teleport event to remote side
    if model.Remote != nil {
        event := RemoteTeleportEvent{
            Id: unit.Id,
            Type: RemoteTeleportType,
            X: x,
            Y: y,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote teleport event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) RemoteMove(unit *ArmyUnit, path pathfinding.Path) error {
    if model.Remote != nil {
        event := RemoteMoveEvent{
            Id: unit.Id,
            Type: RemoteMoveType,
            Path: path,
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote move event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) ApplyCurse(unit *ArmyUnit, curse data.UnitEnchantment) {
    switch curse {
        case data.UnitCurseWeb:
            unit.AddCurse(data.UnitCurseWeb)
            unit.WebHealth = 12
        default:
            unit.AddCurse(curse)
    }
}

type AddDamageIndicators interface {
    AddDamageIndicator(unit *ArmyUnit, damage int)
}

func (model *CombatModel) CreateBanishProjectileEffect(reduceResistance int, damageIndicator AddDamageIndicators) func (*ArmyUnit) {
    return model.createRemoteProjectileEffect(func (unit *ArmyUnit){
        if unit.HasEnchantment(data.UnitEnchantmentSpellLock) {
            return
        }

        resistance := GetResistanceFor(unit, data.SorceryMagic) - reduceResistance - 3
        damage := 0

        for range unit.Figures() {
            if rand.N(10) + 1 > resistance {
                damage += unit.Unit.GetHitPoints()
            }
        }

        damageIndicator.AddDamageIndicator(unit, damage)
        model.RemoteDamageIndicator(unit, damage)
        unit.TakeDamage(damage, DamageIrreversable)
        model.RemoteDamage(unit, DamageIrreversable, damage)
        if unit.GetHealth() <= 0 {
            model.KillUnit(unit)
        }
    })

}

func (model *CombatModel) CreateMindStormProjectileEffect() func (*ArmyUnit) {
    return model.createRemoteProjectileEffect(func (target *ArmyUnit){
        model.ApplyCurse(target, data.UnitCurseMindStorm)
        model.RemoteCurse(target, data.UnitCurseMindStorm)
    })
}

func (model *CombatModel) CreateIceBoltProjectileEffect(strength int, damageIndicator AddDamageIndicators) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        hurt, _ := ApplyDamage(unit, []int{ComputeRoll(strength, 30)}, units.DamageCold, DamageSourceSpell, DamageModifiers{Magic: data.NatureMagic})
        model.RemoteDamage(unit, DamageNormal, hurt)
        damageIndicator.AddDamageIndicator(unit, hurt)
        model.RemoteDamageIndicator(unit, hurt)
        if unit.GetHealth() <= 0 {
            model.KillUnit(unit)
        }
    })
}

func (model *CombatModel) CreateFireBoltProjectileEffect(strength int, damageIndicator AddDamageIndicators) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        fireDamage, _ := ApplyDamage(unit, []int{ComputeRoll(strength, 30)}, units.DamageFire, DamageSourceSpell, DamageModifiers{Magic: data.ChaosMagic})
        model.RemoteDamage(unit, DamageNormal, fireDamage)
        damageIndicator.AddDamageIndicator(unit, fireDamage)
        model.RemoteDamageIndicator(unit, fireDamage)

        model.AddLogEvent(fmt.Sprintf("Firebolt hits %v for %v damage", unit.Unit.GetName(), fireDamage))
        if unit.GetHealth() <= 0 {
            model.AddLogEvent(fmt.Sprintf("%v %v is killed", unit.Unit.GetRace(), unit.Unit.GetName()))
            model.KillUnit(unit)
        }
    })
}

func (model *CombatModel) CreateFireballProjectileEffect(strength int, damageIndicator AddDamageIndicators) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        hurt := model.ApplyImmolationDamage(unit, strength)
        damageIndicator.AddDamageIndicator(unit, hurt)
        model.RemoteDamageIndicator(unit, hurt)
        if unit.GetHealth() <= 0 {
            model.KillUnit(unit)
        }
    })
}

func (model *CombatModel) CreateStarFiresProjectileEffect(damageIndicator AddDamageIndicators) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        hurt, _ := ApplyDamage(unit, []int{ComputeRoll(15, 30)}, units.DamageRangedMagical, DamageSourceSpell, DamageModifiers{})
        model.RemoteDamage(unit, DamageNormal, hurt)
        damageIndicator.AddDamageIndicator(unit, hurt)
        model.RemoteDamageIndicator(unit, hurt)
        if unit.GetHealth() <= 0 {
            model.KillUnit(unit)
        }
    })
}

func (model *CombatModel) CreateDispelEvilProjectileEffect(damageIndicator AddDamageIndicators, reduceResistance int) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        if unit.HasEnchantment(data.UnitEnchantmentSpellLock) {
            return
        }

        modifier := 4
        if unit.Unit.IsUndead() {
            modifier = 9
        }

        defenderResistance := GetResistanceFor(unit, data.LifeMagic) - modifier - reduceResistance
        damage := 0
        for range unit.Figures() {
            if rand.N(10)+1 > defenderResistance {
                damage += unit.Unit.GetHitPoints()
            }
        }

        damageIndicator.AddDamageIndicator(unit, damage)
        model.RemoteDamageIndicator(unit, damage)
        unit.TakeDamage(damage, DamageIrreversable)
        model.RemoteDamage(unit, DamageIrreversable, damage)
        if unit.GetHealth() <= 0 {
            model.KillUnit(unit)
        }
    })
}

func (model *CombatModel) CreatePsionicBlastProjectileEffect(strength int, damageIndicator AddDamageIndicators) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        _ = strength // strength currently unused; damage is fixed by spell rules
        hurt, _ := ApplyDamage(unit, []int{ComputeRoll(15, 30)}, units.DamageRangedMagical, DamageSourceSpell, DamageModifiers{Magic: data.SorceryMagic})
        model.RemoteDamage(unit, DamageNormal, hurt)
        damageIndicator.AddDamageIndicator(unit, hurt)
        model.RemoteDamageIndicator(unit, hurt)
        if unit.GetHealth() <= 0 {
            model.KillUnit(unit)
        }
    })
}

func (model *CombatModel) CreateDoomBoltProjectileEffect(damageIndicator AddDamageIndicators) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        damage := 10

        unit.TakeDamage(damage, DamageNormal)
        model.RemoteDamage(unit, DamageNormal, damage)
        damageIndicator.AddDamageIndicator(unit, damage)
        model.RemoteDamageIndicator(unit, damage)
        if unit.GetHealth() <= 0 {
            model.KillUnit(unit)
        }
    })
}

func (model *CombatModel) CreateLightningBoltProjectileEffect(strength int, damageIndicator AddDamageIndicators) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        hurt, _ := ApplyDamage(unit, []int{ComputeRoll(strength, 30)}, units.DamageRangedMagical, DamageSourceSpell, DamageModifiers{ArmorPiercing: true, Magic: data.ChaosMagic})
        model.RemoteDamage(unit, DamageNormal, hurt)
        damageIndicator.AddDamageIndicator(unit, hurt)
        model.RemoteDamageIndicator(unit, hurt)
        if unit.GetHealth() <= 0 {
            model.KillUnit(unit)
        }
    })
}

func applyWarpLightningDamage(unit UnitDamage, roll func(strength, chance int) int) int {
    damage := 0
    // Resolve the strongest bolt first. Each bolt has its own defense rolls.
    for strength := 10; strength > 0; strength-- {
        hurt, _ := ApplyDamage(unit, []int{roll(strength, 30)}, units.DamageRangedMagical, DamageSourceSpell, DamageModifiers{ArmorPiercing: true, Magic: data.ChaosMagic})
        damage += hurt
    }
    return damage
}

func (model *CombatModel) CreateWarpLightningProjectileEffect(damageIndicator AddDamageIndicators) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        damage := applyWarpLightningDamage(unit, ComputeRoll)
        model.RemoteDamage(unit, DamageNormal, damage)

        damageIndicator.AddDamageIndicator(unit, damage)
        model.RemoteDamageIndicator(unit, damage)
        if unit.GetHealth() <= 0 {
            model.KillUnit(unit)
        }
    })
}

func (army *Army) addCastingSkillPower(power int) {
    before := army.Player.ComputeCastingSkill()
    army.Player.AddCastingSkillPower(power)
    // Only newly unlocked skill is available immediately. It still costs mana to use.
    army.ManaPool += army.Player.ComputeCastingSkill() - before
}

func (model *CombatModel) CreateLifeDrainProjectileEffect(reduceResistance int, player ArmyPlayer, unitCaster *ArmyUnit, damageIndicator AddDamageIndicators) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        resistance := GetResistanceFor(unit, data.LifeMagic) - reduceResistance
        damage := rand.N(10) + 1 - resistance
        if damage > 0 {
            unit.TakeDamage(damage, DamageUndead)
            model.RemoteDamage(unit, DamageUndead, damage)
            damageIndicator.AddDamageIndicator(unit, damage)
            model.RemoteDamageIndicator(unit, damage)
            if unitCaster != nil {
                unitCaster.Heal(damage)
                model.RemoteHeal(unitCaster, damage)
            } else {
                army := model.GetArmyForPlayer(player)
                power := damage * 3
                army.addCastingSkillPower(power)
                model.RemoteCastingSkillPower(army, power)
            }

            if unit.GetHealth() <= 0 {
                model.KillUnit(unit)
            }
        }
    })
}

func (model *CombatModel) CreateFlameStrikeProjectileEffect(damageIndicator AddDamageIndicators) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        hurt := model.ApplyImmolationDamage(unit, 15)
        damageIndicator.AddDamageIndicator(unit, hurt)
        model.RemoteDamageIndicator(unit, hurt)
        if unit.GetHealth() <= 0 {
            model.KillUnit(unit)
        }
    })
}

func (model *CombatModel) CreateRecallHeroProjectileEffect() func(*ArmyUnit) {
    return func(unit *ArmyUnit) {
        model.RecallUnit(unit)
    }
}

func (model *CombatModel) CreateHealingProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.Heal(5)
        model.RemoteHeal(unit, 5)
    })
}

func (model *CombatModel) CreateHeroismProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentHeroism)
        model.RemoteEnchantment(unit, data.UnitEnchantmentHeroism)
    })
}

func (model *CombatModel) CreateHolyArmorProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentHolyArmor)
        model.RemoteEnchantment(unit, data.UnitEnchantmentHolyArmor)
    })
}

func (model *CombatModel) CreateInvulnerabilityProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentInvulnerability)
        model.RemoteEnchantment(unit, data.UnitEnchantmentInvulnerability)
    })
}

func (model *CombatModel) CreateLionHeartProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentLionHeart)
        model.RemoteEnchantment(unit, data.UnitEnchantmentLionHeart)
    })
}

func (model *CombatModel) CreateTrueSightProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentTrueSight)
        model.RemoteEnchantment(unit, data.UnitEnchantmentTrueSight)
    })
}

func (model *CombatModel) CreateElementalArmorProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentElementalArmor)
        model.RemoteEnchantment(unit, data.UnitEnchantmentElementalArmor)
    })
}

func (model *CombatModel) CreateGiantStrengthProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentGiantStrength)
        model.RemoteEnchantment(unit, data.UnitEnchantmentGiantStrength)
    })
}

func (model *CombatModel) CreateIronSkinProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentIronSkin)
        model.RemoteEnchantment(unit, data.UnitEnchantmentIronSkin)
    })
}

func (model *CombatModel) CreateStoneSkinProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentStoneSkin)
        model.RemoteEnchantment(unit, data.UnitEnchantmentStoneSkin)
    })
}

func (model *CombatModel) CreateRegenerationProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentRegeneration)
        model.RemoteEnchantment(unit, data.UnitEnchantmentRegeneration)
    })
}

func (model *CombatModel) CreateResistElementsProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentResistElements)
        model.RemoteEnchantment(unit, data.UnitEnchantmentResistElements)
    })
}

func (model *CombatModel) CreateRighteousnessProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentRighteousness)
        model.RemoteEnchantment(unit, data.UnitEnchantmentRighteousness)
    })
}

func (model *CombatModel) CreateHolyWeaponProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentHolyWeapon)
        model.RemoteEnchantment(unit, data.UnitEnchantmentHolyWeapon)
    })
}

func (model *CombatModel) CreateFlightProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentFlight)
        model.RemoteEnchantment(unit, data.UnitEnchantmentFlight)
    })
}

func (model *CombatModel) CreateGuardianWindProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentGuardianWind)
        model.RemoteEnchantment(unit, data.UnitEnchantmentGuardianWind)
    })
}

func (model *CombatModel) CreateHasteProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentHaste)
        model.RemoteEnchantment(unit, data.UnitEnchantmentHaste)
    })
}

func (model *CombatModel) CreateInvisibilityProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentInvisibility)
        model.RemoteEnchantment(unit, data.UnitEnchantmentInvisibility)
    })
}

func (model *CombatModel) CreateMagicImmunityProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentMagicImmunity)
        model.RemoteEnchantment(unit, data.UnitEnchantmentMagicImmunity)
    })
}

func (model *CombatModel) CreateResistMagicProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentResistMagic)
        model.RemoteEnchantment(unit, data.UnitEnchantmentResistMagic)
    })
}

func (model *CombatModel) CreateSpellLockProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentSpellLock)
        model.RemoteEnchantment(unit, data.UnitEnchantmentSpellLock)
    })
}

func (model *CombatModel) CreateEldritchWeaponProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentEldritchWeapon)
        model.RemoteEnchantment(unit, data.UnitEnchantmentEldritchWeapon)
    })
}

func (model *CombatModel) CreateFlameBladeProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentFlameBlade)
        model.RemoteEnchantment(unit, data.UnitEnchantmentFlameBlade)
    })
}

func (model *CombatModel) CreateImmolationProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentImmolation)
        model.RemoteEnchantment(unit, data.UnitEnchantmentImmolation)
    })
}

func (model *CombatModel) CreateBerserkProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentBerserk)
        model.RemoteEnchantment(unit, data.UnitEnchantmentBerserk)
    })
}

func (model *CombatModel) CreateCloakOfFearProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentCloakOfFear)
        model.RemoteEnchantment(unit, data.UnitEnchantmentCloakOfFear)
    })
}

func (model *CombatModel) CreateWraithFormProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentWraithForm)
        model.RemoteEnchantment(unit, data.UnitEnchantmentWraithForm)
    })
}

func (model *CombatModel) CreateChaosChannelsProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        choices := []data.UnitEnchantment{
            data.UnitEnchantmentChaosChannelsDemonSkin,
            data.UnitEnchantmentChaosChannelsDemonWings,
            data.UnitEnchantmentChaosChannelsFireBreath,
        }

        for _, i := range rand.Perm(len(choices)) {
            choice := choices[i]
            if unit.HasEnchantment(choice) {
                continue
            }

            if choice == data.UnitEnchantmentChaosChannelsDemonWings {
                if unit.IsFlying() {
                    continue
                }
            }

            unit.Unit.AddEnchantment(choice)
            model.RemoteEnchantment(unit, choice)
            break
        }
    })
}

func (model *CombatModel) CreateBlessProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.AddEnchantment(data.UnitEnchantmentBless)
        model.RemoteEnchantment(unit, data.UnitEnchantmentBless)
    })
}

func (model *CombatModel) CreateWeaknessProjectileEffect(reduceResistance int) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        if rand.N(10)+1 > GetResistanceFor(unit, data.DeathMagic)-2 - reduceResistance {
            model.ApplyCurse(unit, data.UnitCurseWeakness)
            model.RemoteCurse(unit, data.UnitCurseWeakness)
        }
    })
}

func (model *CombatModel) CreateBlackSleepProjectileEffect(reduceResistance int) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        if rand.N(10)+1 > GetResistanceFor(unit, data.DeathMagic)-2 - reduceResistance {
            model.ApplyCurse(unit, data.UnitCurseBlackSleep)
            model.RemoteCurse(unit, data.UnitCurseBlackSleep)
        }
    })
}

func (model *CombatModel) CreateVertigoProjectileEffect(reduceResistance int) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        if rand.N(10)+1 > GetResistanceFor(unit, data.SorceryMagic) - reduceResistance {
            model.ApplyCurse(unit, data.UnitCurseVertigo)
            model.RemoteCurse(unit, data.UnitCurseVertigo)
        }
    })
}

func (model *CombatModel) CreateShatterProjectileEffect(reduceResistance int) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        if rand.N(10)+1 > GetResistanceFor(unit, data.ChaosMagic) - reduceResistance {
            model.ApplyCurse(unit, data.UnitCurseShatter)
            model.RemoteCurse(unit, data.UnitCurseShatter)
        }
    })
}

func (model *CombatModel) CreateWarpCreatureProjectileEffect(reduceResistance int) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        if rand.N(10)+1 > GetResistanceFor(unit, data.ChaosMagic)-1 - reduceResistance {
            choices := set.NewSet(data.UnitCurseWarpCreatureMelee, data.UnitCurseWarpCreatureDefense, data.UnitCurseWarpCreatureResistance)
            choices.RemoveMany(unit.GetCurses()...)

            if choices.Size() > 0 {
                values := choices.Values()
                use := values[rand.N(len(values))]
                model.ApplyCurse(unit, use)
                model.RemoteCurse(unit, use)
            }
        }
    })
}

func (model *CombatModel) CreateConfusionProjectileEffect(reduceResistance int) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        if rand.N(10)+1 > GetResistanceFor(unit, data.SorceryMagic)-4 - reduceResistance {
            model.ApplyCurse(unit, data.UnitCurseConfusion)
            model.RemoteCurse(unit, data.UnitCurseConfusion)
        }
    })
}

func (model *CombatModel) CreatePossessionProjectileEffect(reduceResistance int) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        if rand.N(10)+1 > GetResistanceFor(unit, data.DeathMagic)-1 - reduceResistance {
            model.ApplyPossession(unit)
        }
    })
}

func (model *CombatModel) CreateCreatureBindingProjectileEffect(reduceResistance int) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        if rand.N(10)+1 > GetResistanceFor(unit, data.SorceryMagic)-2 - reduceResistance {
            model.ApplyCreatureBinding(unit)
        }
    })
}

func (model *CombatModel) CreatePetrifyProjectileEffect(damageIndicator AddDamageIndicators, reduceResistance int) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        damage := 0
        for range unit.Figures() {
            if rand.N(10)+1 > GetResistanceFor(unit, data.NatureMagic) - reduceResistance {
                damage += unit.Unit.GetHitPoints()
            }
        }

        damageIndicator.AddDamageIndicator(unit, damage)
        model.RemoteDamageIndicator(unit, damage)

        unit.TakeDamage(damage, DamageIrreversable)
        model.RemoteDamage(unit, DamageIrreversable, damage)
        if unit.GetHealth() <= 0 {
            model.KillUnit(unit)
        }
    })
}

func (model *CombatModel) CreateHolyWordProjectileEffect(damageIndicator AddDamageIndicators, reduceResistance int) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        if unit.HasEnchantment(data.UnitEnchantmentSpellLock) {
            return
        }

        modifier := 2
        if unit.Unit.IsUndead() {
            modifier = 7
        }

        resistance := GetResistanceFor(unit, data.LifeMagic) - modifier - reduceResistance

        damage := 0
        for range unit.Figures() {
            if rand.N(10)+1 > resistance {
                damage += unit.Unit.GetHitPoints()
            }
        }

        damageIndicator.AddDamageIndicator(unit, damage)
        model.RemoteDamageIndicator(unit, damage)
        unit.TakeDamage(damage, DamageIrreversable)
        model.RemoteDamage(unit, DamageIrreversable, damage)
        if unit.GetHealth() <= 0 {
            model.KillUnit(unit)
        }
    })
}

func (model *CombatModel) CreateWebProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        model.ApplyCurse(unit, data.UnitCurseWeb)
        model.RemoteCurse(unit, data.UnitCurseWeb)
    })
}

func (model *CombatModel) CreateDeathSpellProjectileEffect(damageIndicator AddDamageIndicators, reduceResistance int) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        resistance := GetResistanceFor(unit, data.DeathMagic) - 2 - reduceResistance
        damage := 0

        for range unit.Figures() {
            if rand.N(10)+1 > resistance {
                damage += unit.Unit.GetHitPoints()
            }
        }

        damageIndicator.AddDamageIndicator(unit, damage)
        model.RemoteDamageIndicator(unit, damage)
        unit.TakeDamage(damage, DamageIrreversable)
        model.RemoteDamage(unit, DamageIrreversable, damage)
        if unit.GetHealth() <= 0 {
            model.KillUnit(unit)
        }
    })
}

func (model *CombatModel) CreateWordOfDeathProjectileEffect(damageIndicator AddDamageIndicators, reduceResistance int) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        resistance := GetResistanceFor(unit, data.DeathMagic) - 5 - reduceResistance
        damage := 0

        for range unit.Figures() {
            if rand.N(10)+1 > resistance {
                damage += unit.Unit.GetHitPoints()
            }
        }

        damageIndicator.AddDamageIndicator(unit, damage)
        model.RemoteDamageIndicator(unit, damage)
        unit.TakeDamage(damage, DamageIrreversable)
        model.RemoteDamage(unit, DamageIrreversable, damage)
        if unit.GetHealth() <= 0 {
            model.KillUnit(unit)
        }
    })
}

func (model *CombatModel) CreateWarpWoodProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        unit.SetRangedAttacks(0)
        model.RemoteSetRangedAttacks(unit, 0)
    })
}

func (model *CombatModel) CreateDisintegrateProjectileEffect(reduceResistance int) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        if GetResistanceFor(unit, data.ChaosMagic) - reduceResistance <= 9 {
            model.RemoveUnit(unit)
        }
    })
}

func (model *CombatModel) CreateWordOfRecallProjectileEffect() func(*ArmyUnit) {
    return func(unit *ArmyUnit) {
        model.RecallUnit(unit)
    }
}

func (model *CombatModel) CreateDispelMagicProjectileEffect(caster ArmyPlayer, dispelStrength int) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        playerArmy := model.GetArmyForPlayer(caster)
        unitArmy := model.GetArmy(unit)

        if playerArmy == unitArmy {
            model.DoDisenchantUnitCurses(model.AllSpells, unit, unitArmy.Player, dispelStrength)
        } else {
            model.DoDisenchantUnit(model.AllSpells, unit, unitArmy.Player, dispelStrength)
        }
    })
}

func (model *CombatModel) CreateDisruptProjectileEffect(x int, y int) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(_ *ArmyUnit) {
        if model.DestroyWall(x, y) {
            model.RemoteDestroyWall(x, y)
            if model.SelectedUnit != nil {
                // have to reset paths
                model.SelectedUnit.Paths = make(map[image.Point]pathfinding.Path)
            }
        }
    })
}

func (model *CombatModel) CreateCracksCallProjectileEffect() func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(unit *ArmyUnit) {
        percent := 25

        // to allow tests to make cracks call always be invoked
        if model.CracksCallChance != 0 {
            percent = model.CracksCallChance
        }

        if chance(percent) {
            model.RemoveUnit(unit)
        }
    })
}

// true if a wall was destroyed
func (model *CombatModel) DestroyWall(x int, y int) bool {
    tile := model.GetTile(x, y)
    if tile != nil && tile.Wall != nil && !tile.WallDestroyed {
        tile.WallDestroyed = true
        return true
    } else {
        return false
    }
}

type WallTarget struct {
    X int
    Y int
}

func (target *WallTarget) GetX() int {
    return target.X
}

func (target *WallTarget) GetY() int {
    return target.Y
}

func (model *CombatModel) MoveMagicVortex(vortex *MagicVortex, actions AIUnitActionsInterface, damageIndicators AddDamageIndicators, doMove bool, moveX int, moveY int) {
    // this is when the player/ai chooses an explicit tile to move the vortex to
    if doMove {
        path := pathfinding.Path{
            image.Pt(moveX, moveY),
        }

        actions.MoveMagicVortex(vortex, path)
        model.RemoteMoveMagicVortex(vortex, path)
        model.ApplyMagicVortexDamage(vortex, damageIndicators)
        return
    }

    lastX := -1
    lastY := -1

    // otherwise let the vortex move randomly 3 times, but not back to the last position
    for range 3 {
        // move in one of the 4 cardinal directions
        choices := []image.Point{image.Pt(-1,0), image.Pt(1,0), image.Pt(0,-1), image.Pt(0,1)}

        choices = slices.DeleteFunc(choices, func(p image.Point) bool {
            newX := vortex.X + p.X
            newY := vortex.Y + p.Y

            if newX < 0 || newY < 0 || newY >= len(model.Tiles) || newX >= len(model.Tiles[newY]) {
                return true
            }

            // cant move back to the last position
            if newX == lastX && newY == lastY {
                return true
            }

            return false
        })

        choice := choices[rand.N(len(choices))]

        dx := choice.X
        dy := choice.Y

        path := pathfinding.Path{
            image.Pt(vortex.X + dx, vortex.Y + dy),
        }

        lastX = vortex.X
        lastY = vortex.Y

        actions.MoveMagicVortex(vortex, path)
        model.RemoteMoveMagicVortex(vortex, path)

        model.ApplyMagicVortexDamage(vortex, damageIndicators)
    }
}

func chance(percent int) bool {
    return rand.N(100) < percent
}

func (model *CombatModel) ApplyMagicVortexDamage(vortex *MagicVortex, damageIndicators AddDamageIndicators) {
    // the unit at the new location takes 5 doom damage
    // any adjacent damage has a 33% chance to take a 5 strength magic armor piercing attack
    for dx := -1; dx <= 1; dx++ {
        for dy := -1; dy <= 1; dy++ {

            cx := vortex.X + dx
            cy := vortex.Y + dy

            unit := model.GetUnit(cx, cy)
            if unit != nil {
                switch {
                    // the tile that the vortex is on applies 5 doom damage
                    case dx == 0 && dy == 0:
                        immune := unit.HasAbility(data.AbilityMagicImmunity) || unit.HasEnchantment(data.UnitEnchantmentRighteousness)
                        if !immune {
                            doomDamage := 5
                            unit.TakeDamage(doomDamage, DamageNormal)
                            model.RemoteDamage(unit, DamageNormal, doomDamage)
                            damageIndicators.AddDamageIndicator(unit, doomDamage)
                            model.RemoteDamageIndicator(unit, doomDamage)
                        }
                    case chance(33):
                        // strength 5 magic armor piercing attack, assume tohit=30
                        appliedDamge, _ := ApplyDamage(unit, []int{ComputeRoll(5, 30)}, units.DamageRangedMagical, DamageSourceSpell, DamageModifiers{ArmorPiercing: true, Magic: data.ChaosMagic})
                        model.RemoteDamage(unit, DamageNormal, appliedDamge)
                        damageIndicators.AddDamageIndicator(unit, appliedDamge)
                        model.RemoteDamageIndicator(unit, appliedDamge)
                }


                if unit.GetHealth() <= 0 {
                    model.KillUnit(unit)
                }
            }
        }
    }

    if model.InsideTown(vortex.X, vortex.Y) {
        // TODO: remote
        model.CollateralDamage += 5
    }
}

// returns true if the unit dies while moving (through a wall of fire)
func (model *CombatModel) MoveUnit(mover *ArmyUnit, targetX int, targetY int) bool {
    // already dead
    if mover.GetHealth() <= 0 {
        return true
    }

    if !model.IsInsideMap(targetX, targetY) {
        return false
    }

    // tile where the unit came from is now empty
    model.setTileUnit(mover.X, mover.Y, nil)

    mover.MovesLeft = model.movementAfterStep(mover, image.Pt(mover.X, mover.Y), image.Pt(targetX, targetY), mover.MovesLeft)

    // unit moves from outside the wall of fire to inside
    if !mover.IsFlying() && model.InsideWallOfFire(targetX, targetY) && !model.InsideWallOfFire(mover.X, mover.Y) {

        // it could be that the server applies wall of fire damage and maybe kills the unit
        // while the client waits for confirmation from the server
        // in general there can be sync points between the server and client

        if model.IsServer() {
            model.ApplyWallOfFireDamage(mover)

            defer model.RemoteSync()

            if mover.GetHealth() <= 0 {
                // this feels dangerous to do here but it seems to work
                model.KillUnit(mover)
                return true
            }
        } else {
            model.NeedSynchronization()
        }
    }

    mover.X = targetX
    mover.Y = targetY
    // new tile the unit landed on is now occupied
    model.setTileUnit(mover.X, mover.Y, mover)
    return false
}

func (model *CombatModel) WaitForSynchronization(quit context.Context, yield func() error, spellSystem optional.Optional[SpellSystem], damage optional.Optional[AddDamageIndicators]) error {
    for !model.IsSynchronized() {
        select {
            case <-quit.Done():
                return quit.Err()
            case event := <-model.Remote.Events:
                model.HandleRemoteEvent(spellSystem, damage, event)
            default:
                err := yield()
                if err != nil {
                    return err
                }
        }
    }

    return nil
}

func (model *CombatModel) IsSynchronized() bool {
    return model.Synchronization == 0
}

func (model *CombatModel) NeedSynchronization() {
    model.Synchronization += 1
}

// send a synchronization event to the remote side
func (model *CombatModel) RemoteSync() error {
    if model.Remote != nil {
        event := RemoteSyncEvent{
            Type: RemoteSyncType,
            // todo: maybe include sequence number
        }

        err := model.Remote.SendEvent(&event)
        if err != nil {
            log.Error("Failed to send remote curse event: %v", err)
        }

        return err
    }

    return nil
}

func (model *CombatModel) createRemoteProjectileEffect(effect func(*ArmyUnit)) func(*ArmyUnit) {
    return func(unit *ArmyUnit) {
        if model.Remote != nil {
            // the remote side will compute damage and apply it
            // if !model.IsRemoteUnit(unit) {
            // the server always computes projectile effects
            if model.Remote.IsServer {
                model.RemoteProjectiles += 1
                return
            }
        }

        effect(unit)

        if model.Remote != nil {
            model.Remote.SendEvent(&RemoteProjectileFinishedEvent{
                Type: RemoteProjectileFinishedType,
            })
        }
    }
}

func (model *CombatModel) CreateRangeAttackEffect(attacker *ArmyUnit, damageIndicators AddDamageIndicators) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func (defender *ArmyUnit){
        /*
        if model.Remote != nil {
            // the remote side will compute damage and apply it
            if model.IsRemoteUnit(attacker) {
                model.RemoteProjectiles += 1
                return
            }
        }

        defer func() {
            if model.Remote != nil {
                model.Remote.SendEvent(&RemoteProjectileFinishedEvent{
                    Type: RemoteProjectileFinishedType,
                })
            }
        }()
        */

        if defender.GetHealth() <= 0 {
            return
        }

        tileDistance := computeTileDistance(attacker.X, attacker.Y, defender.X, defender.Y)

        damage := attacker.ComputeRangeDamage(defender, tileDistance)

        modifiers := DamageModifiers{
            WallDefense: model.ComputeWallDefense(attacker, defender),
            ArmorPiercing: attacker.HasAbility(data.AbilityArmorPiercing),
            Illusion: attacker.HasAbility(data.AbilityIllusion),
            NegateWeaponImmunity: attacker.CanNegateWeaponImmunity(),
            EldritchWeapon: attacker.HasEnchantment(data.UnitEnchantmentEldritchWeapon),
        }

        if attacker.GetRangedAttackDamageType() == units.DamageRangedMagical {
            modifiers.Magic = attacker.GetRangedMagicRealm()
        }

        appliedDamage, _ := ApplyDamage(defender, []int{damage}, attacker.GetRangedAttackDamageType(), attacker.GetDamageSource(), modifiers)

        if appliedDamage > 0 {
            model.RemoteDamage(defender, modifiers.DamageType, appliedDamage)
        }

        totalDamage := appliedDamage

        log.Info("attacker %v %v rolled %v ranged damage to defender %v %v, applied %v", attacker.Unit.GetRace(), attacker.Unit.GetName(), damage, defender.Unit.GetRace(), defender.Unit.GetName(), appliedDamage)

        if attacker.Unit.CanTouchAttack(attacker.Unit.GetRangedAttackDamageType()) {
            funcs := model.doTouchAttack(attacker, defender, 0)
            for _, f := range funcs {
                totalDamage += f()
            }
        }

        immolationDamage := model.ApplyImmolationDamage(defender, model.immolationDamage(attacker, defender))
        totalDamage += immolationDamage

        damageIndicators.AddDamageIndicator(defender, totalDamage)

        model.RemoteDamageIndicator(defender, totalDamage)

        // log.Printf("Ranged attack from %v: damage=%v defense=%v distance=%v", attacker.Unit.Name, damage, defense, tileDistance)

        if attacker.CanDestroyWallsRangedAttack() && rand.N(4) == 0 {
            model.DestroyWall(defender.X, defender.Y)
            model.RemoteDestroyWall(defender.X, defender.Y)
            // since a wall went away, new paths need to be computed if the attacker still has moves left
            attacker.Paths = make(map[image.Point]pathfinding.Path)
        }

        if defender.GetHealth() <= 0 {
            model.AddLogEvent(fmt.Sprintf("%v %v is killed", defender.Unit.GetRace(), defender.Unit.GetName()))
            model.KillUnit(defender)
        }
    })
}

func (model *CombatModel) CreateRangeAttackWallEffect(attacker *ArmyUnit, x int, y int) func(*ArmyUnit) {
    return model.createRemoteProjectileEffect(func(_ *ArmyUnit) {
        if attacker.CanDestroyWallsRangedAttack() && rand.N(4) == 0 {
            model.DestroyWall(x, y)
            model.RemoteDestroyWall(x, y)
        }
    })
}

func (model *CombatModel) Teleport(mover *ArmyUnit, x int, y int) {
    if !model.IsInsideMap(x, y) {
        return
    }
    model.setTileUnit(mover.X, mover.Y, nil)
    mover.X = x
    mover.Y = y
    mover.MovesLeft = mover.MovesLeft.Subtract(fraction.FromInt(1))
    model.setTileUnit(mover.X, mover.Y, mover)
}

type RangeAttackActions interface {
    CreateRangeAttack(attacker *ArmyUnit, defender RangeTarget)
}

type RangeTarget interface {
    GetX() int
    GetY() int
}

func (model *CombatModel) rangeAttack(attacker *ArmyUnit, defender RangeTarget, actions RangeAttackActions) {
    attacker.MovesLeft = attacker.MovesLeft.Subtract(fraction.FromInt(10))
    if attacker.MovesLeft.LessThan(fraction.FromInt(0)) {
        attacker.MovesLeft = fraction.FromInt(0)
    }

    attacks := 1
    // haste does two ranged attacks
    if attacker.HasEnchantment(data.UnitEnchantmentHaste) {
        // caster's don't get to attack twice
        if attacker.GetRangedAttackDamageType() == units.DamageRangedMagical {
        } else {
            attacks = min(2, attacker.RangedAttacks)
        }
    }

    for range attacks {
        attacker.UseRangeAttack()
        actions.CreateRangeAttack(attacker, defender)
    }
}
