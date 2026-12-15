package game

import (
	. "github.com/tinogoehlert/goom/internal/fixed"
)

const bonusAdd = 6

var clipAmmo = [NumAmmo]int{10, 4, 20, 1}

func (w *World) giveAmmo(p *Player, ammo AmmoType, num int) bool {
	if ammo == AmNoAmmo || p.Ammo[ammo] == p.MaxAmmo[ammo] {
		return false
	}
	if num != 0 {
		num *= clipAmmo[ammo]
	} else {
		num = clipAmmo[ammo] / 2
	}
	if w.Skill == SkillBaby || w.Skill == SkillNightmare {
		num <<= 1
	}
	old := p.Ammo[ammo]
	p.Ammo[ammo] = min(p.Ammo[ammo]+num, p.MaxAmmo[ammo])
	if old != 0 {
		return true
	}
	// switch to a better weapon if we were out of ammo
	switch ammo {
	case AmClip:
		if p.ReadyWeapon == WpFist {
			if p.WeaponOwned[WpChaingun] {
				p.PendingWeapon = WpChaingun
			} else {
				p.PendingWeapon = WpPistol
			}
		}
	case AmShell:
		if (p.ReadyWeapon == WpFist || p.ReadyWeapon == WpPistol) && p.WeaponOwned[WpShotgun] {
			p.PendingWeapon = WpShotgun
		}
	case AmCell:
		if (p.ReadyWeapon == WpFist || p.ReadyWeapon == WpPistol) && p.WeaponOwned[WpPlasma] {
			p.PendingWeapon = WpPlasma
		}
	case AmMisl:
		if p.ReadyWeapon == WpFist && p.WeaponOwned[WpMissile] {
			p.PendingWeapon = WpMissile
		}
	}
	return true
}

func (w *World) giveWeapon(p *Player, wp WeaponType, dropped bool) bool {
	if w.NetGame && w.Deathmatch != 2 && !dropped {
		// weapons stay in the level so everybody can get them
		if p.WeaponOwned[wp] {
			return false
		}
		p.BonusCount += bonusAdd
		p.WeaponOwned[wp] = true
		if a := weaponInfos[wp].ammo; a != AmNoAmmo {
			n := 2
			if w.Deathmatch != 0 {
				n = 5
			}
			w.giveAmmo(p, a, n)
		}
		p.PendingWeapon = wp
		w.startSound(p.Mo, "wpnup")
		return false
	}
	gaveAmmo := false
	if a := weaponInfos[wp].ammo; a != AmNoAmmo {
		n := 2
		if dropped {
			n = 1
		}
		gaveAmmo = w.giveAmmo(p, a, n)
	}
	gaveWeapon := false
	if !p.WeaponOwned[wp] {
		gaveWeapon = true
		p.WeaponOwned[wp] = true
		p.PendingWeapon = wp
	}
	return gaveWeapon || gaveAmmo
}

func (w *World) giveBody(p *Player, num int) bool {
	if p.Health >= 100 {
		return false
	}
	p.Health = min(p.Health+num, 100)
	p.Mo.Health = p.Health
	return true
}

func giveArmor(p *Player, armorType int) bool {
	hits := armorType * 100
	if p.ArmorPoints >= hits {
		return false
	}
	p.ArmorType = armorType
	p.ArmorPoints = hits
	return true
}

func giveCard(p *Player, card int) {
	if p.Cards[card] {
		return
	}
	p.BonusCount = bonusAdd
	p.Cards[card] = true
}

func (w *World) givePower(p *Player, power int) bool {
	switch power {
	case PwInvulnerability:
		p.Powers[power] = InvulnTics
		return true
	case PwInvisibility:
		p.Powers[power] = InvisTics
		p.Mo.Flags |= MFShadow
		return true
	case PwInfrared:
		p.Powers[power] = InfraTics
		return true
	case PwIronFeet:
		p.Powers[power] = IronTics
		return true
	case PwStrength:
		w.giveBody(p, 100)
		p.Powers[power] = 1
		return true
	}
	if p.Powers[power] != 0 {
		return false
	}
	p.Powers[power] = 1
	return true
}

var cardPickups = map[string]int{"BKEY": CardBlue, "YKEY": CardYellow, "RKEY": CardRed,
	"BSKU": SkullBlue, "YSKU": SkullYellow, "RSKU": SkullRed}

var cardNames = [NumCards]string{"a blue keycard", "a yellow keycard", "a red keycard",
	"a blue skull key", "a yellow skull key", "a red skull key"}

