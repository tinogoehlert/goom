package netgame

import (
	"crypto/sha1"
	"encoding/gob"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/tinogoehlert/goom/internal/game"
)

type FileInfo struct {
	Name string
	Size int64
	SHA1 string
}

// exactly one field is set
type message struct {
	Hello   *hello
	Welcome *welcome
	Want    []string // SHA1s the client misses
	Chunk   *chunk
	Ready   *ready
	Start   *start
	Error   string
}

type hello struct {
	Version int
	Name    string
}

type welcome struct {
	Slot     int
	Files    []FileInfo
	Settings Settings
}

type chunk struct {
	SHA1 string
	Data []byte
	Last bool
}

type ready struct{ UDPPort int }

type start struct {
	InGame [game.MaxPlayers]bool
	Names  [game.MaxPlayers]string
}

const chunkSize = 256 << 10

func HashFile(path string) (FileInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return FileInfo{}, err
	}
	defer f.Close()
	h := sha1.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return FileInfo{}, err
	}
	return FileInfo{Name: filepath.Base(path), Size: n, SHA1: hex.EncodeToString(h.Sum(nil))}, nil
}

type HostConfig struct {
	Port     int
	Players  int      // total players including the host
	Name     string   // host player name
	Files    []string // IWAD and PWADs, in load order
	Settings Settings
	StartNow <-chan struct{} // start before all slots are full
	Log      func(format string, args ...any)
}

type joined struct {
	slot int
	name string
	tcp  net.Conn
	enc  *gob.Encoder
	addr *net.UDPAddr
	err  error
}

func Host(cfg HostConfig) (*Session, error) {
	if cfg.Port == 0 {
		cfg.Port = DefaultPort
	}
	cfg.Players = min(max(cfg.Players, 1), game.MaxPlayers)
	if cfg.Log == nil {
		cfg.Log = func(string, ...any) {}
	}
	infos, err := hashFiles(cfg.Files)
	if err != nil {
		return nil, err
	}
	udp, err := net.ListenUDP("udp", &net.UDPAddr{Port: cfg.Port})
	if err != nil {
		return nil, fmt.Errorf("udp port %d: %w", cfg.Port, err)
	}
	ln, err := net.Listen("tcp", ":"+strconv.Itoa(cfg.Port))
	if err != nil {
		udp.Close()
		return nil, fmt.Errorf("tcp port %d: %w", cfg.Port, err)
	}
	defer ln.Close()
	cfg.Log("hosting on port %d, waiting for %d player(s)", cfg.Port, cfg.Players-1)
	players, err := waitForPlayers(ln, infos, cfg)
	if err != nil {
		udp.Close()
		return nil, err
	}
	return startHosted(udp, players, cfg), nil
}

func hashFiles(paths []string) ([]FileInfo, error) {
	infos := make([]FileInfo, len(paths))
	for i, f := range paths {
		info, err := HashFile(f)
		if err != nil {
			return nil, err
		}
		infos[i] = info
	}
	return infos, nil
}

func accept(ln net.Listener) <-chan net.Conn {
	conns := make(chan net.Conn)
	go func() {
		defer close(conns)
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			conns <- c
		}
	}()
	return conns
}

// waitForPlayers returns when all slots are full, or on StartNow once
// nobody is still downloading.
func waitForPlayers(ln net.Listener, infos []FileInfo, cfg HostConfig) ([]joined, error) {
	var free []int
	for i := 1; i < cfg.Players; i++ {
		free = append(free, i)
	}
	conns := accept(ln)
	done := make(chan joined)
	var players []joined
	pending := 0
	startReq := false
	for len(players) < cfg.Players-1 {
		select {
		case c, ok := <-conns:
			if !ok {
				return nil, errors.New("lobby closed")
			}
			if len(free) == 0 {
				gob.NewEncoder(c).Encode(message{Error: "the game is full"})
				c.Close()
				continue
			}
			pending++
			go serveJoin(c, free[0], infos, cfg, done)
			free = free[1:]
		case j := <-done:
			pending--
			if j.err != nil {
				cfg.Log("player in slot %d failed to join: %v", j.slot+1, j.err)
				free = append(free, j.slot)
				continue
			}
			players = append(players, j)
			cfg.Log("%s joined as player %d (%d/%d)", j.name, j.slot+1, len(players)+1, cfg.Players)
			if startReq && pending == 0 {
				return players, nil
			}
		case <-cfg.StartNow:
			switch {
			case len(players) == 0:
				cfg.Log("nobody has joined yet")
			case pending == 0:
				return players, nil
			default:
				cfg.Log("waiting for %d player(s) still downloading", pending)
				startReq = true
			}
		}
	}
	return players, nil
}

