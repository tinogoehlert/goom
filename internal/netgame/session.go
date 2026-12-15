package netgame

import (
	"errors"
	"net"
	"sync"
	"time"

	"github.com/tinogoehlert/goom/internal/game"
)

const (
	resendInterval = 30 * time.Millisecond
	peerTimeout    = 10 * time.Second
	checksumEvery  = game.TicRate // tics between consistency reports
)

type Settings struct {
	Episode, Map, Skill int
	Deathmatch          int
	NoMonsters          bool
	Fast, Respawn       bool
}

// peer is a client seen by the host.
type peer struct {
	slot      int
	name      string
	addr      *net.UDPAddr
	tcp       net.Conn
	cmds      []game.TicCmd // received commands, index = tic
	got       []bool
	nextCmd   int // commands received without gaps
	ackBundle int // bundles the client has confirmed
	lastHeard time.Time
	lastSent  time.Time
	sentUpTo  int
	left      bool
	desync    int
}

type Session struct {
	host   bool
	slot   int
	inGame [game.MaxPlayers]bool
	names  [game.MaxPlayers]string
	conn   *net.UDPConn

	mu      sync.Mutex
	packets [][]byte // received UDP payloads
	addrs   []*net.UDPAddr
	gone    []int // slots whose TCP connection closed
	err     error // fatal error (host lost)

	bundles []Bundle // all bundles known, index = tic
	have    []bool

	// host state
	peers  []*peer
	local  []game.TicCmd // the host's own commands
	leftAt [game.MaxPlayers]int
	sums   map[int]uint32
	desync int

	// client state
	hostAddr  *net.UDPAddr
	hostTCP   net.Conn
	localCmds []game.TicCmd
	hostAck   int
	contig    int // bundles received without gaps
	lastSent  time.Time
	lastHeard time.Time
	sumTic    int
	sum       uint32
	messages  []string

	lossPct int // tests: percentage of outgoing packets to drop
	lossRnd uint32
}

func (s *Session) Slot() int { return s.slot }

func (s *Session) InGame() [game.MaxPlayers]bool { return s.inGame }

func (s *Session) Names() [game.MaxPlayers]string { return s.names }

func (s *Session) IsHost() bool { return s.host }

func newSession(conn *net.UDPConn) *Session {
	s := &Session{conn: conn, sums: map[int]uint32{}, desync: -1, sumTic: -1, lastHeard: time.Now()}
	for i := range s.leftAt {
		s.leftAt[i] = -1
	}
	go s.readUDP()
	return s
}

func (s *Session) readUDP() {
	buf := make([]byte, 2048)
	for {
		n, addr, err := s.conn.ReadFromUDP(buf)
		if err != nil {
			return // closed
		}
		p := append([]byte(nil), buf[:n]...)
		s.mu.Lock()
		s.packets = append(s.packets, p)
		s.addrs = append(s.addrs, addr)
		s.mu.Unlock()
	}
}

func (s *Session) watchTCP(c net.Conn, slot int) {
	buf := make([]byte, 64)
	for {
		if _, err := c.Read(buf); err != nil {
			s.mu.Lock()
			s.gone = append(s.gone, slot)
			s.mu.Unlock()
			return
		}
	}
}

// Err returns a fatal error such as a lost host.
func (s *Session) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

// Messages returns and clears HUD messages.
func (s *Session) Messages() []string {
	m := s.messages
	s.messages = nil
	return m
}

// Desync returns the tic of a desync, or -1.
func (s *Session) Desync() int { return s.desync }

func (s *Session) SendLocal(tic int, cmd game.TicCmd) {
	if s.host {
		for len(s.local) <= tic {
			s.local = append(s.local, game.TicCmd{})
		}
		s.local[tic] = cmd
		s.buildBundles()
		s.sendBundles(false)
		return
	}
	for len(s.localCmds) <= tic {
		s.localCmds = append(s.localCmds, game.TicCmd{})
	}
	s.localCmds[tic] = cmd
	s.sendCmds(true)
}

// Ready reports whether all commands for tic are known.
func (s *Session) Ready(tic int) (Bundle, bool) {
	if tic < len(s.bundles) && s.have[tic] {
		return s.bundles[tic], true
	}
	return Bundle{}, false
}

func (s *Session) ChecksumDue(tic int) bool { return tic%checksumEvery == 0 }

func (s *Session) ReportChecksum(tic int, sum uint32) {
	if tic%checksumEvery != 0 {
		return
	}
	if s.host {
		s.sums[tic] = sum
		delete(s.sums, tic-64*checksumEvery)
		return
	}
	s.sumTic, s.sum = tic, sum
}

func (s *Session) Poll() {
	s.mu.Lock()
	pkts, addrs, gone := s.packets, s.addrs, s.gone
	s.packets, s.addrs, s.gone = nil, nil, nil
	s.mu.Unlock()
	if s.host {
		for i, p := range pkts {
			s.hostReceive(p, addrs[i])
		}
		for _, slot := range gone {
			s.dropPeer(slot, "left the game")
		}
		now := time.Now()
		for _, p := range s.peers {
			if !p.left && now.Sub(p.lastHeard) > peerTimeout {
				s.dropPeer(p.slot, "timed out")
			}
		}
		s.buildBundles()
		s.sendBundles(false)
		return
	}
	for _, p := range pkts {
		s.clientReceive(p)
	}
	if len(gone) > 0 {
		s.fail(errors.New("the host closed the game"))
	}
	if time.Since(s.lastHeard) > peerTimeout {
		s.fail(errors.New("connection to the host lost"))
	}
	s.sendCmds(false)
}

func (s *Session) fail(err error) {
	s.mu.Lock()
	if s.err == nil {
		s.err = err
	}
	s.mu.Unlock()
}

func (s *Session) Close() {
	s.conn.Close()
	if s.hostTCP != nil {
		s.hostTCP.Close()
	}
	for _, p := range s.peers {
		p.tcp.Close()
	}
}
