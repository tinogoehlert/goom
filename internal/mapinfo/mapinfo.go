// Package mapinfo reads UMAPINFO lumps, which describe the maps of a PWAD:
// names, intermission pictures, music, sky, map order and story texts.
package mapinfo

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// Map holds one map block. Empty strings and nil slices are unset.
type Map struct {
	Lump            string // E5M1, MAP07
	LevelName       string
	LevelPic        string
	Next            string
	NextSecret      string
	SkyTexture      string
	Music           string
	ExitPic         string
	EnterPic        string
	EndPic          string
	EndGame         bool
	EndBunny        bool
	EndCast         bool
	NoIntermission  bool
	InterText       []string // a single "clear" removes the default text
	InterTextSecret []string
	InterBackdrop   string
	InterMusic      string
	ParTime         int // seconds, 0 unset
	BossActions     []BossAction
	BossClear       bool // no boss death specials, not even the defaults
}

type BossAction struct {
	Thing        string
	Special, Tag int
}

// Episode is an entry for the episode menu.
type Episode struct {
	Patch, Name, Key string
	Map              string // first map
}

type Info struct {
	Maps          map[string]*Map
	Episodes      []Episode
	ClearEpisodes bool // the default episodes are dropped
}

func New() *Info { return &Info{Maps: map[string]*Map{}} }

// Map returns the block for a map lump name, or nil.
func (in *Info) Map(lump string) *Map {
	if in == nil {
		return nil
	}
	return in.Maps[strings.ToUpper(lump)]
}

// Ends reports whether the game ends after this map.
func (m *Map) Ends() bool { return m.EndGame || m.EndPic != "" || m.EndBunny || m.EndCast }

// Parse adds the maps of one UMAPINFO lump. A map defined again replaces
// the earlier block.
func (in *Info) Parse(text string) error {
	p := &parser{s: text, line: 1}
	for {
		tok, err := p.next()
		if err != nil {
			return err
		}
		if tok == "" {
			return nil
		}
		if !strings.EqualFold(tok, "map") {
			return p.errorf("expected 'map', got %q", tok)
		}
		name, err := p.next()
		if err != nil {
			return err
		}
		m := &Map{Lump: strings.ToUpper(name)}
		if err := p.expect("{"); err != nil {
			return err
		}
		if err := p.mapBody(in, m); err != nil {
			return err
		}
		in.Maps[m.Lump] = m
	}
}

func (p *parser) mapBody(in *Info, m *Map) error {
	for {
		key, err := p.next()
		if err != nil {
			return err
		}
		switch key {
		case "}":
			return nil
		case "":
			return p.errorf("missing '}'")
		}
		if err := p.expect("="); err != nil {
			return err
		}
		vals, err := p.values()
		if err != nil {
			return err
		}
		if err := setField(in, m, strings.ToLower(key), vals); err != nil {
			return p.errorf("%s: %v", key, err)
		}
	}
}

func setField(in *Info, m *Map, key string, v []value) error {
	str := func() (string, error) {
		if len(v) != 1 {
			return "", fmt.Errorf("want one value")
		}
		return v[0].s, nil
	}
	var err error
	switch key {
	case "levelname":
		m.LevelName, err = str()
	case "levelpic":
		m.LevelPic, err = str()
	case "next":
		m.Next, err = str()
	case "nextsecret":
		m.NextSecret, err = str()
	case "skytexture":
		m.SkyTexture, err = str()
	case "music":
		m.Music, err = str()
	case "exitpic":
		m.ExitPic, err = str()
	case "enterpic":
		m.EnterPic, err = str()
	case "endpic":
		m.EndPic, err = str()
	case "interbackdrop":
		m.InterBackdrop, err = str()
	case "intermusic":
		m.InterMusic, err = str()
	case "endgame":
		m.EndGame = isTrue(v)
	case "endbunny":
		m.EndBunny = isTrue(v)
	case "endcast":
		m.EndCast = isTrue(v)
	case "nointermission":
		m.NoIntermission = isTrue(v)
	case "partime":
		m.ParTime, err = v[0].int()
	case "intertext":
		m.InterText = lines(v)
	case "intertextsecret":
		m.InterTextSecret = lines(v)
	case "episode":
		if len(v) == 1 && v[0].ident == "clear" {
			in.Episodes, in.ClearEpisodes = nil, true
			return nil
		}
		if len(v) < 2 {
			return fmt.Errorf("want patch, name[, key]")
		}
		e := Episode{Patch: v[0].s, Name: v[1].s, Map: m.Lump}
		if len(v) > 2 {
			e.Key = v[2].s
		}
		in.Episodes = append(in.Episodes, e)
	case "bossaction":
		if len(v) == 1 && v[0].ident == "clear" {
			m.BossClear, m.BossActions = true, nil
			return nil
		}
		if len(v) != 3 {
			return fmt.Errorf("want thing, special, tag")
		}
		a := BossAction{Thing: v[0].s}
		if a.Special, err = v[1].int(); err == nil {
			a.Tag, err = v[2].int()
		}
		m.BossActions = append(m.BossActions, a)
	}
	return err // unknown keys (label, author, ...) are ignored
}

