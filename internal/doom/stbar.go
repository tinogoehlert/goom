package doom

import (
	"fmt"

	. "github.com/tinogoehlert/goom/internal/fixed"
	"github.com/tinogoehlert/goom/internal/game"
)

const (
	stY          = 168
	messageTics  = 4 * game.TicRate
	faceStraight = 0
	faceTurnR    = 3
	faceTurnL    = 4
	faceOuch     = 5
	faceEvil     = 6
	faceKill     = 7
)

type statusBar struct {
	v        *video
	border   string // flat beside the bar on wide screens
	face     string
	faceTics int
	priority int
	lastAtk  int // tics the attack button is held
	oldHP    int
	oldWeap  [game.NumWeapons]bool
	random   int
	facePain int

	msg     string
	msgTics int
	showMsg bool
}

func newStatusBar(v *video, border string) *statusBar {
	return &statusBar{v: v, border: border, oldHP: -1, showMsg: true}
}

func (s *statusBar) painLevel(p *game.Player) int {
	h := min(max(p.Health, 0), 100)
	return min((100-h)*5/101, 4)
}

func (s *statusBar) tick(w *game.World) {
	p := w.Player
	if p.Message != "" {
		if s.showMsg {
			s.msg, s.msgTics = p.Message, messageTics
		}
		p.Message = ""
	}
	if s.msgTics > 0 {
		s.msgTics--
	}
	s.random = (s.random*1103515245 + 12345) & 0x7fffffff
	s.updateFace(w, p)
	s.oldHP = p.Health
	s.oldWeap = p.WeaponOwned
}

func (s *statusBar) setFace(prio, tics int, name string) {
	if prio < s.priority {
		return
	}
	s.priority, s.faceTics, s.face = prio, tics, name
}

func (s *statusBar) updateFace(w *game.World, p *game.Player) {
	pain := s.painLevel(p)
	if s.faceTics > 0 {
		s.faceTics--
	} else {
		s.priority = 0
	}
	switch {
	case p.Health <= 0:
		s.priority = 9
		s.face = "STFDEAD0"
		return
	case p.Cheats&game.CheatGodMode != 0 || p.Powers[game.PwInvulnerability] != 0:
		s.setFace(4, 1, "STFGOD0")
	}
	// new weapon picked up: evil grin
	if p.BonusCount > 0 {
		for i, owned := range p.WeaponOwned {
			if owned && !s.oldWeap[i] {
				s.setFace(8, 2*game.TicRate, fmt.Sprintf("STFEVL%d", pain))
			}
		}
	}
	if p.DamageCount > 0 && p.Attacker != nil && p.Attacker != p.Mo {
		if s.oldHP-p.Health > 20 {
			s.setFace(7, game.TicRate, fmt.Sprintf("STFOUCH%d", pain))
		} else if p.Mo != nil {
			ang := PointToAngle2(p.Mo.X, p.Mo.Y, p.Attacker.X, p.Attacker.Y)
			diff := ang - p.Mo.Angle
			name := fmt.Sprintf("STFKILL%d", pain)
			if diff >= Ang45 && diff < Ang180 {
				name = fmt.Sprintf("STFTL%d0", pain)
			} else if diff >= Ang180 && diff < Ang180+Ang90+Ang45 {
				name = fmt.Sprintf("STFTR%d0", pain)
			}
			s.setFace(7, game.TicRate, name)
		}
	} else if p.DamageCount > 0 {
		if s.oldHP-p.Health > 20 {
			s.setFace(6, game.TicRate, fmt.Sprintf("STFOUCH%d", pain))
		} else {
			s.setFace(6, game.TicRate, fmt.Sprintf("STFKILL%d", pain))
		}
	}
	if p.AttackDown {
		s.lastAtk++
		if s.lastAtk > 2*game.TicRate {
			s.setFace(5, 1, fmt.Sprintf("STFKILL%d", pain))
		}
	} else {
		s.lastAtk = 0
	}
	// look around every half second, or when the pain level changed
	if s.priority == 0 && (s.faceTics == 0 || pain != s.facePain) {
		s.setFace(0, game.TicRate/2, fmt.Sprintf("STFST%d%d", pain, (s.random>>16)%3))
	}
	s.facePain = pain
}

