package main

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// An in-app modal: a dim scrim plus a card that rises and fades in inside the
// main window (no separate OS window).

const (
	modalOpenMs  = 260
	modalCloseMs = 150
)

type setupOpt struct{ title, desc string }

var setupOpts = [7]setupOpt{
	{"Skip hardware requirements", "Windows 11 will not check TPM 2.0, Secure Boot, RAM, CPU or storage."},
	{"No internet, Wi-Fi or online account is asked (also on Surface). Setup asks you for a user name, unless the next option is on.", "No internet, Wi-Fi or online account is asked (also on Surface). Needs a local account, so one is created automatically (named after this PC's user)."},
	{"Make the account now, named after the user of this PC, so setup asks nothing.", "An offline account named after the user of this PC."},
	{"Use this PC's regional settings", "Same language, keyboard and time format as this PC."},
	{"Skip privacy questions", "No data-collection questions after the installation."},
	{"Turn off BitLocker auto-encryption", "The new system drive stays unencrypted."},
	{"Keep only Windows Pro and Enterprise", "Setup offers just these two (others are left out). Much faster for All-in-One ISOs."},
}

type modal struct {
	active  bool
	kind    int // 1 = question, 2 = Windows setup sheet
	title   string
	body    string
	yes, no string
	danger  bool
	onYes   func()
	t0      time.Time
	closing bool
	tClose  time.Time
}

func easeOut(t float64) float64 {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	u := 1 - t
	return 1 - u*u*u
}

// anim returns 0..1 (how far open the modal is).
func (m *modal) anim() float64 {
	if !m.active {
		return 0
	}
	if m.closing {
		t := float64(time.Since(m.tClose).Milliseconds()) / modalCloseMs
		if t >= 1 {
			return 0
		}
		return 1 - easeOut(t)*1
	}
	return easeOut(float64(time.Since(m.t0).Milliseconds()) / modalOpenMs)
}

func (m *modal) settled() bool {
	if !m.active {
		return true
	}
	if m.closing {
		return time.Since(m.tClose).Milliseconds() >= modalCloseMs
	}
	return time.Since(m.t0).Milliseconds() >= modalOpenMs
}

func (g *guiApp) openModal(m modal) {
	m.active, m.t0 = true, time.Now()
	g.modal = m
	pSetTimer.Call(g.hwnd, 3, 15, 0)
}

// ask shows a question inside the window; onYes runs when the user agrees.
func (g *guiApp) ask(title, body, yes, no string, danger bool, onYes func()) {
	g.openModal(modal{kind: 1, title: title, body: body, yes: yes, no: no, danger: danger, onYes: onYes})
}

func (g *guiApp) openSetup() {
	g.openModal(modal{kind: 2, title: "Windows setup", yes: "Done"})
}

func (g *guiApp) closeModal() {
	if g.modal.active && !g.modal.closing {
		g.modal.closing, g.modal.tClose = true, time.Now()
		pSetTimer.Call(g.hwnd, 3, 15, 0)
	}
}

// modalTick runs on timer 3: repaint while animating, stop when settled.
func (g *guiApp) modalTick() {
	if g.modal.closing && g.modal.settled() {
		g.modal = modal{}
	}
	if g.modal.settled() {
		pKillTimer.Call(g.hwnd, 3)
	}
	invalidate(g.hwnd)
}

func (g *guiApp) modalAnswer(yes bool) {
	if !g.modal.active || g.modal.closing {
		return
	}
	fn := g.modal.onYes
	g.closeModal()
	if yes && fn != nil {
		fn()
	}
}

func (g *guiApp) setupCount() int {
	n := 0
	for _, v := range g.opt {
		if v {
			n++
		}
	}
	return n
}

// ------------------------------------------------------------------ layout

func (g *guiApp) modalCard(l *layout) rc {
	S := g.S
	w := S(456)
	h := S(214)
	if g.modal.kind == 2 {
		h = S(84) + 7*S(60) + S(84)
	}
	x := (l.W - w) / 2
	y := (l.H - h) / 2
	return rc{x, y, w, h}
}

func (g *guiApp) modalButtons(l *layout) []btn {
	if !g.modal.active || g.modal.closing {
		return []btn{{idModalBlock, rc{0, 0, l.W, l.H}, false}}
	}
	S := g.S
	c := g.modalCard(l)
	var b []btn
	if g.modal.kind == 2 {
		for i := range setupOpts {
			b = append(b, btn{idOpt0 + i, rc{c.x, c.y + S(76) + i*S(60), c.w, S(60)}, g.setupAvailable(i)})
		}
		b = append(b, btn{idMYes, rc{c.x + S(24), c.y + c.h - S(64), c.w - S(48), S(44)}, true})
	} else {
		bw := (c.w - S(48) - S(12)) / 2
		b = append(b, btn{idMNo, rc{c.x + S(24), c.y + c.h - S(64), bw, S(44)}, true},
			btn{idMYes, rc{c.x + S(24) + bw + S(12), c.y + c.h - S(64), bw, S(44)}, true})
	}
	return b
}

