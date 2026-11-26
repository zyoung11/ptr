package main

import (
	"math"
	"time"
)

// evdev key codes from linux/input-event-codes.h
const (
	keyEsc   = 1
	keyQ     = 16
	keyW     = 17
	keyA     = 30
	keyS     = 31
	keyD     = 32
	keyH     = 35
	keyJ     = 36
	keyK     = 37
	keyL     = 38
	keySpace = 57
)

// btnLeft is the evdev button code of the left mouse button
const btnLeft = 0x110

// accelHalflife is the hold duration after which the move speed doubles
const accelHalflife = 1 * time.Second

// accelMax caps the move speed at a multiple of the base speed
const accelMax = 4.0

// actionKind names the effect of a key press
type actionKind int

const (
	actionNone actionKind = iota
	actionMove
	actionClick
	actionQuit
)

// action describes what a key press does to the pointer
type action struct {
	kind  actionKind
	dirX  float64
	dirY  float64
	step  float64
	speed float64
}

// resolveKey maps an evdev key code to an action given the movement config
func resolveKey(key uint32, cfg config) action {
	switch key {
	case keyW:
		return action{kind: actionMove, dirX: 0, dirY: -1, step: cfg.fineStep, speed: cfg.fineSpeed}
	case keyS:
		return action{kind: actionMove, dirX: 0, dirY: 1, step: cfg.fineStep, speed: cfg.fineSpeed}
	case keyA:
		return action{kind: actionMove, dirX: -1, dirY: 0, step: cfg.fineStep, speed: cfg.fineSpeed}
	case keyD:
		return action{kind: actionMove, dirX: 1, dirY: 0, step: cfg.fineStep, speed: cfg.fineSpeed}
	case keyK:
		return action{kind: actionMove, dirX: 0, dirY: -1, step: cfg.fastStep, speed: cfg.fastSpeed}
	case keyJ:
		return action{kind: actionMove, dirX: 0, dirY: 1, step: cfg.fastStep, speed: cfg.fastSpeed}
	case keyH:
		return action{kind: actionMove, dirX: -1, dirY: 0, step: cfg.fastStep, speed: cfg.fastSpeed}
	case keyL:
		return action{kind: actionMove, dirX: 1, dirY: 0, step: cfg.fastStep, speed: cfg.fastSpeed}
	case keySpace:
		return action{kind: actionClick}
	case keyEsc, keyQ:
		return action{kind: actionQuit}
	}
	return action{kind: actionNone}
}

// accelSpeed scales the base speed exponentially with hold duration
func accelSpeed(base float64, held time.Duration) float64 {
	v := base * math.Exp2(held.Seconds()/accelHalflife.Seconds())
	if v > base*accelMax {
		return base * accelMax
	}
	return v
}
