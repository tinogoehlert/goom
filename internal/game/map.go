package game

import (
	. "github.com/tinogoehlert/goom/internal/fixed"
	"math"
)

func (w *World) blockRange(box *[4]Fixed, extra Fixed) (xl, xh, yl, yh int) {
	l := w.Level
	xl = int((box[BoxLeft] - l.BmapOrgX - extra) >> mapBlockShift)
	xh = int((box[BoxRight] - l.BmapOrgX + extra) >> mapBlockShift)
	yl = int((box[BoxBottom] - l.BmapOrgY - extra) >> mapBlockShift)
	yh = int((box[BoxTop] - l.BmapOrgY + extra) >> mapBlockShift)
	return
}

func (w *World) setupCheck(mo *Mobj, x, y Fixed) {
	m := &w.mp
	m.tmThing = mo
	m.tmFlags = mo.Flags
	m.tmX, m.tmY = x, y
	m.tmBBox[BoxTop] = y + mo.Radius
	m.tmBBox[BoxBottom] = y - mo.Radius
	m.tmBBox[BoxRight] = x + mo.Radius
	m.tmBBox[BoxLeft] = x - mo.Radius
	ss := w.Level.PointInSubsector(x, y)
	m.ceilingLine = nil
	m.tmFloorZ = ss.Sector.FloorHeight
	m.tmDropoffZ = ss.Sector.FloorHeight
	m.tmCeilingZ = ss.Sector.CeilingHeight
	w.validCount++
	m.specHit = m.specHit[:0]
}

// teleportMove moves a thing, killing anything in the way (telefrag).
func (w *World) teleportMove(mo *Mobj, x, y Fixed) bool {
	w.setupCheck(mo, x, y)
	m := &w.mp
	xl, xh, yl, yh := w.blockRange(&m.tmBBox, MaxRadius)
	stomp := func(th *Mobj) bool {
		if th.Flags&MFShootable == 0 {
			return true
		}
		blockdist := th.Radius + m.tmThing.Radius
		if Abs(th.X-m.tmX) >= blockdist || Abs(th.Y-m.tmY) >= blockdist || th == m.tmThing {
			return true
		}
		if m.tmThing.Player == nil && !(w.Mode == Commercial && w.Map == 30) {
			return false
		}
		w.DamageMobj(th, m.tmThing, m.tmThing, 10000)
		return true
	}
	for bx := xl; bx <= xh; bx++ {
		for by := yl; by <= yh; by++ {
			if !w.blockThingsIterator(bx, by, stomp) {
				return false
			}
		}
	}
	w.unsetThingPosition(mo)
	mo.FloorZ = m.tmFloorZ
	mo.CeilingZ = m.tmCeilingZ
	mo.X, mo.Y = x, y
	w.setThingPosition(mo)
	return true
}

func (w *World) checkLine(ld *Line) bool {
	m := &w.mp
	if m.tmBBox[BoxRight] <= ld.BBox[BoxLeft] || m.tmBBox[BoxLeft] >= ld.BBox[BoxRight] ||
		m.tmBBox[BoxTop] <= ld.BBox[BoxBottom] || m.tmBBox[BoxBottom] >= ld.BBox[BoxTop] {
		return true
	}
	if boxOnLineSide(&m.tmBBox, ld) != -1 {
		return true
	}
	if ld.BackSector == nil {
		return false // one sided
	}
	if m.tmThing.Flags&MFMissile == 0 {
		if ld.Flags&MLBlocking != 0 {
			return false
		}
		if m.tmThing.Player == nil && ld.Flags&MLBlockMonsters != 0 {
			return false
		}
	}
	w.lineOpening(ld)
	if m.openTop < m.tmCeilingZ {
		m.tmCeilingZ = m.openTop
		m.ceilingLine = ld
	}
	if m.openBottom > m.tmFloorZ {
		m.tmFloorZ = m.openBottom
	}
	if m.lowFloor < m.tmDropoffZ {
		m.tmDropoffZ = m.lowFloor
	}
	if ld.Special != 0 {
		m.specHit = append(m.specHit, ld)
	}
	return true
}

