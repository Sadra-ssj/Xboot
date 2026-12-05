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
	{"Skip Microsoft account and network", "No internet, Wi-Fi or online account is asked (also on Surface). Setup asks you for a user name, unless the next option is on."},
	{"Create a local account", "Make the account now, named after the user of this PC, so setup asks nothing."},
	{"Use this PC's regional settings", "Same language, keyboards, formats and time zone as this PC."},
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
func (m *modal) anim() fl