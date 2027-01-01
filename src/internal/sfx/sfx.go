// Package sfx makes the sounds of the launcher. They are all computed here, out of clicks, tones and noise, in the
// manner of the menus of the modern survival horror games: dry, short, with a little room around the big ones. No
// recording of any game is in them.
package sfx

import (
	"math"
	"math/rand/v2"
	"slices"
)

// Rate is the samples per second of every sound, in one channel.
const Rate = 44100

// ID is one of the sounds.
type ID int

const (
	Move    ID = iota // the cursor goes to another item
	Turn              // a value changes
	Select            // something is chosen
	Back              // one step back
	Tab               // another tab
	Popup             // a question or a message opens
	Error             // it cannot be done
	Type              // a letter is written
	Copy              // copied
	Start             // the game is being opened
	Request           // someone asks to come in
	Joined            // someone came in, or we did
	Left              // someone left
	Refused           // turned down, or the server was lost
	Online            // the server opened to friends
	Offline           // and closed
	Found             // a server appeared on the network
	Unlock            // achievements changed
	PadOn             // a controller was found
	PadOff            // and gone
	Intro             // the launcher opens
	Message           // somebody wrote in the chat
	Ready             // somebody is ready to play
	Call              // everybody is called to the match
	Vote              // there is something to vote on
	count
)

var names = [count]string{"move", "turn", "select", "back", "tab", "popup", "error", "type", "copy", "start", "request",
	"joined", "left", "refused", "online", "offline", "found", "unlock", "pad-on", "pad-off", "intro",
	"message", "ready", "call", "vote"}

func (id ID) String() string { return names[id] }

// All are the sounds there are.
func All() []ID {
	all := make([]ID, count)
	for i := range all {
		all[i] = ID(i)
	}
	return all
}

// take is a sound being made.
type take struct {
	x    []float64
	rand *rand.Rand
}

func (t *take) span(at, long float64) (int, int) {
	a := int(at * Rate)
	b := a + int(long*Rate)
	if b > len(t.x) {
		t.x = append(t.x, make([]float64, b-len(t.x))...)
	}
	return a, b
}

// tone is a note that begins at once and dies away: decay is the time it takes to fall to a third.
func (t *take) tone(at, hz, amp, decay float64) { t.glide(at, hz, hz, amp, .0008, decay) }

// glide is a tone that goes from one pitch to another and takes attack seconds to arrive at its loudest.
func (t *take) glide(at, from, to, amp, attack, decay float64) {
	a, b := t.span(at, attack+decay*6)
	phase := 0.0
	for i := a; i < b; i++ {
		s := float64(i-a) / Rate
		hz := to + (from-to)*math.Exp(-s/(decay*.7))
		phase += 2 * math.Pi * hz / Rate
		t.x[i] += amp * math.Sin(phase) * min(1, s/attack) * math.Exp(-max(0, s-attack)/decay)
	}
}

// hiss is noise around a pitch, which may move: the body of a click, the rustle of paper. q says how narrow it is.
func (t *take) hiss(at, from, to, q, amp, attack, decay float64) {
	a, b := t.span(at, attack+decay*6)
	var low, band float64
	for i := a; i < b; i++ {
		s := float64(i-a) / Rate
		p := float64(i-a) / float64(b-a)
		f := 2 * math.Sin(math.Pi*min(from*math.Pow(to/from, p), Rate/6.5)/Rate)
		in := t.rand.Float64()*2 - 1
		low += f * band
		high := in - low - band/q
		band += f * high
		t.x[i] += amp * band / math.Sqrt(q) * min(1, s/attack) * math.Exp(-max(0, s-attack)/decay)
	}
}

// click is the dry knock of a switch of a menu: a spark of noise, three short rings and a little weight under them.
func (t *take) click(at, amp, bright float64) {
	t.hiss(at, 9400*bright, 8200*bright, 1.2, amp*1.7, .0002, .0017)
	t.tone(at, 1180*bright, amp*.55, .0042)
	t.tone(at, 2790*bright, amp*.30, .0036)
	t.tone(at, 6620*bright, amp*.22, .0022)
	t.tone(at, 312, amp*.20, .0065)
}

