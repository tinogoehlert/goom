package game

import "testing"

func TestDehacked(t *testing.T) {
	spider, clip := *mobjInfo[MTSpider], *mobjInfo[43]
	defer func() { *mobjInfo[MTSpider], *mobjInfo[43] = spider, clip }()

	pars := Pars{}
	skipped := ApplyDehacked(`Patch File for DeHackEd v3.0
Doom version = 21

Thing 20 (SpiderMastermind)
Hit points = 9000
Bits = 123

Thing 64 (Ammo clip)
Mass = 7

Frame 12
Duration = 3

[PARS]
par 6 1 480
par 7 90
`, pars)
	if mobjInfo[MTSpider].Name != "SPIDER" || mobjInfo[MTSpider].Health != 9000 {
		t.Errorf("spider: %s %d", mobjInfo[MTSpider].Name, mobjInfo[MTSpider].Health)
	}
	if mobjInfo[43].Name != "CLIP" || mobjInfo[43].Mass != 7 {
		t.Errorf("clip: %s %d", mobjInfo[43].Name, mobjInfo[43].Mass)
	}
	if pars[[2]int{6, 1}] != 480 || pars[[2]int{0, 7}] != 90 {
		t.Errorf("pars %v", pars)
	}
	if len(skipped) != 2 || skipped[0] != "Thing Bits" || skipped[1] != "Frame" {
		t.Errorf("skipped %q", skipped)
	}
}
