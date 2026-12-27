package panel

import (
	"image"
	"image/color"
	"time"

	"reverse-offline/internal/achievements"
	"reverse-offline/internal/art"
	"reverse-offline/internal/overlay"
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

// watchWon looks at the list while the game is open. The first look only learns what is already there.
func (p *Panel) watchWon() {
	var before []achievements.State
	for ; ; time.Sleep(wonEach) {
		src := p.source()
		dir, err := src.Dir()
		if err != nil || !src.External || !tracker.GameRunning() {
			before = nil
			continue
		}
		now, err := p.wonOutside(dir).List()
		if err != nil {
			continue // being written right now
		}
		if before != nil {
			for _, s := range achievements.New(before, now) {
				p.wonKept().Add(p.wonOutside(dir))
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
