package game

// Cheats return the message to show.

func (w *World) CheatGod() string {
	p := w.Player
	p.Cheats ^= CheatGodMode
	if p.Cheats&CheatGodMode != 0 {
		if p.Mo != nil {
			p.Mo.Health = 100
		}
		p.Health = 100
		return "Degreelessness Mode On"
	}
	return "Degreelessness Mode Off"
}

func (w *World) CheatAmmo(keys bool) string {
	p := w.Player
	p.ArmorPoints, p.ArmorType = 200, 2
	for wp := WpFist; wp < NumWeapons; wp++ {
		if wp == WpSuperShotgun && w.Mode != Commercial {
			continue
		}
		if (wp == WpPlasma || wp == WpBFG) && w.Mode == Shareware {
			continue
		}
		p.WeaponOwned[wp] = true
	}
	for a := range p.Ammo {
		p.Ammo[a] = p.MaxAmmo[a]
	}
	if !keys {
		return "Ammo (no keys) Added"
	}
	for c := range p.Cards {
		p.Cards[c] = true
	}
	return "Very Happy Ammo Added"
}

func (w *World) CheatNoClipToggle() string {
	p := w.Player
	p.Cheats ^= CheatNoClip
	if p.Cheats&CheatNoClip != 0 {
		return "No Clipping Mode ON"
	}
	return "No Clipping Mode OFF"
}

func (w *World) CheatChainsaw() string {
	p := w.Player
	p.WeaponOwned[WpChainsaw] = true
	p.Powers[PwInvulnerability] = 1
	return "... doesn't suck - GM"
}

// CheatPower toggles a power up: v, s, i, r, a or l (idbehold).
func (w *World) CheatPower(c byte) string {
	powers := map[byte]int{'v': PwInvulnerability, 's': PwStrength, 'i': PwInvisibility, 'r': PwIronFeet, 'a': PwAllMap, 'l': PwInfrared}
	pw, ok := powers[c]
	if !ok {
		return ""
	}
	p := w.Player
	if p.Powers[pw] == 0 {
		w.givePower(p, pw)
	} else if pw == PwStrength {
		p.Powers[pw] = 0
	} else {
		p.Powers[pw] = 1
	}
	return "Power-up Toggled"
}

func (p *Player) Reborn() { p.State = PlayerReborn; p.Mo = nil }
