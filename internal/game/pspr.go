package game

import (
	. "github.com/tinogoehlert/goom/internal/fixed"
)

const (
	lowerSpeed   = One * 6
	raiseSpeed   = One * 6
	weaponBottom = 128 * One
	weaponTop    = 32 * One
	bfgCells     = 40
)

type weaponInfo struct {
	ammo                           AmmoType
	up, down, ready, attack, flash string
}

var weaponInfos = [NumWeapons]weaponInfo{
	WpFist:         {AmNoAmmo, "PUNCHUP", "PUNCHDOWN", "PUNCH", "PUNCH1", ""},
	WpPistol:       {AmClip, "PISTOLUP", "PISTOLDOWN", "PISTOL", "PISTOL1", "PISTOLFLASH"},
	WpShotgun:      {AmShell, "SGUNUP", "SGUNDOWN", "SGUN", "SGUN1", "SGUNFLASH1"},
	WpChaingun:     {AmClip, "CHAINUP", "CHAINDOWN", "CHAIN", "CHAIN1", "CHAINFLASH1"},
	WpMissile:      {AmMisl, "MISSILEUP", "MISSILEDOWN", "MISSILE", "MISSILE1", "MISSILEFLASH1"},
	WpPlasma:       {AmCell, "PLASMAUP", "PLASMADOWN", "PLASMA", "PLASMA1", "PLASMAFLASH1"},
	WpBFG:          {AmCell, "BFGUP", "BFGDOWN", "BFG", "BFG1", "BFGFLASH1"},
	WpChainsaw:     {AmNoAmmo, "SAWUP", "SAWDOWN", "SAW", "SAW1", ""},
	WpSuperShotgun: {AmShell, "DSGUNUP", "DSGUNDOWN", "DSGUN", "DSGUN1", "DSGUNFLASH1"},
}

func WeaponAmmo(wp WeaponType) AmmoType { return weaponInfos[wp].ammo }

func (w *World) setPsprite(p *Player, pos int, s *State) {
	psp := &p.PSprites[pos]
	for {
		if isNull(s) {
			psp.State = nil
			return
		}
		psp.State = s
		psp.Tics = s.Tics
		if s.PspAction != nil {
			s.PspAction(w, p, psp)
			if psp.State == nil {
				return
			}
		}
		s = psp.State.Next
		if psp.Tics != 0 {
			return
		}
	}
}

func (w *World) bringUpWeapon(p *Player) {
	if p.PendingWeapon == WpNoChange {
		p.PendingWeapon = p.ReadyWeapon
	}
	if p.PendingWeapon == WpChainsaw {
		w.startSound(p.Mo, "sawup")
	}
	s := st(weaponInfos[p.PendingWeapon].up)
	p.PendingWeapon = WpNoChange
	p.PSprites[PsWeapon].SY = weaponBottom
	w.setPsprite(p, PsWeapon, s)
}

func (w *World) checkAmmo(p *Player) bool {
	ammo := weaponInfos[p.ReadyWeapon].ammo
	count := 1
	switch p.ReadyWeapon {
	case WpBFG:
		count = bfgCells
	case WpSuperShotgun:
		count = 2
	}
	if ammo == AmNoAmmo || p.Ammo[ammo] >= count {
		return true
	}
	switch {
	case p.WeaponOwned[WpPlasma] && p.Ammo[AmCell] > 0 && w.Mode != Shareware:
		p.PendingWeapon = WpPlasma
	case p.WeaponOwned[WpSuperShotgun] && p.Ammo[AmShell] > 2 && w.Mode == Commercial:
		p.PendingWeapon = WpSuperShotgun
	case p.WeaponOwned[WpChaingun] && p.Ammo[AmClip] > 0:
		p.PendingWeapon = WpChaingun
	case p.WeaponOwned[WpShotgun] && p.Ammo[AmShell] > 0:
		p.PendingWeapon = WpShotgun
	case p.Ammo[AmClip] > 0:
		p.PendingWeapon = WpPistol
	case p.WeaponOwned[WpChainsaw]:
		p.PendingWeapon = WpChainsaw
	case p.WeaponOwned[WpMissile] && p.Ammo[AmMisl] > 0:
		p.PendingWeapon = WpMissile
	case p.WeaponOwned[WpBFG] && p.Ammo[AmCell] > bfgCells && w.Mode != Shareware:
		p.PendingWeapon = WpBFG
	default:
		p.PendingWeapon = WpFist
	}
	w.setPsprite(p, PsWeapon, st(weaponInfos[p.ReadyWeapon].down))
	return false
}

