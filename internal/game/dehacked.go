package game

import (
	"bufio"
	"strconv"
	"strings"

	. "github.com/tinogoehlert/goom/internal/fixed"
)

// Pars are par times in seconds by [episode, map]; Doom II uses episode 0.
type Pars map[[2]int]int

// ApplyDehacked applies the Thing values and par times of a DeHackEd patch
// to the global thing table. Other sections are skipped and reported.
func ApplyDehacked(text string, pars Pars) (skipped []string) {
	var thing *MobjInfo
	section := ""
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' || strings.HasPrefix(line, "Patch File") {
			continue
		}
		if key, val, ok := strings.Cut(line, "="); ok && section == "Thing" {
			if thing != nil && !setThingField(thing, strings.TrimSpace(key), strings.TrimSpace(val)) {
				skipped = append(skipped, "Thing "+strings.TrimSpace(key))
			}
			continue
		} else if ok {
			continue // header values and fields of skipped sections
		}
		f := strings.Fields(line)
		switch {
		case strings.EqualFold(f[0], "Thing") && len(f) > 1:
			section, thing = "Thing", nil
			if n, err := strconv.Atoi(f[1]); err == nil {
				if t, ok := dehThing(n); ok {
					thing = mobjInfo[t]
				}
			}
		case strings.EqualFold(f[0], "[PARS]"):
			section = "PARS"
		case section == "PARS" && strings.EqualFold(f[0], "par"):
			addPar(pars, f[1:])
		default:
			if section != f[0] {
				skipped = append(skipped, f[0])
			}
			section = f[0]
		}
	}
	return skipped
}

// dehThing maps a DeHackEd thing number to our table, which has CLIP
// before the armor instead of after the megasphere.
func dehThing(n int) (MobjType, bool) {
	switch {
	case n < 1 || n > len(mobjInfo):
		return 0, false
	case n >= 44 && n <= 63:
		return MobjType(n), true
	case n == 64:
		return MobjType(43), true
	}
	return MobjType(n - 1), true
}

func setThingField(mi *MobjInfo, key, val string) bool {
	n, err := strconv.Atoi(val)
	if err != nil {
		return false
	}
	switch strings.ToLower(key) {
	case "hit points":
		mi.Health = n
	case "reaction time":
		mi.ReactionTime = n
	case "pain chance":
		mi.PainChance = n
	case "mass":
		mi.Mass = n
	case "missile damage":
		mi.Damage = n
	case "speed":
		mi.Speed = Fixed(n)
	case "width":
		mi.Radius = Fixed(n)
	case "height":
		mi.Height = Fixed(n)
	default:
		return false
	}
	return true
}

// addPar reads "e m secs" or, for Doom II, "m secs".
func addPar(pars Pars, f []string) {
	var v []int
	for _, s := range f {
		n, err := strconv.Atoi(s)
		if err != nil {
			return
		}
		v = append(v, n)
	}
	switch len(v) {
	case 3:
		pars[[2]int{v[0], v[1]}] = v[2]
	case 2:
		pars[[2]int{0, v[0]}] = v[1]
	}
}

// ThingHealth is the spawn health of a thing type, after DeHackEd patches.
func ThingHealth(t MobjType) int { return mobjInfo[t].Health }