func (w *World) checkThing(th *Mobj) bool {
	m := &w.mp
	if th.Flags&(MFSolid|MFSpecial|MFShootable) == 0 {
		return true
	}
	tm := m.tmThing
	blockdist := th.Radius + tm.Radius
	if Abs(th.X-m.tmX) >= blockdist || Abs(th.Y-m.tmY) >= blockdist || th == tm {
		return true
	}
	if tm.Flags&MFSkullFly != 0 {
		damage := (w.Random()%8 + 1) * tm.Info.Damage
		w.DamageMobj(th, tm, tm, damage)
		tm.Flags &^= MFSkullFly
		tm.MomX, tm.MomY, tm.MomZ = 0, 0, 0
		w.setMobjState(tm, tm.Info.Spawn)
		return false
	}
	if tm.Flags&MFMissile != 0 {
		if tm.Z > th.Z+th.Height || tm.Z+tm.Height < th.Z {
			return true
		}
		if tm.Target != nil && (tm.Target.Type == th.Type ||
			(tm.Target.Type == MTKnight && th.Type == MTBruiser) ||
			(tm.Target.Type == MTBruiser && th.Type == MTKnight)) {
			if th == tm.Target {
				return true
			}
			if th.Type != MTPlayer {
				return false // explode, but no infighting damage
			}
		}
		if th.Flags&MFShootable == 0 {
			return th.Flags&MFSolid == 0
		}
		damage := (w.Random()%8 + 1) * tm.Info.Damage
		w.DamageMobj(th, tm, tm.Target, damage)
		return false
	}
	if th.Flags&MFSpecial != 0 {
		solid := th.Flags&MFSolid != 0
		if m.tmFlags&MFPickup != 0 {
			w.touchSpecialThing(th, tm)
		}
		return !solid
	}
	return th.Flags&MFSolid == 0
}

// checkPosition also fills in floor/ceiling heights and touched specials.
func (w *World) checkPosition(mo *Mobj, x, y Fixed) bool {
	w.setupCheck(mo, x, y)
	m := &w.mp
	if m.tmFlags&MFNoClip != 0 {
		return true
	}
	xl, xh, yl, yh := w.blockRange(&m.tmBBox, MaxRadius)
	for bx := xl; bx <= xh; bx++ {
		for by := yl; by <= yh; by++ {
			if !w.blockThingsIterator(bx, by, w.checkThing) {
				return false
			}
		}
	}
	xl, xh, yl, yh = w.blockRange(&m.tmBBox, 0)
	for bx := xl; bx <= xh; bx++ {
		for by := yl; by <= yh; by++ {
			if !w.blockLinesIterator(bx, by, w.checkLine) {
				return false
			}
		}
	}
	return true
}

func (w *World) tryMove(mo *Mobj, x, y Fixed) bool {
	m := &w.mp
	m.floatOk = false
	if !w.checkPosition(mo, x, y) {
		return false
	}
	if mo.Flags&MFNoClip == 0 {
		if m.tmCeilingZ-m.tmFloorZ < mo.Height {
			return false
		}
		m.floatOk = true
		if mo.Flags&MFTeleport == 0 && m.tmCeilingZ-mo.Z < mo.Height {
			return false
		}
		if mo.Flags&MFTeleport == 0 && m.tmFloorZ-mo.Z > 24*One {
			return false
		}
		if mo.Flags&(MFDropOff|MFFloat) == 0 && m.tmFloorZ-m.tmDropoffZ > 24*One {
			return false
		}
	}
	w.unsetThingPosition(mo)
	oldx, oldy := mo.X, mo.Y
	mo.FloorZ = m.tmFloorZ
	mo.CeilingZ = m.tmCeilingZ
	mo.X, mo.Y = x, y
	w.setThingPosition(mo)
	if mo.Flags&(MFTeleport|MFNoClip) == 0 {
		hits := append([]*Line(nil), m.specHit...)
		for i := len(hits) - 1; i >= 0; i-- {
			ld := hits[i]
			side := pointOnLineSide(mo.X, mo.Y, ld)
			oldSide := pointOnLineSide(oldx, oldy, ld)
			if side != oldSide && ld.Special != 0 {
				w.crossSpecialLine(ld, oldSide, mo)
			}
		}
	}
	return true
}

// thingHeightClip returns false if the thing no longer fits.
func (w *World) thingHeightClip(mo *Mobj) bool {
	onFloor := mo.Z == mo.FloorZ
	w.checkPosition(mo, mo.X, mo.Y)
	mo.FloorZ = w.mp.tmFloorZ
	mo.CeilingZ = w.mp.tmCeilingZ
	if onFloor {
		mo.Z = mo.FloorZ
	} else if mo.Z+mo.Height > mo.CeilingZ {
		mo.Z = mo.CeilingZ - mo.Height
	}
	return mo.CeilingZ-mo.FloorZ >= mo.Height
}

// slideGap keeps a sliding mobj off the wall so rounding cannot push it in.
const slideGap = One / 128

