package kube

import (
	"cmp"
	"slices"

	"github.com/tinogoehlert/goom/internal/game"
)

// rising toughness; a missing monster falls back to an earlier one
var monsterOrder = []struct{ name, typ string }{
	{"zombieman", "POSSESSED"},
	{"shotgunguy", "SHOTGUY"},
	{"ss", "WOLFSS"},
	{"chaingunner", "CHAINGUY"},
	{"lostsoul", "SKULL"},
	{"imp", "TROOP"},
	{"demon", "SERGEANT"},
	{"spectre", "SHADOWS"},
	{"cacodemon", "HEAD"},
	{"painelemental", "PAIN"},
	{"hellknight", "KNIGHT"},
	{"revenant", "UNDEAD"},
	{"arachnotron", "BABY"},
	{"mancubus", "FATSO"},
	{"baron", "BRUISER"},
	{"archvile", "VILE"},
	{"spidermastermind", "SPIDER"},
	{"cyberdemon", "CYBORG"},
}

var monsterTypes = map[string]int{}

func init() {
	for i, m := range monsterOrder {
		monsterTypes[m.name] = i
	}
}

func MonsterNames() []string {
	var n []string
	for _, m := range monsterOrder {
		n = append(n, m.name)
	}
	return n
}

func resolveMonster(w *game.World, name string) (game.MobjType, bool) {
	i, ok := monsterTypes[name]
	if !ok {
		i = 0
	}
	for ; i >= 0; i-- {
		t := game.TypeByName(monsterOrder[i].typ)
		if w.CanSpawn(t) {
			return t, true
		}
	}
	return 0, false
}

func sortPods(p []Pod) {
	slices.SortFunc(p, func(a, b Pod) int {
		if c := cmp.Compare(a.Namespace, b.Namespace); c != 0 {
			return c
		}
		return cmp.Compare(a.Name, b.Name)
	})
}
