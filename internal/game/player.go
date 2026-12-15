package game

import (
	. "github.com/tinogoehlert/goom/internal/fixed"
)

// WeaponType identifies a weapon.
type WeaponType int

// Weapons.
const (
	WpFist WeaponType = iota
	WpPistol
	WpShotgun
	WpChaingun
	WpMissile
	WpPlasma
	WpBFG
	WpChainsaw
	WpSuperShotgun
	NumWeapons
	WpNoChange = NumWeapons
)

// AmmoType identifies an ammo kind.
type AmmoType int

// Ammo types.
const (
	AmClip AmmoType = iota
	AmShell
	AmCell
	AmMisl
	NumAmmo
	AmNoAmmo = NumAmmo
)

// Powers.
const (
	PwInvulnerability = iota
	PwStrength
	PwInvisibility
	PwIronFeet
	PwAllMap
	PwInfrared
	NumPowers
)

// Keys.
const (
	CardBlue = iota
	CardYellow
	CardRed
	SkullBlue
	SkullYellow
	SkullRed
	NumCards
)

// Power durations in tics.
const (
	InvulnTics = 30 * TicRate
	InvisTics  = 60 * TicRate
	InfraTics  = 120 * TicRate
	IronTics   = 60 * TicRate
)

// Cheat flags.
const (
	CheatNoClip = 1 << iota
	CheatGodMode
)

// PlayerState is the life state of the player.
type PlayerState int

// Player states.
const (
	PlayerLive PlayerState = iota
	PlayerDead
	PlayerReborn
)

// Player sprite slots.
const (
	PsWeapon = iota
	PsFlash
	NumPSprites
)

// PSprite is an overlay sprite (weapon or muzzle flash).
type PSprite struct {
	State  *State
	Tics   int
	SX, SY Fixed

	prevSX, prevSY, curSX, curSY Fixed
	prevValid                    bool
}

// TicCmd is the input of one tic.
type TicCmd struct {
	Forward, Side int // movement, see ForwardMove/SideMove
	AngleTurn     int // angle delta in units of 1<<16
	Attack, Use   bool
	ChangeWeapon  bool
	Weapon        WeaponType
}

// Movement speeds [walk, run].
var (
	ForwardMove = [2]int{0x19, 0x32}
	SideMove    = [2]int{0x18, 0x28}
	AngleTurn   = [3]int{640, 1280, 320}
)

type Player struct {
	Num             int // player slot
	Mo              *Mobj
	State           PlayerState
	Cmd             TicCmd
	ViewZ           Fixed
	prevViewZ       Fixed
	prevViewValid   bool
	ViewHeight      Fixed
	DeltaViewHeight Fixed
	Bob             Fixed

	Health      int
	ArmorPoints int
	ArmorType   int
	Powers      [NumPowers]int
	Cards       [NumCards]bool
	Backpack    bool

	ReadyWeapon   WeaponType
	PendingWeapon WeaponType
	WeaponOwned   [NumWeapons]bool
	Ammo          [NumAmmo]int
	MaxAmmo       [NumAmmo]int

	AttackDown, UseDown bool
	Cheats              int
	Refire              int

	KillCount, ItemCount, SecretCount int
	Message                           string
	DamageCount, BonusCount           int
	Attacker                          *Mobj
	ExtraLight                        int
	FixedColormap                     int
	PSprites                          [NumPSprites]PSprite
	DidSecret                         bool
	Frags                             [MaxPlayers]int
	onGround                          bool
}

var defaultMaxAmmo = [NumAmmo]int{200, 50, 300, 50}

func NewPlayer() *Player {
	p := &Player{}
	p.reborn()
	return p
}

// reborn keeps the level statistics.
func (p *Player) reborn() {
	*p = Player{Num: p.Num, KillCount: p.KillCount, ItemCount: p.ItemCount, SecretCount: p.SecretCount, Frags: p.Frags}
	p.UseDown, p.AttackDown = true, true
	p.State = PlayerLive
	p.Health = 100
	p.ReadyWeapon, p.PendingWeapon = WpPistol, WpPistol
	p.WeaponOwned[WpFist] = true
	p.WeaponOwned[WpPistol] = true
	p.Ammo[AmClip] = 50
	p.MaxAmmo = defaultMaxAmmo
}

func (p *Player) PrepareForNextLevel() {
	p.Powers = [NumPowers]int{}
	p.Cards = [NumCards]bool{}
	if p.Mo != nil {
		p.Mo.Flags &^= MFShadow
	}
	p.ExtraLight = 0
	p.FixedColormap = 0
	p.DamageCount = 0
	p.BonusCount = 0
	p.Mo = nil
	p.Attacker = nil
	for i := range p.PSprites {
		p.PSprites[i].State = nil
	}
}

func (w *World) thrust(p *Player, angle Angle, move Fixed) {
	p.Mo.MomX += Mul(move, Cos(angle))
	p.Mo.MomY += Mul(move, Sin(angle))
}

func (w *World) calcHeight(p *Player) {
	mo := p.Mo
	p.Bob = (Mul(mo.MomX, mo.MomX) + Mul(mo.MomY, mo.MomY)) >> 2
	if p.Bob > 0x100000 {
		p.Bob = 0x100000
	}
	if !p.onGround {
		p.ViewZ = mo.Z + p.ViewHeight
		if p.ViewZ > mo.CeilingZ-4*One {
			p.ViewZ = mo.CeilingZ - 4*One
		}
		return
	}
	angle := (FineAngles / 20 * w.LevelTime) & FineMask
	bob := Mul(p.Bob/2, FineSine[angle])
	if p.State == PlayerLive {
		p.ViewHeight += p.DeltaViewHeight
		if p.ViewHeight > ViewHeight {
			p.ViewHeight = ViewHeight
			p.DeltaViewHeight = 0
		}
		if p.ViewHeight < ViewHeight/2 {
			p.ViewHeight = ViewHeight / 2
			if p.DeltaViewHeight <= 0 {
				p.DeltaViewHeight = 1
			}
		}
		if p.DeltaViewHeight != 0 {
			p.DeltaViewHeight += One / 4
			if p.DeltaViewHeight == 0 {
				p.DeltaViewHeight = 1
			}
		}
	}
	p.ViewZ = mo.Z + p.ViewHeight + bob
	if p.ViewZ > mo.CeilingZ-4*One {
		p.ViewZ = mo.CeilingZ - 4*One
	}
}

