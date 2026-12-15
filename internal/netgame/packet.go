// Package netgame is LAN multiplayer: a TCP lobby that transfers missing
// WADs, then lockstep over UDP where only tic commands travel.
package netgame

import (
	"encoding/binary"
	"errors"

	"github.com/tinogoehlert/goom/internal/game"
)

// DefaultPort is used for TCP and UDP.
const DefaultPort = 5029

const protocolVersion = 1

const maxTicsPerPacket = 32

const (
	pktCmds   = 1 // client -> host: commands of one player
	pktBundle = 2 // host -> client: commands of all players per tic
)

const cmdSize = 6

func encodeCmd(b []byte, c game.TicCmd) {
	b[0] = byte(int8(c.Forward))
	b[1] = byte(int8(c.Side))
	binary.LittleEndian.PutUint16(b[2:], uint16(int16(c.AngleTurn)))
	var btn byte
	if c.Attack {
		btn |= 1
	}
	if c.Use {
		btn |= 2
	}
	if c.ChangeWeapon {
		btn |= 4
	}
	btn |= byte(c.Weapon&0xf) << 4
	b[4] = btn
	b[5] = 0 // reserved for extension events
}

func decodeCmd(b []byte) game.TicCmd {
	btn := b[4]
	return game.TicCmd{
		Forward:      int(int8(b[0])),
		Side:         int(int8(b[1])),
		AngleTurn:    int(int16(binary.LittleEndian.Uint16(b[2:]))),
		Attack:       btn&1 != 0,
		Use:          btn&2 != 0,
		ChangeWeapon: btn&4 != 0,
		Weapon:       game.WeaponType(btn >> 4),
	}
}

// cmdPacket (client to host) repeats every unconfirmed command.
type cmdPacket struct {
	slot      int
	ackBundle int // number of bundles received without gaps
	firstTic  int
	cmds      []game.TicCmd
	sumTic    int // -1 when no checksum is reported
	sum       uint32
}

func (p *cmdPacket) marshal() []byte {
	b := make([]byte, 0, 20+len(p.cmds)*cmdSize)
	b = append(b, pktCmds, byte(p.slot))
	b = binary.LittleEndian.AppendUint32(b, uint32(p.ackBundle))
	b = binary.LittleEndian.AppendUint32(b, uint32(p.firstTic))
	b = append(b, byte(len(p.cmds)))
	for _, c := range p.cmds {
		var e [cmdSize]byte
		encodeCmd(e[:], c)
		b = append(b, e[:]...)
	}
	b = binary.LittleEndian.AppendUint32(b, uint32(int32(p.sumTic)))
	b = binary.LittleEndian.AppendUint32(b, p.sum)
	return b
}

var errShort = errors.New("netgame: short packet")

func (p *cmdPacket) unmarshal(b []byte) error {
	if len(b) < 11 || b[0] != pktCmds {
		return errShort
	}
	p.slot = int(b[1])
	p.ackBundle = int(binary.LittleEndian.Uint32(b[2:]))
	p.firstTic = int(binary.LittleEndian.Uint32(b[6:]))
	n := int(b[10])
	b = b[11:]
	if len(b) < n*cmdSize+8 {
		return errShort
	}
	p.cmds = make([]game.TicCmd, n)
	for i := range p.cmds {
		p.cmds[i] = decodeCmd(b[i*cmdSize:])
	}
	b = b[n*cmdSize:]
	p.sumTic = int(int32(binary.LittleEndian.Uint32(b)))
	p.sum = binary.LittleEndian.Uint32(b[4:])
	return nil
}

// Bundle is everything that happens in one tic.
type Bundle struct {
	Cmds [game.MaxPlayers]game.TicCmd
	Left uint8 // bit i: player i left
}

// bundlePacket goes from host to client.
type bundlePacket struct {
	ackCmd   int // number of commands received from this client without gaps
	desync   int // tic of a detected desync, -1 none
	firstTic int
	bundles  []Bundle
}

const bundleSize = 1 + game.MaxPlayers*cmdSize

func (p *bundlePacket) marshal() []byte {
	b := make([]byte, 0, 14+len(p.bundles)*bundleSize)
	b = append(b, pktBundle)
	b = binary.LittleEndian.AppendUint32(b, uint32(p.ackCmd))
	b = binary.LittleEndian.AppendUint32(b, uint32(int32(p.desync)))
	b = binary.LittleEndian.AppendUint32(b, uint32(p.firstTic))
	b = append(b, byte(len(p.bundles)))
	for _, bd := range p.bundles {
		b = append(b, bd.Left)
		for _, c := range bd.Cmds {
			var e [cmdSize]byte
			encodeCmd(e[:], c)
			b = append(b, e[:]...)
		}
	}
	return b
}

func (p *bundlePacket) unmarshal(b []byte) error {
	if len(b) < 14 || b[0] != pktBundle {
		return errShort
	}
	p.ackCmd = int(binary.LittleEndian.Uint32(b[1:]))
	p.desync = int(int32(binary.LittleEndian.Uint32(b[5:])))
	p.firstTic = int(binary.LittleEndian.Uint32(b[9:]))
	n := int(b[13])
	b = b[14:]
	if len(b) < n*bundleSize {
		return errShort
	}
	p.bundles = make([]Bundle, n)
	for i := range p.bundles {
		e := b[i*bundleSize:]
		p.bundles[i].Left = e[0]
		for j := range p.bundles[i].Cmds {
			p.bundles[i].Cmds[j] = decodeCmd(e[1+j*cmdSize:])
		}
	}
	return nil
}
