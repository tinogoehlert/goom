package game

import . "github.com/tinogoehlert/goom/internal/fixed"

type doorType int

const (
	doorNormal doorType = iota
	doorClose30ThenOpen
	doorClose
	doorOpen
	doorRaiseIn5Mins
	doorBlazeRaise
	doorBlazeOpen
	doorBlazeClose
)

const (
	doorSpeed = One * 2
	doorWait  = 150
)

type door struct {
	thinkerBase
	typ       doorType
	sector    *Sector
	topHeight Fixed
	speed     Fixed
	direction int
	topWait   int
	countdown int
}

func (d *door) think(w *World) {
	sec := d.sector
	switch d.direction {
	case 0:
		d.countdown--
		if d.countdown == 0 {
			switch d.typ {
			case doorBlazeRaise:
				d.direction = -1
				w.startSound(&sec.SoundOrg, "bdcls")
			case doorNormal:
				d.direction = -1
				w.startSound(&sec.SoundOrg, "dorcls")
			case doorClose30ThenOpen:
				d.direction = 1
				w.startSound(&sec.SoundOrg, "doropn")
			}
		}
	case 2:
		d.countdown--
		if d.countdown == 0 && d.typ == doorRaiseIn5Mins {
			d.direction = 1
			d.typ = doorNormal
			w.startSound(&sec.SoundOrg, "doropn")
		}
	case -1:
		res := w.movePlane(sec, d.speed, sec.FloorHeight, false, true, -1)
		if res == movePastDest {
			switch d.typ {
			case doorBlazeRaise, doorBlazeClose:
				sec.SpecialData = nil
				d.remove()
				w.startSound(&sec.SoundOrg, "bdcls")
			case doorNormal, doorClose:
				sec.SpecialData = nil
				d.remove()
			case doorClose30ThenOpen:
				d.direction = 0
				d.countdown = TicRate * 30
			}
		} else if res == moveCrushed && d.typ != doorBlazeClose && d.typ != doorClose {
			d.direction = 1
			w.startSound(&sec.SoundOrg, "doropn")
		}
	case 1:
		if w.movePlane(sec, d.speed, d.topHeight, false, true, 1) == movePastDest {
			switch d.typ {
			case doorBlazeRaise, doorNormal:
				d.direction = 0
				d.countdown = d.topWait
			case doorClose30ThenOpen, doorBlazeOpen, doorOpen:
				sec.SpecialData = nil
				d.remove()
			}
		}
	}
}

func (w *World) newDoor(sec *Sector, typ doorType) *door {
	d := &door{typ: typ, sector: sec, topWait: doorWait, speed: doorSpeed}
	sec.SpecialData = d
	w.addThinker(d)
	switch typ {
	case doorBlazeClose:
		d.topHeight = lowestCeilingSurrounding(sec) - 4*One
		d.direction = -1
		d.speed = doorSpeed * 4
		w.startSound(&sec.SoundOrg, "bdcls")
	case doorClose:
		d.topHeight = lowestCeilingSurrounding(sec) - 4*One
		d.direction = -1
		w.startSound(&sec.SoundOrg, "dorcls")
	case doorClose30ThenOpen:
		d.topHeight = sec.CeilingHeight
		d.direction = -1
		w.startSound(&sec.SoundOrg, "dorcls")
	case doorBlazeRaise, doorBlazeOpen:
		d.direction = 1
		d.topHeight = lowestCeilingSurrounding(sec) - 4*One
		d.speed = doorSpeed * 4
		if d.topHeight != sec.CeilingHeight {
			w.startSound(&sec.SoundOrg, "bdopn")
		}
	case doorNormal, doorOpen:
		d.direction = 1
		d.topHeight = lowestCeilingSurrounding(sec) - 4*One
		if d.topHeight != sec.CeilingHeight {
			w.startSound(&sec.SoundOrg, "doropn")
		}
	}
	return d
}

func (w *World) doDoorTag(tag int, typ doorType) bool {
	rtn := false
	for _, sec := range w.taggedSectors(tag) {
		if sec.SpecialData != nil {
			continue
		}
		rtn = true
		w.newDoor(sec, typ)
	}
	return rtn
}

func (w *World) doDoor(l *Line, typ doorType) bool { return w.doDoorTag(l.Tag, typ) }

func (w *World) keyCheck(p *Player, special int, object string) bool {
	if p == nil {
		return false
	}
	var card, skull int
	var color string
	switch special {
	case 26, 32, 99, 133:
		card, skull, color = CardBlue, SkullBlue, "blue"
	case 27, 34, 136, 137:
		card, skull, color = CardYellow, SkullYellow, "yellow"
	case 28, 33, 134, 135:
		card, skull, color = CardRed, SkullRed, "red"
	default:
		return true
	}
	if p.Cards[card] || p.Cards[skull] {
		return true
	}
	p.Message = "You need a " + color + " key to " + object
	w.startSound(p.Mo, "oof")
	return false
}

func (w *World) doLockedDoor(l *Line, typ doorType, thing *Mobj) bool {
	if !w.keyCheck(thing.Player, l.Special, "activate this object") {
		return false
	}
	return w.doDoor(l, typ)
}

// verticalDoor handles doors used directly.
func (w *World) verticalDoor(l *Line, thing *Mobj) {
	switch l.Special {
	case 26, 27, 28, 32, 33, 34:
		if !w.keyCheck(thing.Player, l.Special, "open this door") {
			return
		}
	}
	if l.SideNum[1] < 0 {
		return
	}
	sec := w.Level.Sides[l.SideNum[1]].Sector
	if sec.SpecialData != nil {
		if d, ok := sec.SpecialData.(*door); ok {
			switch l.Special {
			case 1, 26, 27, 28, 117:
				if d.direction == -1 {
					d.direction = 1
				} else if thing.Player != nil {
					d.direction = -1
				}
			}
		}
		return
	}
	switch l.Special {
	case 117, 118:
		w.startSound(&sec.SoundOrg, "bdopn")
	default:
		w.startSound(&sec.SoundOrg, "doropn")
	}
	d := &door{sector: sec, direction: 1, speed: doorSpeed, topWait: doorWait}
	sec.SpecialData = d
	w.addThinker(d)
	switch l.Special {
	case 1, 26, 27, 28:
		d.typ = doorNormal
	case 31, 32, 33, 34:
		d.typ = doorOpen
		l.Special = 0
	case 117:
		d.typ = doorBlazeRaise
		d.speed = doorSpeed * 4
	case 118:
		d.typ = doorBlazeOpen
		l.Special = 0
		d.speed = doorSpeed * 4
	}
	d.topHeight = lowestCeilingSurrounding(sec) - 4*One
}