// clips: number of clip sizes given (giveAmmo's unit)
var ammoPickups = map[string]struct {
	ammo  AmmoType
	clips int
	msg   string
}{
	"CLIP": {AmClip, 1, "Picked up a clip."},
	"AMMO": {AmClip, 5, "Picked up a box of bullets."},
	"ROCK": {AmMisl, 1, "Picked up a rocket."},
	"BROK": {AmMisl, 5, "Picked up a box of rockets."},
	"CELL": {AmCell, 1, "Picked up an energy cell."},
	"CELP": {AmCell, 5, "Picked up an energy cell pack."},
	"SHEL": {AmShell, 1, "Picked up 4 shotgun shells."},
	"SBOX": {AmShell, 5, "Picked up a box of shotgun shells."},
}

var weaponPickups = map[string]struct {
	wp  WeaponType
	msg string
}{
	"BFUG": {WpBFG, "You got the BFG9000!  Oh, yes."},
	"MGUN": {WpChaingun, "You got the chaingun!"},
	"CSAW": {WpChainsaw, "A chainsaw!  Find some meat!"},
	"LAUN": {WpMissile, "You got the rocket launcher!"},
	"PLAS": {WpPlasma, "You got the plasma gun!"},
	"SHOT": {WpShotgun, "You got the shotgun!"},
	"SGN2": {WpSuperShotgun, "You got the super shotgun!"},
}

func (w *World) touchSpecialThing(special, toucher *Mobj) {
	delta := special.Z - toucher.Z
	if delta > toucher.Height || delta < -8*One {
		return
	}
	p := toucher.Player
	if p == nil || toucher.Health <= 0 {
		return
	}
	sound := "itemup"
	msg := ""
	dropped := special.Flags&MFDropped != 0
	switch SpriteNames[special.Sprite] {
	case "ARM1":
		if !giveArmor(p, 1) {
			return
		}
		msg = "Picked up the armor."
	case "ARM2":
		if !giveArmor(p, 2) {
			return
		}
		msg = "Picked up the MegaArmor!"
	case "BON1":
		p.Health = min(p.Health+1, 200)
		p.Mo.Health = p.Health
		msg = "Picked up a health bonus."
	case "BON2":
		p.ArmorPoints = min(p.ArmorPoints+1, 200)
		if p.ArmorType == 0 {
			p.ArmorType = 1
		}
		msg = "Picked up an armor bonus."
	case "SOUL":
		p.Health = min(p.Health+100, 200)
		p.Mo.Health = p.Health
		msg = "Supercharge!"
		sound = "getpow"
	case "MEGA":
		if w.Mode != Commercial {
			return
		}
		p.Health = 200
		p.Mo.Health = p.Health
		giveArmor(p, 2)
		msg = "MegaSphere!"
		sound = "getpow"
	case "BKEY", "YKEY", "RKEY", "BSKU", "YSKU", "RSKU":
		card := cardPickups[SpriteNames[special.Sprite]]
		if !p.Cards[card] {
			msg = "Picked up " + cardNames[card] + "."
		}
		giveCard(p, card)
		if w.NetGame {
			p.Message = msg // keys stay for the other players
			return
		}
	case "STIM":
		if !w.giveBody(p, 10) {
			return
		}
		msg = "Picked up a stimpack."
	case "MEDI":
		need := p.Health < 25
		if !w.giveBody(p, 25) {
			return
		}
		if need {
			msg = "Picked up a medikit that you REALLY need!"
		} else {
			msg = "Picked up a medikit."
		}
	case "PINV":
		w.givePower(p, PwInvulnerability)
		msg, sound = "Invulnerability!", "getpow"
	case "PSTR":
		w.givePower(p, PwStrength)
		msg, sound = "Berserk!", "getpow"
		if p.ReadyWeapon != WpFist {
			p.PendingWeapon = WpFist
		}
	case "PINS":
		w.givePower(p, PwInvisibility)
		msg, sound = "Partial Invisibility", "getpow"
	case "SUIT":
		w.givePower(p, PwIronFeet)
		msg, sound = "Radiation Shielding Suit", "getpow"
	case "PMAP":
		if !w.givePower(p, PwAllMap) {
			return
		}
		msg, sound = "Computer Area Map", "getpow"
	case "PVIS":
		w.givePower(p, PwInfrared)
		msg, sound = "Light Amplification Visor", "getpow"
	case "BPAK":
		if !p.Backpack {
			for i := range p.MaxAmmo {
				p.MaxAmmo[i] *= 2
			}
			p.Backpack = true
		}
		for a := range NumAmmo {
			w.giveAmmo(p, a, 1)
		}
		msg = "Picked up a backpack full of ammo!"
	default:
		name := SpriteNames[special.Sprite]
		if a, ok := ammoPickups[name]; ok {
			n := a.clips
			if name == "CLIP" && dropped {
				n = 0 // half a clip
			}
			if !w.giveAmmo(p, a.ammo, n) {
				return
			}
			msg = a.msg
			break
		}
		wpn, ok := weaponPickups[name]
		if !ok || !w.giveWeapon(p, wpn.wp, dropped) {
			return
		}
		msg, sound = wpn.msg, "wpnup"
	}
	if msg != "" {
		p.Message = msg
	}
	if special.Flags&MFCountItem != 0 {
		p.ItemCount++
	}
	w.removeMobj(special)
	p.BonusCount += bonusAdd
	w.startSound(toucher, sound)
}

