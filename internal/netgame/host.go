package netgame

import (
	"fmt"
	"net"
	"time"

	"github.com/tinogoehlert/goom/internal/game"
)

func (s *Session) peerBySlot(slot int) *peer {
	for _, p := range s.peers {
		if p.slot == slot {
			return p
		}
	}
	return nil
}

func (s *Session) dropPeer(slot int, why string) {
	p := s.peerBySlot(slot)
	if p == nil || p.left {
		return
	}
	p.left = true
	p.tcp.Close()
	s.leftAt[slot] = len(s.bundles)
	s.messages = append(s.messages, fmt.Sprintf("%s %s", s.names[slot], why))
}

func (s *Session) hostReceive(b []byte, addr *net.UDPAddr) {
	var pk cmdPacket
	if pk.unmarshal(b) != nil {
		return
	}
	p := s.peerBySlot(pk.slot)
	if p == nil || p.left || !p.addr.IP.Equal(addr.IP) {
		return
	}
	p.addr = addr // follow NAT port changes
	p.lastHeard = time.Now()
	p.ackBundle = max(p.ackBundle, pk.ackBundle)
	for i, c := range pk.cmds {
		t := pk.firstTic + i
		for len(p.cmds) <= t {
			p.cmds = append(p.cmds, game.TicCmd{})
			p.got = append(p.got, false)
		}
		if !p.got[t] {
			p.cmds[t], p.got[t] = c, true
		}
	}
	for p.nextCmd < len(p.got) && p.got[p.nextCmd] {
		p.nextCmd++
	}
	if pk.sumTic >= 0 {
		if mine, ok := s.sums[pk.sumTic]; ok && mine != pk.sum && p.desync < 0 {
			p.desync = pk.sumTic
			s.desync = pk.sumTic
			s.messages = append(s.messages, fmt.Sprintf("desync with %s at tic %d", s.names[p.slot], pk.sumTic))
		}
	}
}

func (s *Session) buildBundles() {
	for {
		t := len(s.bundles)
		var b Bundle
		if t >= len(s.local) {
			return
		}
		b.Cmds[s.slot] = s.local[t]
		for _, p := range s.peers {
			if s.leftAt[p.slot] >= 0 && t >= s.leftAt[p.slot] {
				if t == s.leftAt[p.slot] {
					b.Left |= 1 << p.slot
				}
				continue
			}
			if t >= p.nextCmd {
				return
			}
			b.Cmds[p.slot] = p.cmds[t]
		}
		s.bundles = append(s.bundles, b)
		s.have = append(s.have, true)
	}
}

func (s *Session) sendBundles(force bool) {
	now := time.Now()
	for _, p := range s.peers {
		if p.left || p.addr == nil {
			continue
		}
		fresh := len(s.bundles) > p.sentUpTo
		if !fresh && !force && now.Sub(p.lastSent) < resendInterval {
			continue
		}
		first := p.ackBundle
		last := min(len(s.bundles), first+maxTicsPerPacket)
		pk := bundlePacket{ackCmd: p.nextCmd, desync: p.desync, firstTic: first, bundles: s.bundles[first:last]}
		s.write(pk.marshal(), p.addr)
		p.lastSent, p.sentUpTo = now, last
	}
}
