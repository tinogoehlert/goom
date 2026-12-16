package mapinfo

import (
	"reflect"
	"testing"
)

const sample = `// comment
map E5M6
{
	LevelName = "Unspeakable Persecution"
	LevelPic = "WILV45"
	Next = "E5M7"
	NextSecret = "E5M9" /* block
	comment */
	Music = "D_E5M6"
	Episode = "M_EPI5", "SIGIL", "S"
	partime = 420
}

map E5M8
{
	EndPic = "CREDIT"
	InterText = "first line",
				"",
				"say \"hi\""
	BossAction = clear
	label = clear
}

map e5m9 { endgame = true }
`

func TestParse(t *testing.T) {
	in := New()
	if err := in.Parse(sample); err != nil {
		t.Fatal(err)
	}
	m := in.Map("E5M6")
	if m == nil || m.LevelName != "Unspeakable Persecution" || m.NextSecret != "E5M9" || m.ParTime != 420 || m.Music != "D_E5M6" {
		t.Fatalf("E5M6: %+v", m)
	}
	want := []Episode{{Patch: "M_EPI5", Name: "SIGIL", Key: "S", Map: "E5M6"}}
	if !reflect.DeepEqual(in.Episodes, want) {
		t.Fatalf("episodes %+v", in.Episodes)
	}
	m = in.Map("E5M8")
	if !reflect.DeepEqual(m.InterText, []string{"first line", "", `say "hi"`}) || !m.BossClear || !m.Ends() {
		t.Fatalf("E5M8: %+v", m)
	}
	if m := in.Map("E5M9"); m == nil || !m.EndGame {
		t.Fatalf("E5M9: %+v", m)
	}
}

func TestParseErrors(t *testing.T) {
	for _, s := range []string{`map E1M1 { levelname = "x"`, `map E1M1 { levelname }`, `E1M1 {}`, `map E1M1 { partime = soon }`} {
		if err := New().Parse(s); err == nil {
			t.Errorf("no error for %q", s)
		}
	}
}
