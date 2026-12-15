package netgame

import (
	"crypto/sha1"
	"encoding/gob"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type JoinConfig struct {
	Addr       string // host[:port]
	Name       string
	SearchDirs []string // where to look for WADs the host uses
	CacheDir   string   // where downloaded WADs are stored
	Log        func(format string, args ...any)
}

// Join returns the session, the local paths of the host's WADs and the settings.
func Join(cfg JoinConfig) (*Session, []string, Settings, error) {
	if cfg.Log == nil {
		cfg.Log = func(string, ...any) {}
	}
	addr := cfg.Addr
	if _, _, err := net.SplitHostPort(addr); err != nil {
		addr = net.JoinHostPort(addr, strconv.Itoa(DefaultPort))
	}
	c, err := net.DialTimeout("tcp", addr, 10*time.Second)
	if err != nil {
		return nil, nil, Settings{}, err
	}
	lc := &lobbyConn{c: c, enc: gob.NewEncoder(c), dec: gob.NewDecoder(c)}
	s, paths, st, err := lc.join(cfg, addr)
	if err != nil {
		c.Close()
		return nil, nil, Settings{}, err
	}
	return s, paths, st, nil
}

type lobbyConn struct {
	c   net.Conn
	enc *gob.Encoder
	dec *gob.Decoder
}

func (lc *lobbyConn) join(cfg JoinConfig, addr string) (*Session, []string, Settings, error) {
	w, err := lc.hello(cfg.Name)
	if err != nil {
		return nil, nil, Settings{}, err
	}
	cfg.Log("joined as player %d", w.Slot+1)
	paths, err := lc.fetchFiles(w.Files, cfg)
	if err != nil {
		return nil, nil, Settings{}, err
	}
	udp, err := net.ListenUDP("udp", &net.UDPAddr{})
	if err != nil {
		return nil, nil, Settings{}, err
	}
	st, err := lc.waitForStart(udp.LocalAddr().(*net.UDPAddr).Port, cfg.Log)
	if err != nil {
		udp.Close()
		return nil, nil, Settings{}, err
	}
	_, port, _ := net.SplitHostPort(addr)
	pn, _ := strconv.Atoi(port)
	s := newSession(udp)
	s.slot = w.Slot
	s.inGame, s.names = st.InGame, st.Names
	s.hostAddr = &net.UDPAddr{IP: lc.c.RemoteAddr().(*net.TCPAddr).IP, Port: pn}
	s.hostTCP = lc.c
	go s.watchTCP(lc.c, 0)
	return s, paths, w.Settings, nil
}

func (lc *lobbyConn) hello(name string) (*welcome, error) {
	if err := lc.enc.Encode(message{Hello: &hello{Version: protocolVersion, Name: name}}); err != nil {
		return nil, err
	}
	var m message
	if err := lc.dec.Decode(&m); err != nil {
		return nil, err
	}
	if m.Error != "" {
		return nil, errors.New(m.Error)
	}
	if m.Welcome == nil {
		return nil, errors.New("unexpected answer from host")
	}
	return m.Welcome, nil
}

// fetchFiles finds the host's files locally or downloads them.
func (lc *lobbyConn) fetchFiles(files []FileInfo, cfg JoinConfig) ([]string, error) {
	paths := make([]string, len(files))
	var want []string
	for i, f := range files {
		if p := findLocal(f, cfg.SearchDirs, cfg.CacheDir); p != "" {
			paths[i] = p
			cfg.Log("using %s", p)
		} else {
			want = append(want, f.SHA1)
		}
	}
	if len(want) == 0 {
		return paths, nil
	}
	if err := os.MkdirAll(cfg.CacheDir, 0o755); err != nil {
		return nil, err
	}
	if err := lc.enc.Encode(message{Want: want}); err != nil {
		return nil, err
	}
	for _, h := range want {
		i := indexOf(files, h)
		p, err := receiveFile(lc.dec, files[i], cfg.CacheDir, cfg.Log)
		if err != nil {
			return nil, err
		}
		paths[i] = p
	}
	return paths, nil
}

func (lc *lobbyConn) waitForStart(udpPort int, logf func(string, ...any)) (*start, error) {
	if err := lc.enc.Encode(message{Ready: &ready{UDPPort: udpPort}}); err != nil {
		return nil, err
	}
	logf("waiting for the host to start the game")
	var m message
	if err := lc.dec.Decode(&m); err != nil || m.Start == nil {
		if m.Error != "" {
			return nil, errors.New(m.Error)
		}
		return nil, errors.New("the host did not start the game")
	}
	return m.Start, nil
}

func indexOf(files []FileInfo, hash string) int {
	for i, f := range files {
		if f.SHA1 == hash {
			return i
		}
	}
	return -1
}

// findLocal searches the folders and the download cache by content.
func findLocal(f FileInfo, dirs []string, cache string) string {
	if p := filepath.Join(cache, cacheName(f)); fileMatches(p, f) {
		return p
	}
	for _, d := range dirs {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".wad") {
				continue
			}
			p := filepath.Join(d, e.Name())
			if fileMatches(p, f) {
				return p
			}
		}
	}
	return ""
}

func fileMatches(p string, f FileInfo) bool {
	st, err := os.Stat(p)
	if err != nil || st.Size() != f.Size {
		return false
	}
	info, err := HashFile(p)
	return err == nil && info.SHA1 == f.SHA1
}

// cacheName prefixes the hash so versions of a file never collide.
func cacheName(f FileInfo) string { return f.SHA1[:12] + "-" + filepath.Base(f.Name) }

func receiveFile(dec *gob.Decoder, f FileInfo, dir string, logf func(string, ...any)) (string, error) {
	logf("downloading %s (%d KB)", f.Name, f.Size>>10)
	final := filepath.Join(dir, cacheName(f))
	tmp := final + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	h := sha1.New()
	var got int64
	lastPct := -1
	for {
		var m message
		if err := dec.Decode(&m); err != nil {
			out.Close()
			os.Remove(tmp)
			return "", err
		}
		if m.Chunk == nil || m.Chunk.SHA1 != f.SHA1 {
			out.Close()
			os.Remove(tmp)
			return "", errors.New("unexpected data from host")
		}
		out.Write(m.Chunk.Data)
		h.Write(m.Chunk.Data)
		got += int64(len(m.Chunk.Data))
		if pct := int(got * 100 / max(f.Size, 1)); pct/10 != lastPct/10 {
			lastPct = pct
			logf("  %s: %d%%", f.Name, pct)
		}
		if m.Chunk.Last {
			break
		}
	}
	if err := out.Close(); err != nil {
		return "", err
	}
	if hex.EncodeToString(h.Sum(nil)) != f.SHA1 {
		os.Remove(tmp)
		return "", fmt.Errorf("%s arrived damaged", f.Name)
	}
	return final, os.Rename(tmp, final)
}
