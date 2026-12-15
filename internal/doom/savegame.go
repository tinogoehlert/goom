package doom

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tinogoehlert/goom/internal/game"
)

const saveSlots = 6

// saveDir is per IWAD.
func (g *Game) saveDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		base = "."
	}
	iwad := strings.ToLower(strings.TrimSuffix(filepath.Base(g.opts.Files[0]), filepath.Ext(g.opts.Files[0])))
	return filepath.Join(base, "goom", "saves", iwad)
}

func (g *Game) savePath(slot int) string {
	return filepath.Join(g.saveDir(), fmt.Sprintf("save%d.gsg", slot))
}

func (g *Game) slotDescriptions() [saveSlots]string {
	var d [saveSlots]string
	for i := range d {
		f, err := os.Open(g.savePath(i))
		if err != nil {
			continue
		}
		if info, err := game.ReadSaveInfo(f); err == nil {
			d[i] = info.Description
			if d[i] == "" {
				d[i] = game.MapName(info.Mode, info.Episode, info.Map)
			}
		}
		f.Close()
	}
	return d
}

func (g *Game) canSave() bool {
	return !g.netGame() && g.state == stateLevel && g.world != nil && g.player.State == game.PlayerLive
}

func (g *Game) saveGame(slot int, desc string) error {
	if !g.canSave() {
		return fmt.Errorf("you can't save if you aren't playing")
	}
	if err := os.MkdirAll(g.saveDir(), 0o755); err != nil {
		return err
	}
	// a failed save must not destroy the old one
	tmp := g.savePath(slot) + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if err := g.world.Save(f, desc); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, g.savePath(slot)); err != nil {
		return err
	}
	g.quickSlot = slot
	g.stbar.msg, g.stbar.msgTics = "game saved.", messageTics
	return nil
}

func (g *Game) loadGame(slot int) error {
	f, err := os.Open(g.savePath(slot))
	if err != nil {
		return fmt.Errorf("empty slot")
	}
	defer f.Close()
	p := game.NewPlayer()
	w, err := game.LoadWorld(f, g.arch, g.gfx, p, g.snd)
	if err != nil {
		return err
	}
	g.snd.stopAll()
	g.player, g.world = p, w
	g.episode, g.mapNum, g.skill = w.Episode, w.Map, w.Skill
	g.quickSlot = slot
	g.enterLevel()
	return nil
}
