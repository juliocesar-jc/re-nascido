package panel

import (
	"time"

	"reverse-offline/internal/achievements"
	"reverse-offline/internal/setup"
	"reverse-offline/internal/tracker"
)

// The achievements page: with the game from Steam it shows and changes the player's own profile; with a chosen folder,
// the list that copy of the game keeps on this PC.

// wonOutside is the list for a chosen folder.
func (p *Panel) wonOutside(dir string) achievements.Local {
	if _, file := setup.Emulator(dir); file != "" {
		return achievements.Local{Path: file}
	}
	return p.wonKept() // a game that keeps none: only the launcher knows
}

// describe lets the emulator of a chosen folder keep what is won in a match.
func (p *Panel) describe() {
	p.files.Lock()
	defer p.files.Unlock()
	p.describeLocked()
}

func (p *Panel) describeLocked() {
	src := p.source()
	if dir, err := src.Dir(); err == nil && src.External {
		if settings, _ := setup.Emulator(dir); settings != "" {
			achievements.Describe(settings, p.Language())
			setup.QuietEmulator(settings)
		}
		if !tracker.GameRunning() {
			_ = p.syncWonLocked(dir)
		}
	}
}

// achievements changes the ones in want, if any, and returns them all.
func (p *Panel) achievements(want map[string]bool) ([]achievements.State, error) {
	p.files.Lock()
	defer p.files.Unlock()
	src := p.source()
	dir, err := src.Dir()
	if err != nil {
		return nil, err
	}
	if len(want) > 0 && tracker.GameRunning() { // it would write its own list over this one
		return nil, errGameOpen
	}
	if !src.External {
		steam := achievements.Steam{Exe: p.Exe, Dir: dir}
		if len(want) > 0 {
			return steam.Set(want)
		}
		return steam.List()
	}
	won := p.wonOutside(dir)
	if len(want) > 0 {
		p.describeLocked()
		now := time.Now()
		if err := won.Set(want, now); err != nil {
			return nil, err
		}
		if err := p.wonKept().Set(want, now); err != nil { // or what was locked here would come back
			return nil, err
		}
		if err := p.setGameWon(want); err != nil { // the game's own record follows the launcher
			return nil, err
		}
	} else {
		_ = p.syncWonLocked(dir)
	}
	return p.mergedWon(dir)
}

// giveLevel10 gives the achievement for level 10 of the battle pass. The game only does it when the level goes up in a
// match, so an account that was put at the last level would never get it. It returns what to tell the player.
func (p *Panel) giveLevel10() string {
	if _, err := p.achievements(map[string]bool{achievements.Level10: true}); err != nil {
		return " A conquista do nível 10 do Passe não saiu agora: " + err.Error() + ". Tente em Opções, Conquistas."
	}
	return " A conquista do nível 10 do Passe também foi liberada."
}