// bell is a soft struck note with the uneven ring of metal.
func (t *take) bell(at, hz, amp, decay float64) {
	t.glide(at, hz, hz, amp, .004, decay)
	t.tone(at, hz*2.003, amp*.28, decay*.55)
	t.tone(at, hz*2.76, amp*.13, decay*.33)
	t.tone(at, hz*5.4, amp*.05, decay*.15)
}

// pluck is the note of the menus when something is decided: low, woody, with a glint on top.
func (t *take) pluck(at, hz, amp, decay float64) {
	t.glide(at, hz, hz, amp, .007, decay)
	t.tone(at, hz*2, amp*.30, decay*.7)
	t.tone(at, hz*3.01, amp*.16, decay*.5)
	t.tone(at, hz*6.6, amp*.07, decay*.35)
}

// thud is a blow felt more than heard.
func (t *take) thud(at, hz, amp, decay float64) {
	t.glide(at, hz*2.2, hz, amp, .0015, decay)
	t.hiss(at, 420, 160, .8, amp*.5, .001, decay*.45)
}

// The sounds below are of things: struck, dragged, turned. None of them has a note to whistle.

// mode is one of the ways a thing rings when it is struck: its pitch, how long it takes to die and how much of it there is.
type mode struct{ hz, decay, level float64 }

// add puts a sound made apart into this one, its loudest point at amp.
func (t *take) add(at, amp float64, x []float64) {
	top := 1e-9
	for _, v := range x {
		top = max(top, math.Abs(v))
	}
	a, _ := t.span(at, float64(len(x)+1)/Rate) // one to spare: the two roundings may disagree
	for i, v := range x {
		t.x[a+i] += v / top * amp
	}
}

// knock strikes a thing: a burst of noise, strike seconds long, sets its modes ringing.
func (t *take) knock(at, amp, strike float64, modes ...mode) {
	long := 0.0
	for _, m := range modes {
		long = max(long, m.decay*6)
	}
	hit := make([]float64, int((strike*5)*Rate)+1)
	for i := range hit {
		hit[i] = (t.rand.Float64()*2 - 1) * math.Exp(-float64(i)/Rate/strike)
	}
	out := make([]float64, int((long+strike*5)*Rate))
	for _, m := range modes {
		w := 2 * math.Pi * m.hz / Rate
		r := math.Exp(-1 / (m.decay * Rate))
		one := make([]float64, len(out))
		var y1, y2, top float64
		for i := range one {
			in := 0.0
			if i < len(hit) {
				in = hit[i]
			}
			y := 2*r*math.Cos(w)*y1 - r*r*y2 + in
			one[i], y2, y1 = y, y1, y
			top = max(top, math.Abs(y))
		}
		for i, v := range one {
			out[i] += v / (top + 1e-9) * m.level
		}
	}
	t.add(at, amp, out)
}

// rumble is the low roll of a big place: noise with everything above cut taken away.
func (t *take) rumble(at, amp, cut, attack, decay float64) {
	out := make([]float64, int((attack+decay*5)*Rate))
	k := 1 - math.Exp(-2*math.Pi*cut/Rate)
	var one, two, rest float64
	for i := range out {
		s := float64(i) / Rate
		one += k * (t.rand.Float64()*2 - 1 - one)
		two += k * (one - two)
		rest += .0025 * (two - rest) // what is too low to be heard only moves the speaker
		out[i] = (two - rest) * min(1, s/attack) * math.Exp(-max(0, s-attack)/decay)
	}
	t.add(at, amp, out)
}

// rustle is paper or cloth: many tiny scratches, thick at first and then fewer.
func (t *take) rustle(at, long, from, to, amp float64) {
	for s := 0.0; s < long; s += .0015 + t.rand.Float64()*.0075 {
		p := s / long
		pitch := from * math.Pow(to/from, p) * (.6 + t.rand.Float64()*.9)
		level := amp * (.15 + .85*math.Pow(t.rand.Float64(), 2)) * min(1, p*9) * (1 - p)
		t.hiss(at+s, pitch, pitch, 1.6, level, .0004, .0015+t.rand.Float64()*.004)
	}
}

// Things that are struck more than once.
var (
	wood = []mode{{92, .050, 1}, {187, .034, .75}, {313, .022, .45}, {571, .012, .22}, {1130, .006, .10}}
	key  = []mode{{236, .012, .7}, {1370, .008, .8}, {2930, .007, .6}, {5210, .004, .45}}
)

