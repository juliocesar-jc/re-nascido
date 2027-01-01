package canvas

// What the rows of settings hold and the names of the keys: no Windows here, so that what uses them can be tested.

// Rect is in the units of the canvas.
type Rect struct{ L, T, R, B float32 }

func Box(x, y, w, h float64) Rect {
	return Rect{float32(x), float32(y), float32(x + w), float32(y + h)}
}

func (r Rect) Has(x, y float64) bool {
	return float32(x) >= r.L && float32(x) < r.R && float32(y) >= r.T && float32(y) < r.B
}

func (r Rect) Grow(d float32) Rect { return Rect{r.L - d, r.T - d, r.R + d, r.B + d} }

// The keys, whatever they come from.
const (
	KeyUp = iota + 1
	KeyDown
	KeyLeft
	KeyRight
	KeyOK
	KeyBack
	KeyPrev
	KeyNext
	KeyExtra
	KeyCopy
	KeyStar // marks a favourite
	KeyChat
	KeyReload
)

// Kind is what a row is for.
type Kind int

const (
	Section Kind = iota
	Choice       // one of values, ‹ ›
	Slider       // the same, along a line
	Write        // something to write
	Button
	Ask  // someone to let in or not
	Note // nothing to do, only something to know
	Fact // the same, with Text at the other side
)

// The measures of the options of the game, for a window of 1280 x 720.
const (
	RowHeight     = 45.33
	SectionHeight = 26.7
)

// Row is one line of a list of settings.
type Row struct {
	Kind    Kind
	Label   string
	Text    string   // of a Button or a Write
	Empty   string   // instead of the text of a Write that has none
	Values  []string // of a Choice, a Slider or an Ask
	At      int      // the value in use, or the answer that is chosen
	On      bool     // the player is on this row
	Off     bool     // it cannot be used now
	Wait    bool     // a Note that is waiting for something
	Sub     bool     // belongs to the row above
	Writing bool     // Text is being written now
	Caret   bool     // and the cursor shows
	Rest    string   // what is after the cursor
}

// What is found at a Spot.
const (
	SpotStep    = iota // an arrow; N is -1 or 1
	SpotAnswer         // the answer N of an Ask
	SpotTrack          // the line of a Slider, from A to B
	SpotLetters        // what is being written
)

// Spot is a place of a row that answers to the mouse by itself.
type Spot struct {
	R    Rect
	What int
	N    int
	A, B float64
}

// KeyName is what is written on the key: of the keyboard, or of the controller when it is being used.
func KeyName(key int, pad bool, ps int) string {
	n := map[int][3]string{KeyOK: {"Enter", "A", "✕"}, KeyBack: {"Esc", "B", "○"}, KeyPrev: {"Q", "LB", "L1"}, KeyNext: {"E", "RB", "R1"},
		KeyExtra: {"R", "X", "□"}, KeyCopy: {"C", "Y", "△"}, KeyStar: {"F", "Y", "△"}, KeyChat: {"Tab", "View", "Share"}, KeyReload: {"F5", "Menu", "Options"}}[key]
	if pad && ps != 0 && n[2] != "" {
		return n[2]
	}
	if pad && n[1] != "" {
		return n[1]
	}
	return n[0]
}

// Prompt is a key that works now and what it does.
type Prompt struct {
	Key  int
	Text string
}
