package overlay

import (
	"encoding/binary"
	"fmt"
	"math"
	"syscall"
	"time"
	"unsafe"
)

// The notice of an achievement, in the corner of the screen as Steam shows its own: a picture, the name and what it
// asked for. It comes up, stays for some seconds and goes down, one at a time.

var pPlaySound = syscall.NewLazyDLL("winmm.dll").NewProc("PlaySoundW")

const (
	wonWidth, wonHeight = 400, 100
	wonTimer            = 2
	wonStays            = 6 * time.Second
	wonMoves            = 260 * time.Millisecond
)

// ShowWon shows an achievement over the game, after the ones that are still waiting.
func (o *Overlay) ShowWon(w Won) bool {
	if o == nil || o.won == 0 {
		return false
	}
	o.mu.Lock()
	o.wins = append(o.wins, w)
	o.mu.Unlock()
	pPostMessage.Call(o.won, wmWon, 0, 0)
	return true
}

func wonProc(h, msg, w, l uintptr) uintptr {
	o := current
	switch {
	case o == nil || o.won == 0:
	case msg == wmPaint:
		o.paint(h, o.drawWon)
		return 0
	case msg == wmEraseBkgnd:
		return 1
	case msg == wmWon:
		if o.wonAt.IsZero() {
			o.nextWon()
		}
		return 0
	case msg == wmTimer:
		o.moveWon()
		return 0
	}
	r, _, _ := pDefWindowProc.Call(h, msg, w, l)
	return r
}

func (o *Overlay) nextWon() {
	o.mu.Lock()
	some := len(o.wins) > 0
	if some {
		o.wonNow, o.wins = o.wins[0], o.wins[1:]
	}
	o.mu.Unlock()
	if !some {
		o.wonAt = time.Time{}
		pKillTimer.Call(o.won, wonTimer)
		pShowWindow.Call(o.won, swHide)
		return
	}
	front := findGameWindow()
	if front == 0 {
		front, _, _ = pGetForeground.Call()
	}
	at := o.screen(front)
	pSetWindowPos.Call(o.won, topmostPos, uintptr(at.L), uintptr(at.T), 10, 10, posNoAct)
	k := o.dpi(o.won)
	w, h := int32(wonWidth*k), int32(wonHeight*k)
	o.wonPlace, o.wonAt = rect{at.R - w - int32(16*k), at.B - h, at.R - int32(16*k), at.B}, time.Now()
	o.moveWon()
	pInvalidate.Call(o.won, 0, 0)
	pShowWindow.Call(o.won, swNoAct)
	pSetTimer.Call(o.won, wonTimer, 15, 0)
	pPlaySound.Call(uintptr(unsafe.Pointer(&chime[0])), 0, 0x1|0x2|0x4) // now and without waiting, from memory
}

// moveWon puts the window where it should be at this moment.
func (o *Overlay) moveWon() {
	in := time.Since(o.wonAt)
	if in > wonStays+2*wonMoves {
		o.nextWon()
		return
	}
	up := min(1, float64(in)/float64(wonMoves), float64(wonStays+2*wonMoves-in)/float64(wonMoves))
	up = 1 - math.Pow(1-max(0, up), 3)
	r := o.wonPlace
	h := r.B - r.T
	// It rises from the edge of the screen: what is still below it is left out, or it would show on a monitor under this one.
	shown := max(1, int32(up*float64(h)))
	pSetWindowPos.Call(o.won, topmostPos, uintptr(r.L), uintptr(r.B-shown), uintptr(r.R-r.L), uintptr(shown), posNoAct)
}

func (o *Overlay) drawWon(dc uintptr, w, _ int32) {
	n := o.wonNow
	k := float64(w) / wonWidth
	px := func(v float64) int32 { return int32(v*k + .5) }
	fill(dc, rect{0, 0, w, px(wonHeight)}, cLine)
	fill(dc, rect{1, 1, w - 1, px(wonHeight)}, cBack)
	left := px(16)
	if n.Pic != nil {
		o.drawImage(dc, n.Pic, px(12), px(12), px(76), px(76))
		left = px(102)
	}
	right := w - px(14)
	top := tr(n.Lang, "Conquista desbloqueada")
	text(dc, top, rect{left, px(10), right, px(28)}, fontText, 13*k, cMute, alignLeft)
	if n.Of > 0 {
		text(dc, fmt.Sprintf("%d/%d", n.N, n.Of), rect{left, px(10), right, px(28)}, fontText, 13*k, cMute, alignRight)
	}
	text(dc, n.Title, rect{left, px(28), right, px(54)}, fontCond, 21*k, cInk, alignLeft)
	paragraph(dc, n.About, rect{left, px(56), right, px(92)}, fontText, 13*k, cMute)
}

// chime is the sound of the notice, a small WAV made here: two soft bells.
var chime = func() []byte {
	const rate = 22050
	n := rate * 9 / 10
	b := append([]byte("RIFF"), binary.LittleEndian.AppendUint32(nil, uint32(36+2*n))...)
	b = append(b, "WAVEfmt "...)
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(rate), uint32(2 * rate), uint16(2), uint16(16)} {
		b, _ = binary.Append(b, binary.LittleEndian, v)
	}
	b = binary.LittleEndian.AppendUint32(append(b, "data"...), uint32(2*n))
	bell := func(t, hz float64) float64 {
		if t < 0 {
			return 0
		}
		return min(1, t*400) * math.Exp(-5.5*t) * (math.Sin(2*math.Pi*hz*t) + .3*math.Sin(4*math.Pi*hz*t)*math.Exp(-6*t))
	}
	for i := range n {
		t := float64(i) / rate
		v := .11 * (bell(t, 880) + bell(t-.13, 1318.5))
		b = binary.LittleEndian.AppendUint16(b, uint16(int16(v*32767)))
	}
	return b
}()
