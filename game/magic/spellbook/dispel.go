package spellbook

import (
    "math/rand/v2"
    "slices"

    "github.com/kazzmir/master-of-magic/game/magic/data"
)

type RetortOwner interface {
    RetortEnabled(retort data.Retort) bool
}

// Returns dispel chance against 250.
// TargetSpellCost may be either a base cost or an effective cost (https://masterofmagic.fandom.com/wiki/Casting_Cost#Dispelling_Magic)
// If checkTargetSpellOwnerRetorts is true, then Archmage and Mastery retorts will be taken into consideration for dispel resistance
// Runemaster is handled at the callsites where dispelling actually takes place
func ComputeDispelChance(dispelStrength int, targetSpellCost int, targetSpellRealm data.MagicType, targetSpellOwner RetortOwner) int {

    dispelResistanceModifier := 1

    if targetSpellOwner.RetortEnabled(data.RetortArchmage) {
        dispelResistanceModifier += 1
    }

    if targetSpellRealm == data.NatureMagic && targetSpellOwner.RetortEnabled(data.RetortNatureMastery) {
        dispelResistanceModifier += 1
    }

    if targetSpellRealm == data.SorceryMagic && targetSpellOwner.RetortEnabled(data.RetortSorceryMastery) {
        dispelResistanceModifier += 1
    }

    if targetSpellRealm == data.ChaosMagic && targetSpellOwner.RetortEnabled(data.RetortChaosMastery) {
        dispelResistanceModifier += 1
    }

    // The original game uses the check in multiples of 250, and not as a percentage (https://masterofmagic.fandom.com/wiki/Casting_Cost#Dispelling_Magic)
    return (250 * dispelStrength) / (dispelStrength + (targetSpellCost * dispelResistanceModifier))
}

// DispelUnitEnchantments returns the enchantments removed by one dispel attempt.
func DispelUnitEnchantments(allSpells Spells, enchantments []data.UnitEnchantment, dispelStrength int, owner RetortOwner, overland bool, roll func(int) bool) []data.UnitEnchantment {
    if slices.Contains(enchantments, data.UnitEnchantmentSpellLock) {
        // Even a successful roll only removes Spell Lock on this attempt.
        chance := ComputeDispelChance(dispelStrength, 150, data.SorceryMagic, owner)
        if roll(chance) {
            return []data.UnitEnchantment{data.UnitEnchantmentSpellLock}
        }
        return nil
    }

    var removed []data.UnitEnchantment
    for _, enchantment := range enchantments {
        if enchantment.IsPermanent() {
            continue
        }

        spell := allSpells.FindByName(enchantment.SpellName())
        if spell.Invalid() && enchantment == data.UnitEnchantmentInvisibility {
            // The original spelldat.lbx misspells Invisibility.
            spell = allSpells.FindByName("Invisiblity")
        }

        chance := ComputeDispelChance(dispelStrength, spell.Cost(overland), spell.Magic, owner)
        if roll(chance) {
            removed = append(removed, enchantment)
        }
    }
    return removed
}

// Returns true if dispel is successful.
// The original game uses the check in multiples of 250, and not as a percentage (https://masterofmagic.fandom.com/wiki/Casting_Cost#Dispelling_Magic)
func RollDispelChance(chanceAgainst250 int) bool {
    return rand.N(250) < chanceAgainst250
}
