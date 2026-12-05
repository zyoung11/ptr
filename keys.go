package main

import (
	"math"
	"time"
)

// evdev key codes from linux/input-event-codes.h
const (
	keyEsc        = 1
	keyBackspace  = 14
	keyTab        = 15
	keyQ          = 16
	keyW          = 17
	keyE          = 18
	keyR          = 19
	keyT          = 20
	keyY          = 21
	keyU          = 22
	keyI          = 23
	keyO          = 24
	keyP          = 25
	keyEnter      = 28
	keyLeftCtrl   = 29
	keyA          = 30
	keyS          = 31
	keyD          = 32
	keyF          = 33
	keyG          = 34
	keyH          = 35
	keyJ          = 36
	keyK          = 37
	keyL          = 38
	keyLeftAlt    = 56
	keyZ          = 44
	keyX          = 45
	keyC          = 46
	keyV          = 47
	keyB          = 48
	keyN          = 49
	keyM          = 50
	keyLeftShift  = 42
	keyRightShift = 54
	keySpace      = 57
	keyRightCtrl  = 97
	keyRightAlt   = 100
	keyLeftMeta   = 125
	keyRightMeta  = 126
)

// modifier bits used in binding names
const (
	modShift = 1 << iota
	modCtrl
	modAlt
	modSuper
)

// modifierNames maps modifier names to their bit
var modifierNames = map[string]uint32{
	"shift": modShift,
	"ctrl":  modCtrl,
	"alt":   modAlt,
	"super": modSuper,
}

// modifierKeys maps modifier key codes to their bit
var modifierKeys = map[uint32]uint32{
	keyLeftShift:  modShift,
	keyRightShift: modShift,
	keyLeftCtrl:   modCtrl,
	keyRightCtrl:  modCtrl,
	keyLeftAlt:    modAlt,
	keyRightAlt:   modAlt,
	keyLeftMeta:   modSuper,
	keyRightMeta:  modSuper,
}

// keyCodes maps key names to evdev key codes
var keyCodes = map[string]uint32{
	"esc":       keyEsc,
	"backspace": keyBackspace,
	"tab":       keyTab,
	"q":         keyQ,
	"w":         keyW,
	"e":         keyE,
	"r":         keyR,
	"t":         keyT,
	"y":         keyY,
	"u":         keyU,
	"i":         keyI,
	"o":         keyO,
	"p":         keyP,
	"enter":     keyEnter,
	"a":         keyA,
	"s":         keyS,
	"d":         keyD,
	"f":         keyF,
	"g":         keyG,
	"h":         keyH,
	"j":         keyJ,
	"k":         keyK,
	"l":         keyL,
	"z":         keyZ,
	"x":         keyX,
	"c":         keyC,
	"v":         keyV,
	"b":         keyB,
	"n":         keyN,
	"m":         keyM,
	"space":     keySpace,
	"1":         2,
	"2":         3,
	"3":         4,
	"4":         5,
	"5":         6,
	"6":         7,
	"7":         8,
	"8":         9,
	"9":         10,
	"0":         11,
	"-":         12,
	"=":         13,
	"[":         26,
	"]":         27,
	";":         39,
	"'":         40,
	"`":         41,
	"\\":        43,
	",":         51,
	".":         52,
	"/":         53,
}

// buttonCodes maps button names to evdev button codes
var buttonCodes = map[string]uint32{
	"left":   btnLeft,
	"right":  btnRight,
	"middle": btnMiddle,
}

// evdev button codes of the mouse buttons
const (
	btnLeft   = 0x110
	btnRight  = 0x111
	btnMiddle = 0x112
)

// actionKind names the effect of a key press
type actionKind int

const (
	actionNone actionKind = iota
	actionMove
	actionButton
	actionScroll
	actionQuit
)

// speedGroup is one movement profile for continuous input
type speedGroup struct {
	tap    float64
	rate   float64
	window time.Duration
}

// binding is a resolved runtime key binding
type binding struct {
	kind   actionKind
	dirX   float64
	dirY   float64
	button uint32
	speed  speedGroup
}

// accelSpeed scales the base speed toward the speed cap with a soft cap so
// the speed covers half of the remaining gap to the cap every halflife
func accelSpeed(base float64, held time.Duration, halflife time.Duration, maxMult float64) float64 {
	limit := base * maxMult
	gap := 1 - math.Exp2(-held.Seconds()/halflife.Seconds())
	return base + (limit-base)*gap
}