func isTrue(v []value) bool { return len(v) == 1 && v[0].ident != "false" }

func lines(v []value) []string {
	if len(v) == 1 && v[0].ident == "clear" {
		return []string{"clear"}
	}
	out := make([]string, len(v))
	for i, x := range v {
		out[i] = x.s
	}
	return out
}

type value struct {
	s     string // text of the token, unquoted
	ident string // lower case, for unquoted words
}

func (v value) int() (int, error) { return strconv.Atoi(v.s) }

type parser struct {
	s    string
	pos  int
	line int
}

func (p *parser) errorf(format string, args ...any) error {
	return fmt.Errorf("UMAPINFO line %d: %s", p.line, fmt.Sprintf(format, args...))
}

func (p *parser) expect(want string) error {
	tok, err := p.next()
	if err != nil {
		return err
	}
	if tok != want {
		return p.errorf("expected %q, got %q", want, tok)
	}
	return nil
}

// values reads a comma separated list up to the end of the line.
func (p *parser) values() ([]value, error) {
	var out []value
	for {
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		out = append(out, v)
		if !p.comma() {
			return out, nil
		}
	}
}

func (p *parser) value() (value, error) {
	p.skipSpace()
	if p.pos < len(p.s) && p.s[p.pos] == '"' {
		s, err := p.quoted()
		return value{s: s}, err
	}
	tok, err := p.next()
	if err != nil {
		return value{}, err
	}
	if tok == "" || tok == "}" {
		return value{}, p.errorf("missing value")
	}
	return value{s: tok, ident: strings.ToLower(tok)}, nil
}

func (p *parser) comma() bool {
	p.skipSpace()
	if p.pos < len(p.s) && p.s[p.pos] == ',' {
		p.pos++
		return true
	}
	return false
}

func (p *parser) quoted() (string, error) {
	p.pos++ // opening quote
	var b strings.Builder
	for p.pos < len(p.s) {
		c := p.s[p.pos]
		p.pos++
		switch c {
		case '"':
			return b.String(), nil
		case '\\':
			if p.pos < len(p.s) {
				b.WriteByte(p.s[p.pos])
				p.pos++
			}
		case '\n':
			p.line++
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	return "", p.errorf("unterminated string")
}

// next returns the next word or one of { } = , and "" at the end.
func (p *parser) next() (string, error) {
	p.skipSpace()
	if p.pos >= len(p.s) {
		return "", nil
	}
	c := p.s[p.pos]
	switch c {
	case '{', '}', '=', ',':
		p.pos++
		return string(c), nil
	case '"':
		return p.quoted()
	}
	start := p.pos
	for p.pos < len(p.s) {
		r := rune(p.s[p.pos])
		if unicode.IsSpace(r) || strings.ContainsRune("{}=,\"", r) || strings.HasPrefix(p.s[p.pos:], "//") {
			break
		}
		p.pos++
	}
	return p.s[start:p.pos], nil
}

func (p *parser) skipSpace() {
	for p.pos < len(p.s) {
		switch {
		case p.s[p.pos] == '\n':
			p.line++
			p.pos++
		case unicode.IsSpace(rune(p.s[p.pos])):
			p.pos++
		case strings.HasPrefix(p.s[p.pos:], "//"):
			for p.pos < len(p.s) && p.s[p.pos] != '\n' {
				p.pos++
			}
		case strings.HasPrefix(p.s[p.pos:], "/*"):
			end := strings.Index(p.s[p.pos+2:], "*/")
			if end < 0 {
				p.pos = len(p.s)
				return
			}
			p.line += strings.Count(p.s[p.pos:p.pos+2+end], "\n")
			p.pos += end + 4
		default:
			return
		}
	}
}
