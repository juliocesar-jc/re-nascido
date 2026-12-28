package panel

import (
	"image"
	"image/color"
	"strconv"
	"time"

	"reverse-offline/internal/achievements"
	"reverse-offline/internal/art"
	"reverse-offline/internal/overlay"
	"reverse-offline/internal/save"
	"reverse-offline/internal/tracker"
)

// What is won in a match with a game from a chosen folder: the launcher sees it at once, tells about it over the game
// and keeps its own copy. With the game from Steam, Steam does all of this.

const wonEach = time.Second

// wonKept is the launcher's copy of what was won outside Steam. It survives the game's folder being changed or its own
// list being erased.
func (p *Panel) wonKept() achievements.Local {
	return achievements.Local{Path: p.path("config/conquistas.json")}
}

// restoreWon gives back to the game's list what only the launcher still has, and the other way around.
func (p *Panel) restoreWon(dir string) error {
	game, kept := p.wonOutside(dir), p.wonKept()
	if game == kept {
		return nil
	}
	if err := game.Add(kept); err != nil {
		return err
	}
	return kept.Add(game)
}

// gameWon reads the achievements the game itself says it cleared, from its own save. That list is what the game
// updates as the player plays, whether or not Steam (or the emulator) is there to hear about it.
func (p *Panel) gameWon() ([]bool, bool) {
	m, err := p.mine()
	if err != nil {
		return nil, false
	}
	s, _, err := save.Read(m.path, m.account)
	if err != nil {
		return nil, false // the game may be writing it right now
	}
	bits, err := s.Cleared()
	if err != nil || len(bits) != achievements.Count {
		return nil, false
	}
	return bits, true
}

// setGameWon records in the game's own save what was changed in the launcher, so both sides keep telling the same
// story: what is unlocked in the launcher is cleared for the game, and what is locked in the launcher is locked for
// the game too. It does nothing when there is no save to change.
func (p *Panel) setGameWon(want map[string]bool) error {
	m, err := p.mine()
	if err != nil {
		return nil
	}
	s, _, err := save.Read(m.path, m.account)
	if err != nil {
		return nil // the save is not readable right now; the lists on this PC already have the change
	}
	ids := map[int]bool{}
	for id, on := range want {
		if !achievements.Known(id) {
			continue
		}
		n, _ := strconv.Atoi(id)
		ids[n] = on
	}
	changed, err := s.SetCleared(ids)
	if err != nil || !changed {
		return nil // this save has no achievement record, or already says so
	}
	if tracker.GameRunning() {
		return nil // the game started meanwhile: its save belongs to it
	}
	return save.Write(m.path, s.Encode())
}

// mergedWon is the list as the player knows it: what the game's save says, what the emulator file says and what the
// launcher kept, together. Nothing is taken away by one side when another already has it.
func (p *Panel) mergedWon(dir string) ([]achievements.State, error) {
	game, err := p.wonOutside(dir).List()
	if err != nil {
		return nil, err
	}
	kept, err := p.wonKept().List()
	if err != nil {
		return nil, err
	}
	bits, _ := p.gameWon()
	for i := range game {
		for _, other := range []bool{kept[i].Earned, i < len(bits) && bits[i]} {
			if other && !game[i].Earned {
				game[i].Earned = true
			}
		}
		if game[i].When == 0 && kept[i].Earned && kept[i].When > 0 {
			game[i].When = kept[i].When
		}
	}
	return game, nil
}

// syncWon brings together what was cleared in the game's save, in the emulator's list and in the launcher's copy.
// While the game is open only the emulator's list and the launcher's copy are written; the save belongs to the game.
func (p *Panel) syncWon(dir string) error {
	p.files.Lock()
	defer p.files.Unlock()
	return p.syncWonLocked(dir)
}