// slideAlong projects (x, y) onto the wall. Vanilla used fine angles here,
// which stuck the player on walls a few degrees off the axes.
func slideAlong(ld *Line, x, y Fixed) (Fixed, Fixed) {
	switch ld.SlopeType {
	case stHorizontal:
		return x, 0
	case stVertical:
		return 0, y
	}
	ux, uy := lineUnit(ld)
	along := Mul(x, ux) + Mul(y, uy)
	// keep vanilla's speed, which used the approximate move length
	if l := int64(math.Sqrt(float64(int64(x)*int64(x) + int64(y)*int64(y)))); l > 0 {
		along = Fixed(int64(along) * int64(ApproxDistance(x, y)) / l)
	}
	return Mul(along, ux), Mul(along, uy)
}

// slideAway is a slideGap step from the wall to mo's side.
func slideAway(ld *Line, mo *Mobj) (Fixed, Fixed) {
	ux, uy := lineUnit(ld)
	x, y := Mul(slideGap, uy), -Mul(slideGap, ux) // the front is to the right
	if pointOnLineSide(mo.X, mo.Y, ld) == 1 {
		return -x, -y
	}
	return x, y
}

func lineUnit(ld *Line) (Fixed, Fixed) {
	dx, dy := int64(ld.Dx>>8), int64(ld.Dy>>8)
	length := int64(math.Sqrt(float64(dx*dx + dy*dy))) // exact: correctly rounded
	return Fixed(dx << FracBits / length), Fixed(dy << FracBits / length)
}

func (w *World) slideTraverse(in *intercept) bool {
	m := &w.mp
	li := in.line
	blocking := func() bool {
		if in.frac < m.bestSlideFrac {
			m.bestSlideFrac = in.frac
			m.bestSlideLine = li
		}
		return false
	}
	if li.Flags&MLTwoSided == 0 || li.BackSector == nil {
		if pointOnLineSide(m.slideMo.X, m.slideMo.Y, li) != 0 {
			return true // don't hit the back side
		}
		return blocking()
	}
	w.lineOpening(li)
	if m.openRange < m.slideMo.Height || m.openTop-m.slideMo.Z < m.slideMo.Height || m.openBottom-m.slideMo.Z > 24*One {
		return blocking()
	}
	return true
}

func (w *World) slideMove(mo *Mobj) {
	m := &w.mp
	m.slideMo = mo
	stairStep := func() {
		if !w.tryMove(mo, mo.X, mo.Y+mo.MomY) {
			w.tryMove(mo, mo.X+mo.MomX, mo.Y)
		}
	}
	for hit := 1; ; hit++ {
		if hit == 3 {
			stairStep()
			return
		}
		var leadx, leady, trailx, traily Fixed
		if mo.MomX > 0 {
			leadx, trailx = mo.X+mo.Radius, mo.X-mo.Radius
		} else {
			leadx, trailx = mo.X-mo.Radius, mo.X+mo.Radius
		}
		if mo.MomY > 0 {
			leady, traily = mo.Y+mo.Radius, mo.Y-mo.Radius
		} else {
			leady, traily = mo.Y-mo.Radius, mo.Y+mo.Radius
		}
		m.bestSlideFrac = One + 1
		w.pathTraverse(leadx, leady, leadx+mo.MomX, leady+mo.MomY, ptAddLines, w.slideTraverse)
		w.pathTraverse(trailx, leady, trailx+mo.MomX, leady+mo.MomY, ptAddLines, w.slideTraverse)
		w.pathTraverse(leadx, traily, leadx+mo.MomX, traily+mo.MomY, ptAddLines, w.slideTraverse)
		if m.bestSlideFrac == One+1 {
			stairStep()
			return
		}
		m.bestSlideFrac -= 0x800
		if m.bestSlideFrac > 0 {
			nx := Mul(mo.MomX, m.bestSlideFrac)
			ny := Mul(mo.MomY, m.bestSlideFrac)
			if !w.tryMove(mo, mo.X+nx, mo.Y+ny) {
				stairStep()
				return
			}
		}
		m.bestSlideFrac = One - (m.bestSlideFrac + 0x800)
		if m.bestSlideFrac > One {
			m.bestSlideFrac = One
		}
		if m.bestSlideFrac <= 0 {
			return
		}
		ld := m.bestSlideLine
		mo.MomX, mo.MomY = slideAlong(ld, Mul(mo.MomX, m.bestSlideFrac), Mul(mo.MomY, m.bestSlideFrac))
		ax, ay := slideAway(ld, mo)
		if w.tryMove(mo, mo.X+mo.MomX+ax, mo.Y+mo.MomY+ay) {
			return
		}
	}
}

