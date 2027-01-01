package game

import (
    "math"

    "github.com/kazzmir/master-of-magic/game/magic/data"
    "github.com/kazzmir/master-of-magic/game/magic/units"
    "github.com/kazzmir/master-of-magic/game/magic/combat"
)

// an implementation of combat/UnitDamage that wraps a StackUnit for the purpose of applying damage to a StackUnit
type UnitDamageWrapper struct {
    units.StackUnit
}

func (wrapper *UnitDamageWrapper) IsMagicImmune(magic data.MagicType) bool {
    return false
}

func (wrapper *UnitDamageWrapper) IsAsleep() bool {
    return false
}

func (wrapper *UnitDamageWrapper) TakeDamage(damage int, damageType combat.DamageType) int {
    wrapper.StackUnit.AdjustHealth(-damage)
    return 0
}

func (wrapper *UnitDamageWrapper) ToDefend(modifiers combat.DamageModifiers) int {
    return 30
}

func (wrapper *UnitDamageWrapper) ReduceInvulnerability(damage int) int {
    if wrapper.StackUnit.HasEnchantment(data.UnitEnchantmentInvulnerability) {
        return max(0, damage - 2)
    }

    return damage
}

func (wrapper *UnitDamageWrapper) Figures() int {
    health_per_figure := float64(wrapper.GetMaxHealth()) / float64(wrapper.GetCount())
    return int(math.Ceil(float64(wrapper.GetHealth()) / health_per_figure))
}

func (wrapper *UnitDamageWrapper) GetLeadUnitHealth() int {
    health := wrapper.GetHealth()
    health_per_figure := wrapper.GetMaxHealth() / wrapper.GetCount()

    remaining := health % health_per_figure
    if remaining == 0 {
        return health_per_figure
    }
    return remaining
}

// Black Wind kills each figure that fails its own resistance roll, regardless of immunities.
func applyBlackWind(unit units.StackUnit, rollD10 func() int) {
    wrapped := UnitDamageWrapper{StackUnit: unit}
    resistance := unit.GetResistance() - 1
    damage := 0
    for figure := range wrapped.Figures() {
        if rollD10() > resistance {
            if figure == 0 {
                damage += wrapped.GetLeadUnitHealth()
            } else {
                damage += unit.GetFullHitPoints()
            }
        }
    }
    unit.AdjustHealth(-damage)
}