// phrase is a few notes of the menus one after the other, gap apart, each one dying a little slower than the one before.
// It is the voice of Select and Back, for what deserves more than a click.
func (t *take) phrase(at, gap, decay float64, notes ...float64) {
	for i, hz := range notes {
		t.pluck(at+float64(i)*gap, hz, .72, decay*(1+.22*float64(i)))
	}
}

// flutter is the grain the notices of the game have: the same scratch again and again, fading.
func (t *take) flutter(at, gap float64, n int, hz, q, amp float64) {
	for i := range n {
		t.hiss(at+float64(i)*gap, hz, hz, q, amp*(1-float64(i)/float64(n)), .001, .006)
	}
}

// room puts the sound inside a place: echoes close together that lose their brightness as they go.
func (t *take) room(wet, size float64) {
	dry := len(t.x)
	t.span(0, float64(dry)/Rate+size*4)
	out := make([]float64, len(t.x))
	for _, d := range []float64{.0297, .0371, .0411, .0437} {
		n := int(d * Rate)
		buf, last := make([]float64, n), 0.0
		back := math.Pow(.001, d/(size*4))
		for i := range t.x {
			v := buf[i%n]
			last += .45 * (v - last)
			buf[i%n] = t.x[i] + last*back
			out[i] += v / 4
		}
	}
	for i := range t.x {
		t.x[i] += wet * out[i]
	}
}