func (p *Panel) syncWonLocked(dir string) error {
	if err := p.restoreWon(dir); err != nil {
		return err
	}
	bits, ok := p.gameWon()
	if !ok {
		return nil
	}
	game, kept := p.wonOutside(dir), p.wonKept()
	gl, err := game.List()
	if err != nil {
		return err
	}
	kl, err := kept.List()
	if err != nil {
		return err
	}
	now := time.Now()
	addGame, addKept := map[string]bool{}, map[string]bool{}
	for i := range achievements.Count {
		if i >= len(bits) || !bits[i] {
			continue
		}
		id := strconv.Itoa(i + 1)
		if !gl[i].Earned {
			addGame[id] = true
		}
		if !kl[i].Earned {
			addKept[id] = true
		}
	}
	if len(addGame) > 0 {
		if err := game.Set(addGame, now); err != nil {
			return err
		}
	}
	if len(addKept) > 0 {
		if err := kept.Set(addKept, now); err != nil {
			return err
		}
	}
	if !tracker.GameRunning() { // the save is only touched with the game closed
		want := map[string]bool{}
		for i := range achievements.Count {
			earned := i < len(gl) && gl[i].Earned || i < len(kl) && kl[i].Earned || i < len(bits) && bits[i]
			if earned && (i >= len(bits) || !bits[i]) {
				want[strconv.Itoa(i+1)] = true
			}
		}
		if len(want) > 0 {
			if err := p.setGameWon(want); err != nil {
				return err
			}
		}
	}
	return nil
}

// watchWon looks at the game's own list and its save while the game is open, brings the emulator's list up to date
// and tells about what was just won. The first look only learns what is already there.
func (p *Panel) watchWon() {
	var before []achievements.State
	for ; ; time.Sleep(wonEach) {
		src := p.source()
		dir, err := src.Dir()
		if err != nil || !src.External || !tracker.GameRunning() {
			if before != nil && err == nil && src.External { // last look after the game closed and wrote its save
				_ = p.syncWon(dir)
			}
			before = nil
			continue
		}
		var now []achievements.State
		if err := func() error {
			p.files.Lock()
			defer p.files.Unlock()
			if err := p.syncWonLocked(dir); err != nil {
				return err
			}
			var err error
			now, err = p.wonOutside(dir).List()
			return err
		}(); err != nil {
			continue
		}
		if before != nil {
			for _, s := range achievements.New(before, now) {
				if !p.load().WonQuiet {
					p.over.ShowWon(p.wonNotice(dir, s.ID, now))
				}
			}
		}
		before = now
	}
}

// wonNotice is what the notice over the game says about one of the list.
func (p *Panel) wonNotice(dir, id string, list []achievements.State) overlay.Won {
	lang := p.Language()
	t := achievements.Name(id, lang)
	w := overlay.Won{Lang: lang, Title: t.Title, About: t.About, Of: len(list)}
	for _, s := range list {
		if s.Earned {
			w.N++
		}
	}
	if b, err := art.Scene(dir, achievements.Picture(id), 1); err == nil {
		w.Pic = square(b)
	}
	return w
}

// showWonSample shows one of the player's own, or the first, as it looks when it is won. It changes nothing.
func (p *Panel) showWonSample() bool {
	src := p.source()
	dir, err := src.Dir()
	if err != nil {
		return false
	}
	list, _ := p.wonOutside(dir).List()
	id := "1"
	for _, s := range list {
		if s.Earned {
			id = s.ID
		}
	}
	return p.over.ShowWon(p.wonNotice(dir, id, list))
}

// square is the middle of a picture, at a size good for the notice.
func square(b *art.Bitmap) image.Image {
	for min(b.W, b.H) >= 512 {
		b = b.Half()
	}
	n := min(b.W, b.H)
	x0, y0 := (b.W-n)/2, (b.H-n)/2
	out := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			i := ((y+y0)*b.W + x + x0) * 4
			out.SetRGBA(x, y, color.RGBA{b.Pix[i], b.Pix[i+1], b.Pix[i+2], 255})
		}
	}
	return out
}