// drawNum draws right aligned, ending at x.
func (s *statusBar) drawNum(x, y, n, digits int, prefix string) {
	w, _ := s.v.patchSize(prefix + "0")
	if n < 0 {
		n = 0
	}
	for i := 0; i < digits; i++ {
		x -= w
		s.v.named(x, y, fmt.Sprintf("%s%d", prefix, n%10))
		n /= 10
		if n == 0 {
			break
		}
	}
}

func (s *statusBar) drawArms(w *game.World, p *game.Player) {
	v := s.v
	v.named(104, 168, "STARMS")
	for i := 0; i < 6; i++ {
		owned := p.WeaponOwned[game.WeaponType(i+1)]
		if i == 1 && w.Mode == game.Commercial && p.WeaponOwned[game.WpSuperShotgun] {
			owned = true
		}
		prefix := "STGNUM"
		if owned {
			prefix = "STYSNUM"
		}
		v.named(111+(i%3)*12, 172+(i/3)*10, fmt.Sprintf("%s%d", prefix, i+2))
	}
}

func (s *statusBar) draw(w *game.World) {
	p := w.Player
	v := s.v
	if v.xoff > 0 {
		v.flatRect(s.border, 0, stY*v.scale, v.xoff, v.height)
		v.flatRect(s.border, v.width-v.xoff, stY*v.scale, v.width, v.height)
	}
	v.named(0, stY, "STBAR")
	if ammo := game.WeaponAmmo(p.ReadyWeapon); ammo != game.AmNoAmmo {
		s.drawNum(44, 171, p.Ammo[ammo], 3, "STTNUM")
	}
	s.drawNum(90, 171, p.Health, 3, "STTNUM")
	v.named(90, 171, "STTPRCNT")
	s.drawNum(221, 171, p.ArmorPoints, 3, "STTNUM")
	v.named(221, 171, "STTPRCNT")

	if w.Deathmatch != 0 {
		f := p.TotalFrags()
		s.drawNum(138, 171, abs(f), 2, "STTNUM")
		if f < 0 {
			wd, _ := s.v.patchSize("STTNUM0")
			x := 138 - 2*wd - 6
			if f <= -10 {
				x = 138 - 3*wd
			}
			s.v.named(x, 171, "STTMINUS")
		}
	} else {
		s.drawArms(w, p)
	}

	if s.face != "" {
		v.named(143, 168, s.face)
	}

	keyY := [3]int{171, 181, 191}
	for k := 0; k < 3; k++ {
		switch {
		case p.Cards[k+game.SkullBlue]:
			v.named(239, keyY[k], fmt.Sprintf("STKEYS%d", k+3))
		case p.Cards[k]:
			v.named(239, keyY[k], fmt.Sprintf("STKEYS%d", k))
		}
	}

	ammoY := [game.NumAmmo]int{173, 179, 191, 185}
	for a := 0; a < int(game.NumAmmo); a++ {
		s.drawNum(288, ammoY[a], p.Ammo[a], 3, "STYSNUM")
		s.drawNum(314, ammoY[a], p.MaxAmmo[a], 3, "STYSNUM")
	}
}

func (s *statusBar) drawMessage() {
	if s.msgTics > 0 {
		s.v.text(0, 0, s.msg)
	}
}

func paletteFor(p *game.Player) int {
	cnt := p.DamageCount
	if p.Powers[game.PwStrength] != 0 {
		if bz := 12 - (p.Powers[game.PwStrength] >> 6); bz > cnt {
			cnt = bz
		}
	}
	switch {
	case cnt > 0:
		return min((cnt+7)>>3, 8)
	case p.BonusCount > 0:
		return 8 + min((p.BonusCount+7)>>3, 4)
	case p.Powers[game.PwIronFeet] > 4*32 || p.Powers[game.PwIronFeet]&8 != 0:
		return 13
	}
	return 0
}