func (w *World) movePlayer(p *Player) {
	cmd := &p.Cmd
	mo := p.Mo
	mo.Angle += Angle(cmd.AngleTurn << 16)
	p.onGround = mo.Z <= mo.FloorZ
	if cmd.Forward != 0 && p.onGround {
		w.thrust(p, mo.Angle, Fixed(cmd.Forward*2048))
	}
	if cmd.Side != 0 && p.onGround {
		w.thrust(p, mo.Angle-Ang90, Fixed(cmd.Side*2048))
	}
	if (cmd.Forward != 0 || cmd.Side != 0) && mo.State == st("PLAY") {
		w.setMobjState(mo, st("PLAY_RUN1"))
	}
}

func (w *World) deathThink(p *Player) {
	w.movePsprites(p)
	if p.ViewHeight > 6*One {
		p.ViewHeight -= One
	}
	if p.ViewHeight < 6*One {
		p.ViewHeight = 6 * One
	}
	p.DeltaViewHeight = 0
	p.onGround = p.Mo.Z <= p.Mo.FloorZ
	w.calcHeight(p)
	const ang5 = Ang90 / 18
	if p.Attacker != nil && p.Attacker != p.Mo {
		angle := PointToAngle2(p.Mo.X, p.Mo.Y, p.Attacker.X, p.Attacker.Y)
		delta := angle - p.Mo.Angle
		if delta < ang5 || delta > ^ang5 {
			p.Mo.Angle = angle
			if p.DamageCount > 0 {
				p.DamageCount--
			}
		} else if delta < Ang180 {
			p.Mo.Angle += ang5
		} else {
			p.Mo.Angle -= ang5
		}
	} else if p.DamageCount > 0 {
		p.DamageCount--
	}
	if p.Cmd.Use {
		p.State = PlayerReborn
	}
}

func (w *World) playerThink(p *Player) {
	if p.Mo == nil {
		return
	}
	if p.Cheats&CheatNoClip != 0 {
		p.Mo.Flags |= MFNoClip
	} else {
		p.Mo.Flags &^= MFNoClip
	}
	cmd := &p.Cmd
	if p.Mo.Flags&MFJustAttacked != 0 {
		cmd.AngleTurn = 0
		cmd.Forward = 0xc800 / 512
		cmd.Side = 0
		p.Mo.Flags &^= MFJustAttacked
	}
	if p.State == PlayerDead {
		w.deathThink(p)
		return
	}
	if p.Mo.ReactionTime > 0 {
		p.Mo.ReactionTime--
	} else {
		w.movePlayer(p)
	}
	w.calcHeight(p)
	if p.Mo.Subsector.Sector.Special != 0 {
		w.playerInSpecialSector(p)
	}
	if cmd.ChangeWeapon {
		nw := cmd.Weapon
		if nw == WpFist && p.WeaponOwned[WpChainsaw] && !(p.ReadyWeapon == WpChainsaw && p.Powers[PwStrength] != 0) {
			nw = WpChainsaw
		}
		if w.Mode == Commercial && nw == WpShotgun && p.WeaponOwned[WpSuperShotgun] && p.ReadyWeapon != WpSuperShotgun {
			nw = WpSuperShotgun
		}
		if nw >= 0 && nw < NumWeapons && p.WeaponOwned[nw] && nw != p.ReadyWeapon {
			if (nw != WpPlasma && nw != WpBFG) || w.Mode != Shareware {
				p.PendingWeapon = nw
			}
		}
	}
	if cmd.Use {
		if !p.UseDown {
			w.useLines(p)
			p.UseDown = true
		}
	} else {
		p.UseDown = false
	}
	w.movePsprites(p)

	if p.Powers[PwStrength] != 0 {
		p.Powers[PwStrength]++
	}
	if p.Powers[PwInvulnerability] > 0 {
		p.Powers[PwInvulnerability]--
	}
	if p.Powers[PwInvisibility] > 0 {
		p.Powers[PwInvisibility]--
		if p.Powers[PwInvisibility] == 0 {
			p.Mo.Flags &^= MFShadow
		}
	}
	if p.Powers[PwInfrared] > 0 {
		p.Powers[PwInfrared]--
	}
	if p.Powers[PwIronFeet] > 0 {
		p.Powers[PwIronFeet]--
	}
	if p.DamageCount > 0 {
		p.DamageCount--
	}
	if p.BonusCount > 0 {
		p.BonusCount--
	}
	switch {
	case p.Powers[PwInvulnerability] != 0:
		if v := p.Powers[PwInvulnerability]; v > 4*32 || v&8 != 0 {
			p.FixedColormap = 32 // inverse colormap
		} else {
			p.FixedColormap = 0
		}
	case p.Powers[PwInfrared] != 0:
		if v := p.Powers[PwInfrared]; v > 4*32 || v&8 != 0 {
			p.FixedColormap = 1
		} else {
			p.FixedColormap = 0
		}
	default:
		p.FixedColormap = 0
	}
}