func (w *World) aimTraverse(in *intercept) bool {
	m := &w.mp
	if li := in.line; li != nil {
		if li.Flags&MLTwoSided == 0 || li.BackSector == nil {
			return false
		}
		w.lineOpening(li)
		if m.openBottom >= m.openTop {
			return false
		}
		dist := Mul(m.attackRange, in.frac)
		if dist == 0 {
			return true
		}
		if li.FrontSector.FloorHeight != li.BackSector.FloorHeight {
			if s := Div(m.openBottom-m.shootZ, dist); s > m.bottomSlope {
				m.bottomSlope = s
			}
		}
		if li.FrontSector.CeilingHeight != li.BackSector.CeilingHeight {
			if s := Div(m.openTop-m.shootZ, dist); s < m.topSlope {
				m.topSlope = s
			}
		}
		return m.topSlope > m.bottomSlope
	}
	th := in.thing
	if th == m.shootThing || th.Flags&MFShootable == 0 {
		return true
	}
	dist := Mul(m.attackRange, in.frac)
	if dist == 0 {
		return true
	}
	top := Div(th.Z+th.Height-m.shootZ, dist)
	if top < m.bottomSlope {
		return true
	}
	bottom := Div(th.Z-m.shootZ, dist)
	if bottom > m.topSlope {
		return true
	}
	top = min(top, m.topSlope)
	bottom = max(bottom, m.bottomSlope)
	m.aimSlope = (top + bottom) / 2
	m.lineTarget = th
	return false
}

func (w *World) shootTraverse(in *intercept) bool {
	m := &w.mp
	if li := in.line; li != nil {
		if li.Special != 0 {
			w.shootSpecialLine(m.shootThing, li)
		}
		hit := li.Flags&MLTwoSided == 0 || li.BackSector == nil
		if !hit {
			w.lineOpening(li)
			dist := Mul(m.attackRange, in.frac)
			if dist != 0 {
				if li.FrontSector.FloorHeight != li.BackSector.FloorHeight && Div(m.openBottom-m.shootZ, dist) > m.aimSlope {
					hit = true
				}
				if li.FrontSector.CeilingHeight != li.BackSector.CeilingHeight && Div(m.openTop-m.shootZ, dist) < m.aimSlope {
					hit = true
				}
			}
		}
		if !hit {
			return true
		}
		frac := in.frac - Div(4*One, m.attackRange)
		x := m.trace.x + Mul(m.trace.dx, frac)
		y := m.trace.y + Mul(m.trace.dy, frac)
		z := m.shootZ + Mul(m.aimSlope, Mul(frac, m.attackRange))
		sky := w.Gfx.SkyFlat
		if li.FrontSector.CeilingPic == sky {
			if z > li.FrontSector.CeilingHeight {
				return false
			}
			if li.BackSector != nil && li.BackSector.CeilingPic == sky {
				return false
			}
		}
		w.spawnPuff(x, y, z)
		return false
	}
	th := in.thing
	if th == m.shootThing || th.Flags&MFShootable == 0 {
		return true
	}
	dist := Mul(m.attackRange, in.frac)
	if dist == 0 {
		return true
	}
	if Div(th.Z+th.Height-m.shootZ, dist) < m.aimSlope {
		return true
	}
	if Div(th.Z-m.shootZ, dist) > m.aimSlope {
		return true
	}
	frac := in.frac - Div(10*One, m.attackRange)
	x := m.trace.x + Mul(m.trace.dx, frac)
	y := m.trace.y + Mul(m.trace.dy, frac)
	z := m.shootZ + Mul(m.aimSlope, Mul(frac, m.attackRange))
	if th.Flags&MFNoBlood != 0 {
		w.spawnPuff(x, y, z)
	} else {
		w.spawnBlood(x, y, z, m.laDamage)
	}
	if m.laDamage != 0 {
		w.DamageMobj(th, m.shootThing, m.shootThing, m.laDamage)
	}
	return false
}

// aimLineAttack returns the slope to the target found.
func (w *World) aimLineAttack(t1 *Mobj, angle Angle, distance Fixed) Fixed {
	m := &w.mp
	m.shootThing = t1
	x2 := t1.X + Fixed(distance>>FracBits)*Cos(angle)
	y2 := t1.Y + Fixed(distance>>FracBits)*Sin(angle)
	m.shootZ = t1.Z + t1.Height>>1 + 8*One
	m.topSlope = 100 * One / 160
	m.bottomSlope = -100 * One / 160
	m.attackRange = distance
	m.lineTarget = nil
	w.pathTraverse(t1.X, t1.Y, x2, y2, ptAddLines|ptAddThings, w.aimTraverse)
	if m.lineTarget != nil {
		return m.aimSlope
	}
	return 0
}

