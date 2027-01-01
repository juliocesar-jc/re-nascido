package launcher

import (
	"math"
	"strconv"
	"time"

	"renascido/internal/canvas"
	"renascido/internal/hud"
	"renascido/internal/overlay"
)

// The page of the chat over the game shows, at the right, how each choice looks: the scene answers as the choice changes.

const sampleStep = .07 // s for each letter that is written

// chatSample is the picture at the side of the row id.
func (u *ui) chatSample(id string) func(canvas.Rect) {
	return func(r canvas.Rect) {
		c, ch := u.c, u.fs.Chat
		t := u.t - max(u.selAt, u.sampleAt) // since this choice came to the screen, or changed
		look := ch.Shown().Look(u.lang, id == "inmatch")
		pic := u.preview(map[bool]string{true: "precinct", false: "village"}[id == "inmatch"])
		if c.Fill(r, canvas.Grey(.06)); pic != nil {
			w, h := pic.Size()
			c.Picture(pic, r, 1, &canvas.Rect{L: float32(w * .1), T: float32(h * .1), R: float32(w * .9), B: float32(h * .9)})
		}
		s := hud.Sample{Look: look, Lines: []hud.Line{
			{Who: "Leon", Text: u.tr("sm_1"), Tint: hud.Tints[0]},
			{Who: "Ada", Text: u.tr("sm_2"), Tint: hud.Tints[6]},
			{Who: u.sampleName(), Text: u.tr("sm_3"), Tint: hud.Tints[max(0, min(u.fs.Color, len(hud.Tints)-1))]}}}
		s.Look.Stays = 0
		note := ""
		switch id {
		case "stay":
			if note = u.tr("sm_always"); ch.Seconds > 0 {
				s.Look.Stays = look.Stays
				turn := math.Mod(t, float64(ch.Seconds)+1.5) // it comes again after it is gone
				s.Age = time.Duration(turn * float64(time.Second))
				note = u.tr("sm_gone")
				if left := float64(ch.Seconds) - turn; left > 0 {
					note = u.tr("sm_left", strconv.Itoa(int(math.Ceil(left))))
				}
			}
		case "inmatch":
			clock := 151 - int(t)%150
			c.Text(u.font("tech", 22, false), "0"+strconv.Itoa(clock/60)+":"+strconv.Itoa(clock%60/10)+strconv.Itoa(clock%10), float64(r.L+r.R)/2, float64(r.T)+18, canvas.RGB(.85, .2, .2), canvas.Centre)
			if note = u.tr("sm_shown"); !ch.InMatch {
				note = u.tr("sm_hidden")
			}
		case "wkey":
			if ch.WriteKey == overlay.Off {
				note = u.tr("sm_no_key")
				break
			}
			words := []rune(u.tr("sm_write"))
			turn := math.Mod(t, .9+sampleStep*float64(len(words))+2)
			n := int((turn - .9) / sampleStep)
			if note = u.tr("sm_press", canvas.KeyMark(ch.WriteKey)); turn > .6 {
				s.Writing, s.Text, s.Caret = true, string(words[:max(0, min(n, len(words)))]), math.Mod(t, 1) < .55
			}
		case "snd":
			note = u.tr(map[bool]string{true: "sm_sound", false: "sm_silent"}[ch.Sound])
		}
		hud.DrawSample(u.kit, r, s)
		c.Outline(r, canvas.Grey(1).Alpha(.2), 1)
		if note != "" {
			f := u.font("sans", 13.5, true)
			w := c.Width(f, note) + 20
			wave := id == "snd"
			if wave {
				w += 30
			}
			b := canvas.Box(float64(r.R)-w-8, float64(r.B)-32, w, 24)
			c.Fill(b, canvas.RGB(0, 0, 0).Alpha(.78))
			c.Text(f, note, float64(b.R)-10, float64(b.T)+12, canvas.Grey(.92), canvas.Right)
			for i := range 4 { // the sound: still when there is none
				if !wave {
					break
				}
				h := 1.5
				if ch.Sound {
					h += 6 * math.Abs(math.Sin(u.t*5+float64(i)*1.1)) * max(.15, 1-math.Mod(t, 2.5)/1.2)
				}
				x := float64(b.L) + 12 + float64(i)*6
				c.Line(x, float64(b.T)+12-h, x, float64(b.T)+12+h, canvas.Grey(map[bool]float64{true: .95, false: .45}[ch.Sound]), 2.2)
			}
		}
	}
}

func (u *ui) sampleName() string {
	if u.set.named() {
		return short(u.set.PlayerName, 14)
	}
	return u.tr("sm_you")
}