func (w *World) killMobj(source, target *Mobj) {
	if target.Tag != "" && w.Hooks != nil {
		w.Hooks.MobjKilled(w, target, source)
	}
	target.Flags &^= MFShootable | MFFloat | MFSkullFly
	if target.Type != MTSkull {
		target.Flags &^= MFNoGravity
	}
	target.Flags |= MFCorpse | MFDropOff
	target.Height >>= 2
	if target.Flags&MFCountKill != 0 {
		switch {
		case source != nil && source.Player != nil:
			source.Player.KillCount++
		case !w.NetGame:
			w.Players[0].KillCount++
		}
	}
	if p := target.Player; p != nil {
		if source != nil && source.Player != nil {
			source.Player.Frags[p.Num]++ // own rockets count as suicide
		}
		target.Flags &^= MFSolid
		p.State = PlayerDead
		w.dropWeapon(p)
	}
	if target.Health < -target.Info.Health && target.Info.XDeath != nil {
		w.setMobjState(target, target.Info.XDeath)
	} else {
		w.setMobjState(target, target.Info.Death)
	}
	target.Tics -= w.Random() & 3
	if target.Tics < 1 {
		target.Tics = 1
	}
	var item MobjType
	switch target.Type {
	case MTWolfSS, MTPossessed:
		item = MTClip
	case MTShotguy:
		item = TypeByName("SHOTGUN")
	case MTChainguy:
		item = TypeByName("CHAINGUN")
	default:
		return
	}
	mo := w.SpawnMobj(target.X, target.Y, OnFloorZ, item)
	mo.Flags |= MFDropped
}

// DamageMobj: inflictor is what hit (maybe a missile), source who is
// responsible. Both may be nil.
func (w *World) DamageMobj(target, inflictor, source *Mobj, damage int) {
	if target.Flags&MFShootable == 0 || target.Health <= 0 {
		return
	}
	if target.Flags&MFSkullFly != 0 {
		target.MomX, target.MomY, target.MomZ = 0, 0, 0
	}
	p := target.Player
	if p != nil && w.Skill == SkillBaby {
		damage >>= 1
	}
	if inflictor != nil && target.Flags&MFNoClip == 0 &&
		(source == nil || source.Player == nil || source.Player.ReadyWeapon != WpChainsaw) {
		ang := PointToAngle2(inflictor.X, inflictor.Y, target.X, target.Y)
		thrust := Fixed(int64(damage) * int64(One>>3) * 100 / int64(target.Info.Mass))
		if damage < 40 && damage > target.Health && target.Z-inflictor.Z > 64*One && w.Random()&1 != 0 {
			ang += Ang180
			thrust *= 4
		}
		target.MomX += Mul(thrust, Cos(ang))
		target.MomY += Mul(thrust, Sin(ang))
	}
	if p != nil {
		if target.Subsector.Sector.Special == 11 && damage >= target.Health {
			damage = target.Health - 1
		}
		if damage < 1000 && (p.Cheats&CheatGodMode != 0 || p.Powers[PwInvulnerability] != 0) {
			return
		}
		if p.ArmorType != 0 {
			saved := damage / 3
			if p.ArmorType != 1 {
				saved = damage / 2
			}
			if p.ArmorPoints <= saved {
				saved = p.ArmorPoints
				p.ArmorType = 0
			}
			p.ArmorPoints -= saved
			damage -= saved
		}
		p.Health = max(p.Health-damage, 0)
		p.Attacker = source
		p.DamageCount = min(p.DamageCount+damage, 100)
	}
	target.Health -= damage
	if target.Health <= 0 {
		w.killMobj(source, target)
		return
	}
	if w.Random() < target.Info.PainChance && target.Flags&MFSkullFly == 0 {
		target.Flags |= MFJustHit
		w.setMobjState(target, target.Info.Pain)
	}
	target.ReactionTime = 0
	if (target.Threshold == 0 || target.Type == MTVile) && source != nil && source != target && source.Type != MTVile {
		target.Target = source
		target.Threshold = 100
		if target.State == target.Info.Spawn && target.Info.See != nil {
			w.setMobjState(target, target.Info.See)
		}
	}
}
