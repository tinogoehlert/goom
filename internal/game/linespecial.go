package game

func (w *World) useSpecialLine(thing *Mobj, l *Line, side int) bool {
	if side != 0 {
		return false
	}
	if thing.Player == nil {
		if l.Flags&MLSecret != 0 {
			return false
		}
		switch l.Special {
		case 1, 32, 33, 34:
		default:
			return false
		}
	}
	sw := func(ok bool, again bool) {
		if ok {
			w.changeSwitchTexture(l, again)
		}
	}
	switch l.Special {
	case 1, 26, 27, 28, 31, 32, 33, 34, 117, 118:
		w.verticalDoor(l, thing)
	// switches
	case 7:
		sw(w.buildStairs(l, false), false)
	case 9:
		sw(w.doDonut(l), false)
	case 11:
		w.changeSwitchTexture(l, false)
		w.ExitLevel = true
	case 14:
		sw(w.doPlat(l, platRaiseAndChange, 32), false)
	case 15:
		sw(w.doPlat(l, platRaiseAndChange, 24), false)
	case 18:
		sw(w.doFloorLine(l, floorRaiseToNearest), false)
	case 20:
		sw(w.doPlat(l, platRaiseToNearestAndChange, 0), false)
	case 21:
		sw(w.doPlat(l, platDownWaitUpStay, 0), false)
	case 23:
		sw(w.doFloorLine(l, floorLowerToLowest), false)
	case 29:
		sw(w.doDoor(l, doorNormal), false)
	case 41:
		sw(w.doCeiling(l, ceilLowerToFloor), false)
	case 71:
		sw(w.doFloorLine(l, floorTurboLower), false)
	case 49:
		sw(w.doCeiling(l, ceilCrushAndRaise), false)
	case 50:
		sw(w.doDoor(l, doorClose), false)
	case 51:
		w.changeSwitchTexture(l, false)
		w.ExitLevel = true
		w.SecretExit = true
	case 55:
		sw(w.doFloorLine(l, floorRaiseCrush), false)
	case 101:
		sw(w.doFloorLine(l, floorRaise), false)
	case 102:
		sw(w.doFloorLine(l, floorLower), false)
	case 103:
		sw(w.doDoor(l, doorOpen), false)
	case 111:
		sw(w.doDoor(l, doorBlazeRaise), false)
	case 112:
		sw(w.doDoor(l, doorBlazeOpen), false)
	case 113:
		sw(w.doDoor(l, doorBlazeClose), false)
	case 122:
		sw(w.doPlat(l, platBlazeDWUS, 0), false)
	case 127:
		sw(w.buildStairs(l, true), false)
	case 131:
		sw(w.doFloorLine(l, floorRaiseTurbo), false)
	case 133, 135, 137:
		sw(w.doLockedDoor(l, doorBlazeOpen, thing), false)
	case 140:
		sw(w.doFloorLine(l, floorRaise512), false)
	// buttons
	case 42:
		sw(w.doDoor(l, doorClose), true)
	case 43:
		sw(w.doCeiling(l, ceilLowerToFloor), true)
	case 45:
		sw(w.doFloorLine(l, floorLower), true)
	case 60:
		sw(w.doFloorLine(l, floorLowerToLowest), true)
	case 61:
		sw(w.doDoor(l, doorOpen), true)
	case 62:
		sw(w.doPlat(l, platDownWaitUpStay, 1), true)
	case 63:
		sw(w.doDoor(l, doorNormal), true)
	case 64:
		sw(w.doFloorLine(l, floorRaise), true)
	case 66:
		sw(w.doPlat(l, platRaiseAndChange, 24), true)
	case 67:
		sw(w.doPlat(l, platRaiseAndChange, 32), true)
	case 65:
		sw(w.doFloorLine(l, floorRaiseCrush), true)
	case 68:
		sw(w.doPlat(l, platRaiseToNearestAndChange, 0), true)
	case 69:
		sw(w.doFloorLine(l, floorRaiseToNearest), true)
	case 70:
		sw(w.doFloorLine(l, floorTurboLower), true)
	case 114:
		sw(w.doDoor(l, doorBlazeRaise), true)
	case 115:
		sw(w.doDoor(l, doorBlazeOpen), true)
	case 116:
		sw(w.doDoor(l, doorBlazeClose), true)
	case 123:
		sw(w.doPlat(l, platBlazeDWUS, 0), true)
	case 132:
		sw(w.doFloorLine(l, floorRaiseTurbo), true)
	case 99, 134, 136:
		sw(w.doLockedDoor(l, doorBlazeOpen, thing), true)
	case 138:
		w.lightTurnOn(l, 255)
		w.changeSwitchTexture(l, true)
	case 139:
		w.lightTurnOn(l, 35)
		w.changeSwitchTexture(l, true)
	}
	return true
}

