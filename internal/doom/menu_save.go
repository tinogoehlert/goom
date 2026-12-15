package doom

import (
	"strings"

	"github.com/tinogoehlert/goom/internal/platform"
)

func (m *menuSystem) openLoad() {
	if m.g.netGame() {
		m.message("You can't load while in a net game!\n\npress a key.")
		return
	}
	m.slots = m.g.slotDescriptions()
	m.active = true
	m.setPage(m.load)
	m.g.snd.local("swtchn")
}

func (m *menuSystem) openSave() {
	if !m.g.canSave() {
		m.message("You can't save if you aren't playing!\n\npress a key.")
		return
	}
	m.slots = m.g.slotDescriptions()
	m.active = true
	m.setPage(m.save)
	m.g.snd.local("swtchn")
}

func (m *menuSystem) loadSlot(slot int) {
	if m.slots[slot] == "" {
		return
	}
	if err := m.g.loadGame(slot); err != nil {
		m.message("Could not load the game:\n" + err.Error() + "\n\npress a key.")
		return
	}
	m.close()
}

func (m *menuSystem) saveSlot(slot int) {
	m.editSlot = slot
	m.editText = m.slots[slot]
}

const maxDescription = 24

func (m *menuSystem) editKey(k platform.Key, c rune) {
	switch {
	case k == platform.KeyEscape:
		m.editSlot = -1
	case k == platform.KeyEnter:
		desc := strings.TrimSpace(m.editText)
		if desc == "" {
			desc = m.g.levelTitle()
		}
		slot := m.editSlot
		m.editSlot = -1
		if err := m.g.saveGame(slot, desc); err != nil {
			m.message("Could not save the game:\n" + err.Error() + "\n\npress a key.")
			return
		}
		m.close()
	case k == platform.KeyBackspace:
		if r := []rune(m.editText); len(r) > 0 {
			m.editText = string(r[:len(r)-1])
		}
	case c >= ' ' && c < 127 && len(m.editText) < maxDescription:
		if c == ' ' || m.g.v.glyph(c) != nil {
			m.editText += strings.ToUpper(string(c))
		}
	}
}

func (m *menuSystem) quickSave() {
	if !m.g.canSave() {
		m.message("You can't save if you aren't playing!\n\npress a key.")
		return
	}
	slot := m.g.quickSlot
	if slot < 0 {
		m.openSave()
		m.message("Pick a quicksave slot.\n\npress a key.")
		return
	}
	desc := m.g.slotDescriptions()[slot]
	m.ask("Quicksave over your game named\n\n'"+desc+"'?\n\npress y or n.", func() {
		if err := m.g.saveGame(slot, desc); err != nil {
			m.message("Could not save the game:\n" + err.Error() + "\n\npress a key.")
		}
	})
}

func (m *menuSystem) quickLoad() {
	slot := m.g.quickSlot
	if slot < 0 {
		m.message("You haven't picked a quicksave slot yet!\n\npress a key.")
		return
	}
	desc := m.g.slotDescriptions()[slot]
	m.ask("Do you want to quickload the game named\n\n'"+desc+"'?\n\npress y or n.", func() {
		if err := m.g.loadGame(slot); err != nil {
			m.message("Could not load the game:\n" + err.Error() + "\n\npress a key.")
		}
	})
}

func (m *menuSystem) drawSlot(x, y, slot int) {
	v := m.g.v
	v.named(x-8, y+7, "M_LSLEFT")
	for i := 0; i < 24; i++ {
		v.named(x+i*8, y+7, "M_LSCNTR")
	}
	v.named(x+24*8, y+7, "M_LSRGHT")
	text := m.slots[slot]
	if m.editSlot == slot {
		text = m.editText
		if m.skullTime&8 != 0 {
			text += "_"
		}
	} else if text == "" {
		text = "empty slot"
	}
	v.text(x, y, text)
}