var makers = [count]struct {
	peak float64 // how loud, of all there is
	make func(*take)
}{
	Move: {.20, func(t *take) {
		t.click(0, 1, 1)
		t.click(.0165, .26, 1.07)
		t.tone(0, 214, .15, .015) // the wooden knock under the click
		t.tone(0, 2560, .06, .020)
		t.tone(0, 3240, .045, .017)
	}},
	Turn: {.19, func(t *take) {
		t.hiss(0, 9000, 8600, 9, 1.6, .0003, .008)
		t.tone(0, 8720, .34, .011)
		t.tone(0, 8910, .26, .010)
		t.tone(0, 1240, .22, .004)
		t.click(.022, .22, .92)
	}},
	Select: {.46, func(t *take) {
		t.click(0, .30, 1)
		for i, hz := range []float64{262, 392, 523, 784} {
			t.pluck(float64(i)*.050, hz, .8-.07*float64(i), .028+.008*float64(i))
		}
		t.hiss(0, 700, 2600, 1, .10, .03, .05)
		t.room(.22, .06)
	}},
	Back: {.34, func(t *take) {
		t.click(0, .24, .82)
		for i, hz := range []float64{698, 466, 311} {
			t.pluck(float64(i)*.052, hz, .75-.06*float64(i), .026+.007*float64(i))
		}
		t.room(.18, .05)
	}},
	Tab: {.40, func(t *take) {
		t.rustle(0, .085, 900, 2600, .34) // taken out
		t.hiss(0, 500, 1500, .9, .75, .045, .022)
		t.hiss(.012, 2600, 4200, 1.2, .24, .035, .018)
		t.knock(.105, .85, .0016, mode{118, .030, 1}, mode{236, .020, .8}, mode{421, .012, .4}, mode{1690, .005, .16})
		t.hiss(.105, 900, 280, .8, .55, .001, .030) // and put in place
		t.rustle(.11, .075, 2400, 800, .28)
		t.knock(.152, .26, .0008, key...)
		t.room(.14, .05)
	}},
	Popup: {.42, func(t *take) {
		t.knock(0, .50, .0006, mode{2380, .006, 1}, mode{3910, .004, .7}, mode{640, .008, .5})
		t.rustle(.008, .34, 4600, 1500, 1.9) // a page of the map
		t.rustle(.03, .22, 1800, 800, 1.2)
		t.hiss(.01, 1500, 3100, .8, .55, .07, .060)
		t.knock(.035, .34, .004, mode{104, .070, 1}, mode{171, .045, .6})
		t.rumble(.02, .20, 260, .02, .14)
		t.room(.24, .11)
	}},
	Error: {.42, func(t *take) {
		for _, at := range []float64{0, .115} {
			t.click(at, .35, .55)
			t.pluck(at, 147, .8, .055)
			t.pluck(at, 156, .6, .055) // beating against the first: something is wrong
		}
		t.room(.15, .06)
	}},
	Type: {.11, func(t *take) {
		t.hiss(0, 4300, 3600, 1.4, 1, .0002, .0022)
		t.tone(0, 940, .35, .0045)
	}},
	Copy: {.44, func(t *take) {
		for i, at := range []float64{0, .085} { // two keys of the typewriter
			t.knock(at, .34, .0009, mode{236, .007, .7}, mode{1370, .0028, .8}, mode{2930, .0022, .6}, mode{5210, .0016, .45})
			t.hiss(at, 5200, 4000, .8, .30, .0002, .003)
			t.knock(at+.019, .80-.08*float64(i), .0022, mode{158, .016, .9}, mode{820 + 90*float64(i), .0042, .6}, mode{2160, .0030, .7}, mode{3970, .0020, .5})
			t.hiss(at+.019, 3300, 1500, .7, .85, .0002, .007)
		}
		t.room(.16, .06)
	}},
	Start: {.54, func(t *take) {
		t.click(0, .30, 1)
		t.phrase(0, .058, .040, 262, 330, 392, 523)
		t.thud(.26, 66, .75, .12)
		t.pluck(.26, 659, .70, .20)
		t.pluck(.26, 523, .45, .22)
		t.pluck(.26, 262, .45, .24)
		t.room(.28, .12)
	}},
	Request: {.60, func(t *take) {
		for i, at := range []float64{0, .21, .395} { // somebody at the door
			force := []float64{.80, .92, 1}[i]
			t.knock(at, force, .0024, wood...)
			t.knock(at, force*.28, .0006, mode{760, .010, 1}, mode{1490, .006, .6})
			t.rumble(at, force*.22, 280, .002, .06)
		}
		t.room(.34, .13)
	}},
	Joined: {.40, func(t *take) {
		t.rumble(0, .35, 130, .004, .09)
		t.hiss(0, 900, 3600, 1.2, .45, .07, .045) // somebody comes up
		t.knock(.075, .70, .0006, mode{640, .012, .5}, mode{2140, .030, 1}, mode{3310, .022, .7}, mode{5870, .050, .35})
		t.knock(.165, .90, .0006, mode{860, .014, .5}, mode{2860, .045, 1}, mode{4420, .030, .6}, mode{9350, .070, .25})
		t.flutter(.19, .029, 7, 5600, 4, .26)
		t.room(.22, .09)
	}},
	Left: {.38, func(t *take) {
		t.hiss(0, 3400, 600, 1.2, .50, .015, .070) // and goes away
		t.knock(.01, .50, .0006, mode{860, .012, .5}, mode{2860, .026, 1}, mode{4420, .018, .5})
		t.knock(.145, .95, .0014, mode{104, .060, .8}, mode{470, .050, 1}, mode{1290, .030, .6}, mode{2140, .018, .3})
		t.flutter(.17, .034, 5, 1700, 3, .18)
		t.rumble(.145, .45, 170, .004, .12)
		t.room(.24, .10)
	}},
	Refused: {.46, func(t *take) {
		for i, at := range []float64{0, .095} { // shut in the face, twice
			low := 1 - .07*float64(i)
			t.knock(at, 1-.12*float64(i), .0009, mode{170 * low, .045, .9}, mode{1030 * low, .034, .7}, mode{4150 * low, .030, .8}, mode{4900 * low, .022, .6})
		}
		t.hiss(.095, 1200, 700, 5, .55, .002, .11)
		t.flutter(.13, .031, 8, 3900, 4, .20)
		t.rumble(0, .75, 110, .008, .20)
		t.room(.24, .11)
	}},
	Online: {.46, func(t *take) {
		t.click(0, .30, 1)
		t.phrase(0, .068, .050, 294, 440)
		t.pluck(.136, 587, .72, .16)
		t.pluck(.136, 294, .28, .18)
		t.room(.26, .10)
	}},
	Offline: {.40, func(t *take) {
		t.click(0, .24, .82)
		t.phrase(0, .072, .048, 587, 440)
		t.pluck(.144, 294, .78, .14)
		t.thud(.144, 74, .35, .08)
		t.room(.22, .09)
	}},
	Found: {.30, func(t *take) {
		t.click(0, .22, 1.1)
		t.pluck(0, 659, .70, .045)
		t.pluck(.085, 880, .62, .12)
		t.room(.30, .11)
	}},
	Unlock: {.50, func(t *take) {
		t.click(0, .30, 1)
		t.phrase(0, .062, .042, 330, 415, 494, 659)
		t.pluck(.248, 831, .70, .26)
		t.pluck(.248, 659, .42, .28)
		t.pluck(.248, 330, .34, .30)
		t.thud(.248, 82, .30, .10)
		t.room(.32, .15)
	}},
	PadOn: {.36, func(t *take) {
		t.click(0, .5, .9)
		t.glide(.02, 349, 351, .55, .09, .14)
		t.glide(.09, 523, 527, .45, .11, .18)
		t.glide(.09, 1047, 1054, .10, .14, .14)
		t.room(.40, .18)
	}},
	PadOff: {.34, func(t *take) {
		t.click(0, .5, .9) // the way it came, backwards
		t.glide(.02, 527, 523, .45, .09, .14)
		t.glide(.02, 1054, 1047, .10, .10, .10)
		t.glide(.09, 351, 349, .55, .11, .18)
		t.room(.40, .18)
	}},
	Intro: {.46, func(t *take) {
		t.thud(0, 82, .50, .13)
		t.phrase(.02, .105, .085, 196, 294, 392, 494)
		t.pluck(.45, 587, .60, .24) // home: the chord stays a moment
		t.pluck(.45, 392, .34, .26)
		t.pluck(.45, 196, .30, .28)
		t.room(.30, .14)
	}},
	Message: {.24, func(t *take) { // over the game and many times: a letter slipped under the door
		t.hiss(0, 2100, 3300, 1.3, .30, .016, .014)
		t.click(.026, .34, .86)
		t.pluck(.026, 587, .52, .030)
		t.pluck(.026, 880, .15, .024)
		t.room(.16, .05)
	}},
	Ready: {.34, func(t *take) { // the bolt of a gun: back, and home
		t.hiss(0, 1500, 2600, 1.4, .40, .012, .016)
		t.knock(.012, .62, .0007, mode{470, .010, .5}, mode{1720, .014, 1}, mode{3350, .010, .6})
		t.hiss(.075, 2700, 1500, 1.4, .34, .014, .016)
		t.knock(.112, .95, .0008, mode{236, .020, .7}, mode{980, .016, .8}, mode{2140, .012, .7}, mode{4420, .007, .35})
		t.room(.20, .07)
	}},
	Call: {.58, func(t *take) { // it has to be heard over a fight: two blows on a big door, and the bell
		for i, at := range []float64{0, .24} {
			t.thud(at, 70, .62+.18*float64(i), .13)
			t.knock(at, .42, .002, wood...)
		}
		t.phrase(.24, .075, .085, 294, 440, 587)
		t.bell(.465, 880, .58, .30)
		t.bell(.465, 587, .34, .34)
		t.pluck(.465, 294, .34, .28)
		t.rumble(.24, .30, 170, .01, .22)
		t.room(.32, .15)
	}},
	Vote: {.36, func(t *take) { // a question: it goes up and stays there
		t.rustle(0, .11, 3800, 1900, .60)
		t.click(.05, .24, 1)
		t.pluck(.05, 392, .62, .050)
		t.pluck(.135, 587, .66, .060)
		t.pluck(.235, 740, .60, .15)
		t.room(.26, .10)
	}},
}

// Render makes one sound. The same one comes out every time.
func Render(id ID) []int16 {
	m := makers[id]
	t := &take{rand: rand.New(rand.NewPCG(uint64(id)+7, 1998))}
	m.make(t)
	top := 1e-9
	for _, v := range t.x {
		top = max(top, math.Abs(v))
	}
	end := len(t.x) // without the silence at the end
	for end > 1 && math.Abs(t.x[end-1]) < top/150 {
		end--
	}
	out := make([]int16, end)
	fade := min(end, Rate/200)
	for i := range out {
		v := t.x[i] / top * m.peak * math.MaxInt16
		if left := end - i; left < fade { // no snap when it ends
			v *= float64(left) / float64(fade)
		}
		out[i] = int16(v)
	}
	return out
}

// weights puts the sounds in order, from the least to the most important: of what happens at once, only one is heard.
var weights = []ID{Move, Type, Message, Turn, PadOff, PadOn, Found, Select, Back, Tab, Copy, Popup, Ready, Vote,
	Left, Offline, Online, Joined, Unlock, Request, Refused, Error, Call, Start, Intro}

// Weight is how much a sound matters next to the others.
func Weight(id ID) int { return slices.Index(weights, id) }