// options that make no sense for the current choice are dimmed.
func (g *guiApp) setupAvailable(i int) bool { return true }

// ------------------------------------------------------------------ drawing

func (g *guiApp) drawModal(c *canvas, l *layout) {
	if !g.modal.active {
		return
	}
	p := g.pal
	S := g.S
	a := g.modal.anim()
	if a <= 0 {
		return
	}
	if c.gfx != 0 {
		c.round(rc{0, 0, l.W, l.H}, 1, 0x000000, uint8(float64(150)*a))
	}
	card := g.modalCard(l)
	card.y += int((1 - a) * float64(S(22)))
	// soft shadow
	for i := 5; i >= 1; i-- {
		sp := S(i * 3)
		c.round(rc{card.x - sp, card.y - sp + S(6), card.w + 2*sp, card.h + 2*sp}, S(20)+sp, 0x000000, uint8(float64(9)*a))
	}
	alpha := uint8(255 * a)
	c.round(card, S(20), p.border, alpha)
	bw := S(1)
	c.round(rc{card.x + bw, card.y + bw, card.w - 2*bw, card.h - 2*bw}, S(20)-bw, p.card, alpha)
	if a < 0.55 {
		return
	}
	m := g.modal
	c.text(m.title, rc{card.x + S(26), card.y + S(22), card.w - S(52), S(30)}, g.f.head, p.text, dtLeft|dtVCenter|dtSingleLine)
	if m.kind == 2 {
		g.drawSetupSheet(c, l, card)
	} else {
		c.text(m.body, rc{card.x + S(26), card.y + S(60), card.w - S(52), card.h - S(130)}, g.f.body, p.muted, dtLeft|dtWordBreak)
	}
	for _, b := range g.modalButtons(l) {
		switch b.id {
		case idMYes:
			col := p.accent
			if m.danger {
				col = p.red
			}
			if g.hover == idMYes {
				col = p.accentHi
				if m.danger {
					col = 0xF87171
				}
			}
			c.round(b.r, S(12), col, 255)
			c.text(m.yes, b.r, g.f.body, 0xFFFFFF, dtCenter|dtVCenter|dtSingleLine)
		case idMNo:
			bc := p.border
			if g.hover == idMNo {
				bc = p.accent
			}
			c.round(b.r, S(12), bc, 255)
			c.round(rc{b.r.x + bw, b.r.y + bw, b.r.w - 2*bw, b.r.h - 2*bw}, S(11), p.card, 255)
			c.text(m.no, b.r, g.f.body, p.text, dtCenter|dtVCenter|dtSingleLine)
		}
	}
}

func (g *guiApp) drawSetupSheet(c *canvas, l *layout, card rc) {
	p := g.pal
	S := g.S
	c.text("Choose what Windows setup should skip or preset. Windows 10 / 11 ISOs only.",
		rc{card.x + S(26), card.y + S(52), card.w - S(52), S(20)}, g.f.tiny, p.muted, dtLeft|dtVCenter|dtSingleLine|dtEllipsis)
	for i, o := range setupOpts {
		y := card.y + S(76) + i*S(60)
		if i > 0 {
			c.rect(card.x+S(26), y, card.w-S(52), S(1), p.border)
		}
		desc := o.desc
		if i == 2 {
			desc = "Made now, named \"" + g.userName() + "\". Off: setup asks you for a name."
		}
		if i == 3 {
			desc = "Same language, keyboard and time format as this PC (" + g.locale + ")."
		}
		tc := p.text
		if g.hover == idOpt0+i {
			tc = p.accent
		}
		tw := card.w - S(26) - S(26) - S(40) - S(18) // text column: leaves room for the switch
		c.text(o.title, rc{card.x + S(26), y + S(8), tw, S(22)}, g.f.body, tc, dtLeft|dtVCenter|dtSingleLine)
		c.text(desc, rc{card.x + S(26), y + S(29), tw, S(28)}, g.f.tiny, p.muted, dtLeft|dtWordBreak)
		sw := rc{card.x + card.w - S(26) - S(40), y + (S(60)-S(22))/2, S(40), S(22)}
		g.drawSwitch(c, sw, g.opt[i], true)
	}
}

func (g *guiApp) userName() string {
	u := os.Getenv("USERNAME")
	if u == "" {
		u = "User"
	}
	return u
}

func (g *guiApp) setupSummary() string {
	n := g.setupCount()
	if n == 0 {
		return "off"
	}
	return fmt.Sprintf("%d on", n)
}

func (g *guiApp) startQuestion(d Disk) string {
	q := fmt.Sprintf("%s\n%s · Disk %d\n\nEverything on this drive will be erased.", strings.TrimSpace(d.Name), humanSize(d.Size), d.Number)
	if g.mode == "multi" {
		q += "\nIt is prepared once for many ISOs; afterwards you can add more without erasing."
	}
	if d.Size > 256<<30 {
		q += "\nThis drive is very large — make sure it is not an external hard disk."
	}
	return q
}