func (w *World) fireWeapon(p *Player) {
	if !w.checkAmmo(p) {
		return
	}
	w.setMobjState(p.Mo, st("PLAY_ATK1"))
	w.setPsprite(p, PsWeapon, st(weaponInfos[p.ReadyWeapon].attack))
	w.noiseAlert(p.Mo, p.Mo)
}

func (w *World) dropWeapon(p *Player) {
	w.setPsprite(p, PsWeapon, st(weaponInfos[p.ReadyWeapon].down))
}

func (w *World) setupPsprites(p *Player) {
	for i := range p.PSprites {
		p.PSprites[i].State = nil
	}
	p.PendingWeapon = p.ReadyWeapon
	w.bringUpWeapon(p)
}

func (w *World) movePsprites(p *Player) {
	for i := range p.PSprites {
		psp := &p.PSprites[i]
		if psp.State != nil && psp.Tics != -1 {
			psp.Tics--
			if psp.Tics == 0 {
				w.setPsprite(p, i, psp.State.Next)
			}
		}
	}
	p.PSprites[PsFlash].SX = p.PSprites[PsWeapon].SX
	p.PSprites[PsFlash].SY = p.PSprites[PsWeapon].SY
}

func (w *World) flash(p *Player, s string) {
	if s != "" {
		w.setPsprite(p, PsFlash, st(s))
	}
}

func (w *World) bulletSlope(mo *Mobj) Fixed {
	an := mo.Angle
	slope := w.aimLineAttack(mo, an, 16*64*One)
	if w.mp.lineTarget == nil {
		an += 1 << 26
		slope = w.aimLineAttack(mo, an, 16*64*One)
		if w.mp.lineTarget == nil {
			an -= 2 << 26
			slope = w.aimLineAttack(mo, an, 16*64*One)
		}
	}
	return slope
}

func (w *World) gunShot(mo *Mobj, accurate bool, slope Fixed) {
	damage := 5 * (w.Random()%3 + 1)
	angle := mo.Angle
	if !accurate {
		angle += Angle((w.Random() - w.Random()) << 18)
	}
	w.lineAttack(mo, angle, MissileRange, slope, damage)
}