func (w *World) shootSpecialLine(thing *Mobj, l *Line) {
	if thing.Player == nil && l.Special != 46 {
		return
	}
	switch l.Special {
	case 24:
		if w.doFloorLine(l, floorRaise) {
			w.changeSwitchTexture(l, false)
		}
	case 46:
		w.doDoor(l, doorOpen)
		w.changeSwitchTexture(l, true)
	case 47:
		if w.doPlat(l, platRaiseToNearestAndChange, 0) {
			w.changeSwitchTexture(l, false)
		}
	}
}

func (w *World) crossSpecialLine(l *Line, side int, thing *Mobj) {
	if thing.Player == nil {
		switch thing.Type {
		case MTRocket, MTPlasma, MTBFG, MTTroopShot, MTHeadShot, MTBruiserShot:
			return
		}
		switch l.Special {
		case 39, 97, 125, 126, 4, 10, 88:
		default:
			return
		}
	}
	once := func() { l.Special = 0 }
	switch l.Special {
	// triggers (once)
	case 2:
		w.doDoor(l, doorOpen)
		once()
	case 3:
		w.doDoor(l, doorClose)
		once()
	case 4:
		w.doDoor(l, doorNormal)
		once()
	case 5:
		w.doFloorLine(l, floorRaise)
		once()
	case 6:
		w.doCeiling(l, ceilFastCrushAndRaise)
		once()
	case 8:
		w.buildStairs(l, false)
		once()
	case 10:
		w.doPlat(l, platDownWaitUpStay, 0)
		once()
	case 12:
		w.lightTurnOn(l, 0)
		once()
	case 13:
		w.lightTurnOn(l, 255)
		once()
	case 16:
		w.doDoor(l, doorClose30ThenOpen)
		once()
	case 17:
		for _, sec := range w.taggedSectors(l.Tag) {
			if sec.SpecialData == nil {
				w.spawnStrobeFlash(sec, slowDark, false)
			}
		}
		once()
	case 19:
		w.doFloorLine(l, floorLower)
		once()
	case 22:
		w.doPlat(l, platRaiseToNearestAndChange, 0)
		once()
	case 25:
		w.doCeiling(l, ceilCrushAndRaise)
		once()
	case 30:
		w.doFloorLine(l, floorRaiseToTexture)
		once()
	case 35:
		w.lightTurnOn(l, 35)
		once()
	case 36:
		w.doFloorLine(l, floorTurboLower)
		once()
	case 37:
		w.doFloorLine(l, floorLowerAndChange)
		once()
	case 38:
		w.doFloorLine(l, floorLowerToLowest)
		once()
	case 39:
		w.teleport(l, side, thing)
		once()
	case 40:
		w.doCeiling(l, ceilRaiseToHighest)
		w.doFloorLine(l, floorLowerToLowest)
		once()
	case 44:
		w.doCeiling(l, ceilLowerAndCrush)
		once()
	case 52:
		w.ExitLevel = true
	case 53:
		w.doPlat(l, platPerpetualRaise, 0)
		once()
	case 54:
		w.stopPlat(l)
		once()
	case 56:
		w.doFloorLine(l, floorRaiseCrush)
		once()
	case 57:
		w.ceilingCrushStop(l)
		once()
	case 58:
		w.doFloorLine(l, floorRaise24)
		once()
	case 59:
		w.doFloorLine(l, floorRaise24AndChange)
		once()
	case 104:
		w.turnTagLightsOff(l)
		once()
	case 108:
		w.doDoor(l, doorBlazeRaise)
		once()
	case 109:
		w.doDoor(l, doorBlazeOpen)
		once()
	case 100:
		w.buildStairs(l, true)
		once()
	case 110:
		w.doDoor(l, doorBlazeClose)
		once()
	case 119:
		w.doFloorLine(l, floorRaiseToNearest)
		once()
	case 121:
		w.doPlat(l, platBlazeDWUS, 0)
		once()
	case 124:
		w.ExitLevel = true
		w.SecretExit = true
	case 125:
		if thing.Player == nil {
			w.teleport(l, side, thing)
			once()
		}
	case 130:
		w.doFloorLine(l, floorRaiseTurbo)
		once()
	case 141:
		w.doCeiling(l, ceilSilentCrushAndRaise)
		once()
	// retriggers
	case 72:
		w.doCeiling(l, ceilLowerAndCrush)
	case 73:
		w.doCeiling(l, ceilCrushAndRaise)
	case 74:
		w.ceilingCrushStop(l)
	case 75:
		w.doDoor(l, doorClose)
	case 76:
		w.doDoor(l, doorClose30ThenOpen)
	case 77:
		w.doCeiling(l, ceilFastCrushAndRaise)
	case 79:
		w.lightTurnOn(l, 35)
	case 80:
		w.lightTurnOn(l, 0)
	case 81:
		w.lightTurnOn(l, 255)
	case 82:
		w.doFloorLine(l, floorLowerToLowest)
	case 83:
		w.doFloorLine(l, floorLower)
	case 84:
		w.doFloorLine(l, floorLowerAndChange)
	case 86:
		w.doDoor(l, doorOpen)
	case 87:
		w.doPlat(l, platPerpetualRaise, 0)
	case 88:
		w.doPlat(l, platDownWaitUpStay, 0)
	case 89:
		w.stopPlat(l)
	case 90:
		w.doDoor(l, doorNormal)
	case 91:
		w.doFloorLine(l, floorRaise)
	case 92:
		w.doFloorLine(l, floorRaise24)
	case 93:
		w.doFloorLine(l, floorRaise24AndChange)
	case 94:
		w.doFloorLine(l, floorRaiseCrush)
	case 95:
		w.doPlat(l, platRaiseToNearestAndChange, 0)
	case 96:
		w.doFloorLine(l, floorRaiseToTexture)
	case 97:
		w.teleport(l, side, thing)
	case 98:
		w.doFloorLine(l, floorTurboLower)
	case 105:
		w.doDoor(l, doorBlazeRaise)
	case 106:
		w.doDoor(l, doorBlazeOpen)
	case 107:
		w.doDoor(l, doorBlazeClose)
	case 120:
		w.doPlat(l, platBlazeDWUS, 0)
	case 126:
		if thing.Player == nil {
			w.teleport(l, side, thing)
		}
	case 128:
		w.doFloorLine(l, floorRaiseToNearest)
	case 129:
		w.doFloorLine(l, floorRaiseTurbo)
	}
}

func (w *World) playerInSpecialSector(p *Player) {
	sec := p.Mo.Subsector.Sector
	if p.Mo.Z != sec.FloorHeight {
		return
	}
	tick := w.LevelTime&0x1f == 0
	switch sec.Special {
	case 5:
		if p.Powers[PwIronFeet] == 0 && tick {
			w.DamageMobj(p.Mo, nil, nil, 10)
		}
	case 7:
		if p.Powers[PwIronFeet] == 0 && tick {
			w.DamageMobj(p.Mo, nil, nil, 5)
		}
	case 16, 4:
		if (p.Powers[PwIronFeet] == 0 || w.Random() < 5) && tick {
			w.DamageMobj(p.Mo, nil, nil, 20)
		}
	case 9:
		p.SecretCount++
		p.Message = "A secret is revealed!"
		w.startSound(p.Mo, "secret")
		sec.Special = 0
	case 11:
		p.Cheats &^= CheatGodMode
		if tick {
			w.DamageMobj(p.Mo, nil, nil, 20)
		}
		if p.Health <= 10 {
			w.ExitLevel = true
		}
	}
}