func (w *World) lineAttack(t1 *Mobj, angle Angle, distance, slope Fixed, damage int) {
	m := &w.mp
	m.shootThing = t1
	m.laDamage = damage
	x2 := t1.X + Fixed(distance>>FracBits)*Cos(angle)
	y2 := t1.Y + Fixed(distance>>FracBits)*Sin(angle)
	m.shootZ = t1.Z + t1.Height>>1 + 8*One
	m.attackRange = distance
	m.aimSlope = slope
	w.pathTraverse(t1.X, t1.Y, x2, y2, ptAddLines|ptAddThings, w.shootTraverse)
}

func (w *World) useLines(p *Player) {
	m := &w.mp
	mo := p.Mo
	m.useThing = mo
	x2 := mo.X + (UseRange>>FracBits)*Cos(mo.Angle)
	y2 := mo.Y + (UseRange>>FracBits)*Sin(mo.Angle)
	w.pathTraverse(mo.X, mo.Y, x2, y2, ptAddLines, func(in *intercept) bool {
		if in.line.Special == 0 {
			w.lineOpening(in.line)
			if w.mp.openRange <= 0 {
				w.startSound(m.useThing, "noway")
				return false
			}
			return true
		}
		side := pointOnLineSide(m.useThing.X, m.useThing.Y, in.line)
		w.useSpecialLine(m.useThing, in.line, side)
		return false
	})
}

func (w *World) radiusAttack(spot, source *Mobj, damage int) {
	m := &w.mp
	dist := Int(damage) + MaxRadius
	l := w.Level
	yh := int((spot.Y + dist - l.BmapOrgY) >> mapBlockShift)
	yl := int((spot.Y - dist - l.BmapOrgY) >> mapBlockShift)
	xh := int((spot.X + dist - l.BmapOrgX) >> mapBlockShift)
	xl := int((spot.X - dist - l.BmapOrgX) >> mapBlockShift)
	m.bombSpot, m.bombSource, m.bombDamage = spot, source, damage
	for y := yl; y <= yh; y++ {
		for x := xl; x <= xh; x++ {
			w.blockThingsIterator(x, y, func(th *Mobj) bool {
				if th.Flags&MFShootable == 0 || th.Type == MTCyborg || th.Type == MTSpider {
					return true
				}
				dx := Abs(th.X - m.bombSpot.X)
				dy := Abs(th.Y - m.bombSpot.Y)
				d := max(dx, dy)
				di := max(int((d-th.Radius)>>FracBits), 0)
				if di >= m.bombDamage {
					return true
				}
				if w.CheckSight(th, m.bombSpot) {
					w.DamageMobj(th, m.bombSpot, m.bombSource, m.bombDamage-di)
				}
				return true
			})
		}
	}
}

func (w *World) changeSectorThing(th *Mobj) bool {
	m := &w.mp
	if w.thingHeightClip(th) {
		return true
	}
	if th.Health <= 0 {
		w.setMobjState(th, st("GIBS"))
		th.Flags &^= MFSolid
		th.Height = 0
		th.Radius = 0
		return true
	}
	if th.Flags&MFDropped != 0 {
		w.removeMobj(th)
		return true
	}
	if th.Flags&MFShootable == 0 {
		return true
	}
	m.noFit = true
	if m.crushChange && w.LevelTime&3 == 0 {
		w.DamageMobj(th, nil, nil, 10)
		mo := w.SpawnMobj(th.X, th.Y, th.Z+th.Height/2, MTBlood)
		mo.MomX = Fixed((w.Random() - w.Random()) << 12)
		mo.MomY = Fixed((w.Random() - w.Random()) << 12)
	}
	return true
}

// changeSector returns true if a thing did not fit.
func (w *World) changeSector(sec *Sector, crunch bool) bool {
	m := &w.mp
	m.noFit = false
	m.crushChange = crunch
	for x := sec.BlockBox[BoxLeft]; x <= sec.BlockBox[BoxRight]; x++ {
		for y := sec.BlockBox[BoxBottom]; y <= sec.BlockBox[BoxTop]; y++ {
			w.blockThingsIterator(x, y, w.changeSectorThing)
		}
	}
	return m.noFit
}
