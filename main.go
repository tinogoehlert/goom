// Command goom is a Doom engine written in Go.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/tinogoehlert/goom/internal/doom"
	"github.com/tinogoehlert/goom/internal/ext/kube"
	"github.com/tinogoehlert/goom/internal/netgame"
)

var iwadCandidates = []string{"DOOM2.WAD", "DOOM.WAD", "DOOM1.WAD"}

func findIWAD(explicit string) (string, error) {
	if explicit != "" {
		if _, err := os.Stat(explicit); err != nil {
			return "", fmt.Errorf("IWAD %q not found", explicit)
		}
		return explicit, nil
	}
	for _, dir := range []string{"data", "."} {
		for _, name := range iwadCandidates {
			for _, n := range []string{name, strings.ToLower(name)} {
				p := filepath.Join(dir, n)
				if _, err := os.Stat(p); err == nil {
					return p, nil
				}
			}
		}
	}
	return "", fmt.Errorf("no IWAD found; put DOOM1.WAD into the data folder or use -iwad")
}

// parseWarp accepts "E1M3", "1 3", "13" (Doom 1) or "MAP07", "7" (Doom 2).
func parseWarp(s string) (episode, mapNum int, err error) {
	s = strings.ToUpper(strings.TrimSpace(s))
	if s == "" {
		return 0, 0, nil
	}
	var e, m int
	switch {
	case strings.HasPrefix(s, "MAP"):
		m, err = strconv.Atoi(s[3:])
		return 1, m, err
	case len(s) == 4 && s[0] == 'E' && s[2] == 'M':
		return int(s[1] - '0'), int(s[3] - '0'), nil
	case strings.Contains(s, " "):
		_, err = fmt.Sscanf(s, "%d %d", &e, &m)
		return e, m, err
	}
	m, err = strconv.Atoi(s)
	return 0, m, err
}

func parseAspect(s string) [2]int {
	var a [2]int
	if _, err := fmt.Sscanf(s, "%d:%d", &a[0], &a[1]); err != nil {
		fmt.Fprintf(os.Stderr, "goom: bad -aspect %q, using 4:3\n", s)
		return [2]int{4, 3}
	}
	return a
}

func main() {
	iwad := flag.String("iwad", "", "IWAD file (default: first of DOOM2.WAD, DOOM.WAD, DOOM1.WAD in ./data or .)")
	files := flag.String("file", "", "comma separated list of PWAD files")
	warp := flag.String("warp", "", "start a map directly, e.g. E1M3 or MAP07")
	skill := flag.Int("skill", 3, "skill level 1-5")
	scale := flag.Int("scale", 3, "render resolution multiplier (200 * scale lines)")
	window := flag.Int("window", 1, "window size multiplier")
	fullscreen := flag.Bool("fullscreen", false, "start in fullscreen (toggle with Alt+Enter)")
	aspect := flag.String("aspect", "4:3", "window aspect ratio, e.g. 16:10 or 21:9; fullscreen uses the screen's")
	noMonsters := flag.Bool("nomonsters", false, "do not spawn monsters")
	fast := flag.Bool("fast", false, "fast monsters")
	respawn := flag.Bool("respawn", false, "respawning monsters")
	noSound := flag.Bool("nosound", false, "disable all audio")
	noMusic := flag.Bool("nomusic", false, "disable music")
	soundFont := flag.String("soundfont", "", "SoundFont (.sf2/.sf3/.dls) for MIDI music (default: macOS GM bank or common locations)")
	run := flag.Bool("run", false, "always run (hold shift to walk); see always_run in settings.json")
	shot := flag.String("shot", "", "debug: write a screenshot to this file and quit")
	shotTics := flag.Int("shottics", 70, "debug: tics before -shot is taken")
	keys := flag.String("keys", "", "debug: scripted keys \"tic:key[+hold],...\"")
	var nf netFlags
	flag.BoolVar(&nf.host, "host", false, "host a LAN game")
	flag.IntVar(&nf.players, "players", 2, "with -host: number of players including you (2-4)")
	flag.StringVar(&nf.join, "join", "", "join a LAN game at host[:port]")
	flag.IntVar(&nf.port, "port", netgame.DefaultPort, "with -host: TCP and UDP port")
	flag.StringVar(&nf.name, "name", "", "player name for net games")
	flag.BoolVar(&nf.deathmatch, "deathmatch", false, "with -host: deathmatch instead of cooperative")
	flag.BoolVar(&nf.altdeath, "altdeath", false, "with -host: deathmatch 2.0 (items respawn, weapons are taken)")
	kubeCfg := flag.String("kube", "", "k8s_doom: pods become monsters; YAML config file, or \"default\"")
	flag.Parse()

	if err := start(*iwad, *files, *warp, *skill, doom.Options{
		Scale: *scale, WindowScale: *window, Fullscreen: *fullscreen, Aspect: parseAspect(*aspect),
		NoMonsters: *noMonsters, Fast: *fast, Respawn: *respawn,
		NoSound: *noSound, NoMusic: *noMusic, SoundFont: *soundFont, AlwaysRun: *run,
		ShotPath: *shot, ShotTics: *shotTics, Keys: *keys,
	}, nf, *kubeCfg); err != nil {
		fmt.Fprintln(os.Stderr, "goom:", err)
		os.Exit(1)
	}
}