var pspActions = map[string]PspActionFunc{
	"WeaponReady": func(w *World, p *Player, psp *PSprite) {
		mo := p.Mo
		if mo.State == st("PLAY_ATK1") || mo.State == st("PLAY_ATK2") {
			w.setMobjState(mo, st("PLAY"))
		}
		if p.ReadyWeapon == WpChainsaw && psp.State == st("SAW") {
			w.startSound(mo, "sawidl")
		}
		if p.PendingWeapon != WpNoChange || p.Health == 0 {
			w.setPsprite(p, PsWeapon, st(weaponInfos[p.ReadyWeapon].down))
			return
		}
		if p.Cmd.Attack {
			if !p.AttackDown || (p.ReadyWeapon != WpMissile && p.ReadyWeapon != WpBFG) {
				p.AttackDown = true
				w.fireWeapon(p)
				return
			}
		} else {
			p.AttackDown = false
		}
		angle := (128 * w.LevelTime) & FineMask
		psp.SX = One + Mul(p.Bob, FineCosine[angle])
		angle &= FineAngles/2 - 1
		psp.SY = weaponTop + Mul(p.Bob, FineSine[angle])
	},
	"ReFire":      refire,
	"CheckReload": func(w *World, p *Player, psp *PSprite) { w.checkAmmo(p) },
	"Lower": func(w *World, p *Player, psp *PSprite) {
		psp.SY += lowerSpeed
		if psp.SY < weaponBottom {
			return
		}
		if p.State == PlayerDead {
			psp.SY = weaponBottom
			return
		}
		if p.Health == 0 {
			w.setPsprite(p, PsWeapon, nil)
			return
		}
		p.ReadyWeapon = p.PendingWeapon
		w.bringUpWeapon(p)
	},
	"Raise": func(w *World, p *Player, psp *PSprite) {
		psp.SY -= raiseSpeed
		if psp.SY > weaponTop {
			return
		}
		psp.SY = weaponTop
		w.setPsprite(p, PsWeapon, st(weaponInfos[p.ReadyWeapon].ready))
	},
	"GunFlash": func(w *World, p *Player, psp *PSprite) {
		w.setMobjState(p.Mo, st("PLAY_ATK2"))
		w.flash(p, weaponInfos[p.ReadyWeapon].flash)
	},
	"Punch": func(w *World, p *Player, psp *PSprite) {
		damage := (w.Random()%10 + 1) << 1
		if p.Powers[PwStrength] != 0 {
			damage *= 10
		}
		angle := p.Mo.Angle + Angle((w.Random()-w.Random())<<18)
		slope := w.aimLineAttack(p.Mo, angle, MeleeRange)
		w.lineAttack(p.Mo, angle, MeleeRange, slope, damage)
		if t := w.mp.lineTarget; t != nil {
			w.startSound(p.Mo, "punch")
			p.Mo.Angle = PointToAngle2(p.Mo.X, p.Mo.Y, t.X, t.Y)
		}
	},
	"Saw": func(w *World, p *Player, psp *PSprite) {
		damage := 2 * (w.Random()%10 + 1)
		angle := p.Mo.Angle + Angle((w.Random()-w.Random())<<18)
		slope := w.aimLineAttack(p.Mo, angle, MeleeRange+1)
		w.lineAttack(p.Mo, angle, MeleeRange+1, slope, damage)
		t := w.mp.lineTarget
		if t == nil {
			w.startSound(p.Mo, "sawful")
			return
		}
		w.startSound(p.Mo, "sawhit")
		angle = PointToAngle2(p.Mo.X, p.Mo.Y, t.X, t.Y)
		if angle-p.Mo.Angle > Ang180 {
			if int32(angle-p.Mo.Angle) < -int32(Ang90/20) {
				p.Mo.Angle = angle + Ang90/21
			} else {
				p.Mo.Angle -= Ang90 / 20
			}
		} else {
			if angle-p.Mo.Angle > Ang90/20 {
				p.Mo.Angle = angle - Ang90/21
			} else {
				p.Mo.Angle += Ang90 / 20
			}
		}
		p.Mo.Flags |= MFJustAttacked
	},
	"FireMissile": func(w *World, p *Player, psp *PSprite) {
		p.Ammo[AmMisl]--
		w.spawnPlayerMissile(p.Mo, MTRocket)
	},
	"FireBFG": func(w *World, p *Player, psp *PSprite) {
		p.Ammo[AmCell] -= bfgCells
		w.spawnPlayerMissile(p.Mo, MTBFG)
	},
	"FirePlasma": func(w *World, p *Player, psp *PSprite) {
		p.Ammo[AmCell]--
		if w.Random()&1 != 0 {
			w.flash(p, "PLASMAFLASH2")
		} else {
			w.flash(p, "PLASMAFLASH1")
		}
		w.spawnPlayerMissile(p.Mo, MTPlasma)
	},
	"FirePistol": func(w *World, p *Player, psp *PSprite) {
		w.startSound(p.Mo, "pistol")
		w.setMobjState(p.Mo, st("PLAY_ATK2"))
		p.Ammo[weaponInfos[p.ReadyWeapon].ammo]--
		w.flash(p, weaponInfos[p.ReadyWeapon].flash)
		w.gunShot(p.Mo, p.Refire == 0, w.bulletSlope(p.Mo))
	},
	"FireShotgun": func(w *World, p *Player, psp *PSprite) {
		w.startSound(p.Mo, "shotgn")
		w.setMobjState(p.Mo, st("PLAY_ATK2"))
		p.Ammo[weaponInfos[p.ReadyWeapon].ammo]--
		w.flash(p, weaponInfos[p.ReadyWeapon].flash)
		slope := w.bulletSlope(p.Mo)
		for range 7 {
			w.gunShot(p.Mo, false, slope)
		}
	},
	"FireShotgun2": func(w *World, p *Player, psp *PSprite) {
		w.startSound(p.Mo, "dshtgn")
		w.setMobjState(p.Mo, st("PLAY_ATK2"))
		p.Ammo[weaponInfos[p.ReadyWeapon].ammo] -= 2
		w.flash(p, weaponInfos[p.ReadyWeapon].flash)
		slope := w.bulletSlope(p.Mo)
		for range 20 {
			damage := 5 * (w.Random()%3 + 1)
			angle := p.Mo.Angle + Angle((w.Random()-w.Random())<<19)
			w.lineAttack(p.Mo, angle, MissileRange, slope+Fixed((w.Random()-w.Random())<<5), damage)
		}
	},
	"FireCGun": func(w *World, p *Player, psp *PSprite) {
		w.startSound(p.Mo, "pistol")
		ammo := weaponInfos[p.ReadyWeapon].ammo
		if p.Ammo[ammo] == 0 {
			return
		}
		w.setMobjState(p.Mo, st("PLAY_ATK2"))
		p.Ammo[ammo]--
		if psp.State == st("CHAIN2") {
			w.flash(p, "CHAINFLASH2")
		} else {
			w.flash(p, "CHAINFLASH1")
		}
		w.gunShot(p.Mo, p.Refire == 0, w.bulletSlope(p.Mo))
	},
	"Light0":        func(w *World, p *Player, psp *PSprite) { p.ExtraLight = 0 },
	"Light1":        func(w *World, p *Player, psp *PSprite) { p.ExtraLight = 1 },
	"Light2":        func(w *World, p *Player, psp *PSprite) { p.ExtraLight = 2 },
	"OpenShotgun2":  func(w *World, p *Player, psp *PSprite) { w.startSound(p.Mo, "dbopn") },
	"LoadShotgun2":  func(w *World, p *Player, psp *PSprite) { w.startSound(p.Mo, "dbload") },
	"CloseShotgun2": func(w *World, p *Player, psp *PSprite) { w.startSound(p.Mo, "dbcls"); refire(w, p, psp) },
	"BFGsound":      func(w *World, p *Player, psp *PSprite) { w.startSound(p.Mo, "bfg") },
}

func refire(w *World, p *Player, psp *PSprite) {
	if p.Cmd.Attack && p.PendingWeapon == WpNoChange && p.Health > 0 {
		p.Refire++
		w.fireWeapon(p)
	} else {
		p.Refire = 0
		w.checkAmmo(p)
	}
}

func bfgSpray(w *World, mo *Mobj) {
	for i := range 40 {
		an := mo.Angle - Ang90/2 + Ang90/40*Angle(i)
		w.aimLineAttack(mo.Target, an, 16*64*One)
		t := w.mp.lineTarget
		if t == nil {
			continue
		}
		w.SpawnMobj(t.X, t.Y, t.Z+t.Height>>2, MTExtraBFG)
		damage := 0
		for range 15 {
			damage += w.Random()&7 + 1
		}
		w.DamageMobj(t, mo.Target, mo.Target, damage)
	}
}