func startHosted(udp *net.UDPConn, players []joined, cfg HostConfig) *Session {
	s := newSession(udp)
	s.host = true
	s.inGame[0] = true
	s.names[0] = cfg.Name
	for _, j := range players {
		s.inGame[j.slot] = true
		s.names[j.slot] = j.name
	}
	st := &start{InGame: s.inGame, Names: s.names}
	for _, j := range players {
		if err := j.enc.Encode(message{Start: st}); err != nil {
			cfg.Log("could not start %s: %v", j.name, err)
		}
		s.peers = append(s.peers, &peer{slot: j.slot, name: j.name, addr: j.addr, tcp: j.tcp, lastHeard: time.Now(), desync: -1})
		go s.watchTCP(j.tcp, j.slot)
	}
	cfg.Log("starting the game with %d player(s)", len(players)+1)
	return s
}

func serveJoin(c net.Conn, slot int, files []FileInfo, cfg HostConfig, done chan<- joined) {
	j := joined{slot: slot, tcp: c}
	fail := func(err error) {
		j.err = err
		c.Close()
		done <- j
	}
	dec, enc := gob.NewDecoder(c), gob.NewEncoder(c)
	j.enc = enc
	var m message
	c.SetReadDeadline(time.Now().Add(15 * time.Second))
	if err := dec.Decode(&m); err != nil || m.Hello == nil {
		fail(errors.New("no hello"))
		return
	}
	if m.Hello.Version != protocolVersion {
		enc.Encode(message{Error: fmt.Sprintf("protocol version %d, host has %d", m.Hello.Version, protocolVersion)})
		fail(errors.New("wrong version"))
		return
	}
	j.name = m.Hello.Name
	if j.name == "" {
		j.name = game.PlayerName(slot)
	}
	if err := enc.Encode(message{Welcome: &welcome{Slot: slot, Files: files, Settings: cfg.Settings}}); err != nil {
		fail(err)
		return
	}
	for {
		c.SetReadDeadline(time.Time{})
		var m message
		if err := dec.Decode(&m); err != nil {
			fail(err)
			return
		}
		switch {
		case m.Want != nil:
			for _, h := range m.Want {
				if err := sendFile(enc, h, files, cfg.Files, j.name, cfg.Log); err != nil {
					fail(err)
					return
				}
			}
		case m.Ready != nil:
			ip := c.RemoteAddr().(*net.TCPAddr).IP
			j.addr = &net.UDPAddr{IP: ip, Port: m.Ready.UDPPort}
			done <- j
			return
		default:
			fail(errors.New("unexpected message"))
			return
		}
	}
}

func sendFile(enc *gob.Encoder, hash string, infos []FileInfo, paths []string, who string, logf func(string, ...any)) error {
	for i, info := range infos {
		if info.SHA1 != hash {
			continue
		}
		logf("sending %s (%d KB) to %s", info.Name, info.Size>>10, who)
		f, err := os.Open(paths[i])
		if err != nil {
			return err
		}
		defer f.Close()
		buf := make([]byte, chunkSize)
		for {
			n, err := io.ReadFull(f, buf)
			last := err == io.EOF || err == io.ErrUnexpectedEOF
			if err != nil && !last {
				return err
			}
			if e := enc.Encode(message{Chunk: &chunk{SHA1: hash, Data: buf[:n], Last: last}}); e != nil {
				return e
			}
			if last {
				return nil
			}
		}
	}
	return fmt.Errorf("unknown file %s", hash)
}