type netFlags struct {
	host, deathmatch, altdeath bool
	players, port              int
	join, name                 string
}

func logf(format string, args ...any) { fmt.Printf("goom: "+format+"\n", args...) }

func start(iwad, files, warp string, skill int, opts doom.Options, nf netFlags, kubeCfg string) error {
	var err error
	if kubeCfg != "" {
		if nf.host || nf.join != "" {
			return fmt.Errorf("-kube does not work in net games yet")
		}
		if kubeCfg == "default" {
			kubeCfg = ""
		}
		cfg, err := kube.Load(kubeCfg)
		if err != nil {
			return err
		}
		logger := log.New(os.Stderr, "goom: ", 0)
		logger.Printf("k8s: watching pods (action: %s)", cfg.Action)
		opts.Extensions = append(opts.Extensions, kube.New(cfg, kube.NewKubectl(cfg), logger))
	}
	if opts.Episode, opts.Map, err = parseWarp(warp); err != nil {
		return fmt.Errorf("invalid -warp %q", warp)
	}
	opts.Skill = min(max(skill, 1), 5) - 1
	if nf.join != "" {
		// the host decides WADs and settings
		if err := joinGame(iwad, &opts, nf); err != nil {
			return err
		}
	} else {
		path, err := findIWAD(iwad)
		if err != nil {
			return err
		}
		opts.Files = []string{path}
		for _, f := range strings.Split(files, ",") {
			if f = strings.TrimSpace(f); f != "" {
				opts.Files = append(opts.Files, f)
			}
		}
		if nf.host {
			if err := hostGame(&opts, nf); err != nil {
				return err
			}
		}
	}
	g, err := doom.New(opts)
	if err != nil {
		return err
	}
	defer g.Close()
	return g.Run()
}

func hostGame(opts *doom.Options, nf netFlags) error {
	st := netgame.Settings{Episode: max(opts.Episode, 1), Map: max(opts.Map, 1), Skill: opts.Skill,
		NoMonsters: opts.NoMonsters, Fast: opts.Fast, Respawn: opts.Respawn}
	switch {
	case nf.altdeath:
		st.Deathmatch = 2
	case nf.deathmatch:
		st.Deathmatch = 1
	}
	startNow := make(chan struct{}, 1)
	go func() {
		if _, err := bufio.NewReader(os.Stdin).ReadString('\n'); err == nil {
			startNow <- struct{}{}
		}
	}()
	logf("press Enter to start before all players have joined")
	s, err := netgame.Host(netgame.HostConfig{Port: nf.port, Players: nf.players, Name: nf.name,
		Files: opts.Files, Settings: st, StartNow: startNow, Log: logf})
	if err != nil {
		return err
	}
	opts.Net, opts.NetSettings = s, st
	return nil
}

func joinGame(iwad string, opts *doom.Options, nf netFlags) error {
	dirs := []string{"data", "."}
	if iwad != "" {
		dirs = append([]string{filepath.Dir(iwad)}, dirs...)
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	s, files, st, err := netgame.Join(netgame.JoinConfig{Addr: nf.join, Name: nf.name, SearchDirs: dirs,
		CacheDir: filepath.Join(cache, "goom", "wads"), Log: logf})
	if err != nil {
		return err
	}
	opts.Files, opts.Net, opts.NetSettings = files, s, st
	return nil
}
