package netgame

import (
	"fmt"
	"net"
	"time"
)

func (s *Session) clientReceive(b []byte) {
	var pk bundlePacket
	if pk.unmarshal(b) != nil {
		return
	}
	s.lastHeard = time.Now()
	s.hostAck = max(s.hostAck, pk.ackCmd)
	if pk.desync >= 0 && s.desync < 0 {
		s.desync = pk.desync
		s.messages = append(s.messages, fmt.Sprintf("desync detected at tic %d", pk.desync))
	}
	for i, bd := range pk.bundles {
		t := pk.firstTic + i
		for len(s.bundles) <= t {
			s.bundles = append(s.bundles, Bundle{})
			s.have = append(s.have, false)
		}
		if !s.have[t] {
			s.bundles[t], s.have[t] = bd, true
		}
	}
	for s.contig < len(s.have) && s.have[s.contig] {
		s.contig++
	}
}

func (s *Session) sendCmds(fresh bool) {
	if !fresh && time.Since(s.lastSent) < resendInterval {
		return
	}
	first := s.hostAck
	last := min(len(s.localCmds), first+maxTicsPerPacket)
	if first > last {
		first = last
	}
	pk := cmdPacket{slot: s.slot, ackBundle: s.contig, firstTic: first, cmds: s.localCmds[first:last], sumTic: s.sumTic, sum: s.sum}
	s.write(pk.marshal(), s.hostAddr)
	s.lastSent = time.Now()
}

func (s *Session) write(b []byte, to *net.UDPAddr) {
	if s.lossPct > 0 {
		s.lossRnd = s.lossRnd*1664525 + 1013904223
		if int(s.lossRnd>>16)%100 < s.lossPct {
			return
		}
	}
	s.conn.WriteToUDP(b, to)
}
