package doom

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/tinogoehlert/goom/internal/game"
	"github.com/tinogoehlert/goom/internal/mapinfo"
)

// mapRef names a map; the zero value means none.
type mapRef struct{ ep, m int }

// loadLumpInfo reads every UMAPINFO and DEHACKED lump in load order.
func (g *Game) loadLumpInfo() {
	g.mapInfo = mapinfo.New()
	g.pars = game.Pars{}
	var skipped []string
	for _, l := range g.arch.Lumps {
		switch l.Name {
		case "UMAPINFO":
			if err := g.mapInfo.Parse(string(l.Data)); err != nil {
				fmt.Fprintln(os.Stderr, "goom:", err)
			}
		case "DEHACKED":
			for _, s := range game.ApplyDehacked(string(l.Data), g.pars) {
				if !slices.Contains(skipped, s) {
					skipped = append(skipped, s)
				}
			}
		}
	}
	if len(skipped) > 0 {
		fmt.Fprintln(os.Stderr, "goom: DEHACKED parts not supported:", strings.Join(skipped, ", "))
	}
}

func (g *Game) mapName(r mapRef) string { return game.MapName(g.mode, r.ep, r.m) }

// parseMap reads E1M1 or MAP01.
func (g *Game) parseMap(name string) (mapRef, bool) {
	var r mapRef
	name = strings.ToUpper(name)
	if g.mode == game.Commercial {
		if _, err := fmt.Sscanf(name, "MAP%d", &r.m); err != nil {
			return mapRef{}, false
		}
		r.ep = 1
	} else if _, err := fmt.Sscanf(name, "E%dM%d", &r.ep, &r.m); err != nil {
		return mapRef{}, false
	}
	return r, g.mapExists(r.ep, r.m)
}

// info is the UMAPINFO block of the current map, or nil.
func (g *Game) info() *mapinfo.Map { return g.mapInfo.Map(g.mapName(mapRef{g.episode, g.mapNum})) }

func (g *Game) applyMapInfo(w *game.World) {
	if mi := g.info(); mi != nil {
		w.Sky = mi.SkyTexture
		w.NoBossActions = mi.BossClear
	}
}

func (g *Game) levelTitle() string {
	name := g.mapName(mapRef{g.episode, g.mapNum})
	if mi := g.info(); mi != nil && mi.LevelName != "" {
		return name + ": " + mi.LevelName
	}
	return name
}

func (g *Game) musicFor(ep, m int) string {
	if mi := g.mapInfo.Map(g.mapName(mapRef{ep, m})); mi != nil && mi.Music != "" {
		return strings.TrimPrefix(strings.ToUpper(mi.Music), "D_")
	}
	return levelMusic(g.mode, ep, m)
}

// parTime is in seconds, -1 for none.
func (g *Game) parTime(ep, m int) int {
	if mi := g.mapInfo.Map(g.mapName(mapRef{ep, m})); mi != nil && mi.ParTime > 0 {
		return mi.ParTime
	}
	key := [2]int{ep, m}
	if g.mode == game.Commercial {
		key[0] = 0
	}
	if p, ok := g.pars[key]; ok {
		return p
	}
	return defaultPar(g.mode, ep, m)
}

// levelPic is the intermission title patch of a map and its name as text,
// for maps without one.
func (g *Game) levelPic(r mapRef) (patch, title string) {
	if mi := g.mapInfo.Map(g.mapName(r)); mi != nil {
		patch, title = mi.LevelPic, mi.LevelName
	}
	if patch == "" {
		if g.mode == game.Commercial {
			patch = fmt.Sprintf("CWILV%02d", r.m-1)
		} else {
			patch = fmt.Sprintf("WILV%d%d", r.ep-1, r.m-1)
		}
	}
	if title == "" {
		title = g.mapName(r)
	}
	return patch, title
}

// episode is an entry of the episode menu.
type episode struct {
	patch, name string
	key         rune
	start       mapRef
}

func (g *Game) episodes() []episode {
	var eps []episode
	if g.mode != game.Commercial && !g.mapInfo.ClearEpisodes {
		n := 3
		if g.mode == game.Retail {
			n = 4
		}
		for i := 1; i <= n; i++ {
			eps = append(eps, episode{patch: fmt.Sprintf("M_EPI%d", i), name: fmt.Sprintf("Episode %d", i),
				key: rune('0' + i), start: mapRef{i, 1}})
		}
	}
	for _, e := range g.mapInfo.Episodes {
		r, ok := g.parseMap(e.Map)
		if !ok {
			continue
		}
		ep := episode{patch: e.Patch, name: e.Name, start: r}
		if e.Key != "" {
			ep.key = []rune(strings.ToLower(e.Key))[0]
		}
		eps = append(eps, ep)
	}
	return eps
}
