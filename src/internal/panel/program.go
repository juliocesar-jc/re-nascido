package panel

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"renascido/internal/achievements"
	"renascido/internal/door"
	"renascido/internal/setup"
	"renascido/internal/tracker"
	"renascido/internal/update"
)

// Getting the PC ready, updating and removing: what used to be two other programs.

var errGameOpen = errors.New("Feche o jogo antes")

// needSteamClosed is the answer when Steam has to close for a moment, which only the player may decide.
var needSteamClosed = map[string]any{"closesteam": true}

// prepare is the first page: it keeps the choices, puts our look in the game and takes away what earlier versions
// left in Steam's options.
func (p *Panel) prepare(s Settings, look, mayCloseSteam bool) (map[string]any, error) {
	src := p.source()
	game, err := src.Dir()
	if err != nil {
		return nil, err
	}
	old := !src.External && setup.OldOption()
	if old && setup.SteamOpen() && !mayCloseSteam {
		return needSteamClosed, nil
	}
	done := "Tudo pronto."
	if err := p.visual(game, look); errors.Is(err, setup.ErrOtherMod) {
		done += " O visual do RE:NASCIDO ficou de fora, porque já existe outro mod no lugar dele." // the game plays the same
	} else if errors.Is(err, setup.ErrNoLook) {
		done += " O visual do RE:NASCIDO ficou de fora, porque os arquivos deste jogo não são os que o programa conhece."
	} else if err != nil {
		return nil, err
	}
	if old {
		if setup.SteamOpen() {
			reopen, err := setup.CloseSteam()
			if err != nil {
				return nil, err
			}
			defer reopen()
		}
		if err := setup.DropOldOption(); err != nil {
			return nil, err
		}
	}
	s.Source = setup.SourceSteam
	if src.External {
		s.Source, s.GameExe = setup.SourceExternal, src.Exe
	}
	s.Prepared = true
	if err := p.apply(s); err != nil {
		return nil, err
	}
	setup.ForgetInstaller()
	return map[string]any{"msg": done}, nil
}

// dropLeftover takes an earlier version's address out of Steam's options when the launcher opens, for whoever has
// already answered the first page (ours). Steam writes that file when it closes, so while it is open nothing is done:
// "Testar tudo" tells the player to close it and open the launcher again.
func dropLeftover(ours bool, steamOpen func() bool, drop func() error) error {
	if !ours || steamOpen() {
		return nil
	}
	return drop()
}

// visual puts our look in the game or takes it out.
func (p *Panel) visual(game string, on bool) error {
	if on == setup.HasVisual(game) && !on {
		return nil
	}
	if tracker.GameRunning() {
		return errGameOpen
	}
	if on {
		return setup.AddVisual(game)
	}
	return setup.RemoveVisual(game)
}

// lookForUpdate asks GitHub for a newer version and remembers it.
func (p *Panel) lookForUpdate() error {
	r, err := update.Latest(context.Background(), update.Version)
	if errors.Is(err, update.ErrNotPublic) {
		return errors.New("A página do projeto ainda não está aberta ao público, então não há versão para comparar")
	}
	if err != nil {
		return errors.New("Não consegui consultar a página do projeto. Veja a sua internet e tente de novo")
	}
	p.mu.Lock()
	p.newer = r
	p.mu.Unlock()
	return nil
}

func (p *Panel) newerVersion() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.newer == nil {
		return ""
	}
	return update.Shown(p.newer.Version)
}

// update downloads the new version and opens it. It takes this one's place as soon as this one closes, which the
// launcher does when this returns without an error.
func (p *Panel) update() error {
	p.mu.Lock()
	r := p.newer
	p.mu.Unlock()
	if r == nil {
		return errors.New("Não há versão nova")
	}
	if tracker.GameRunning() {
		return errGameOpen
	}
	dir := p.path("atualizacao")
	os.MkdirAll(dir, 0o755)
	file := filepath.Join(dir, update.Asset)
	if err := r.Download(context.Background(), file); err != nil {
		return errors.New("A nova versão não foi baixada. Nada mudou neste PC. Tente de novo mais tarde")
	}
	p.close()
	if err := setup.Open(file); err != nil {
		return errors.New("O Windows não deixou abrir a nova versão. A de antes continua aqui")
	}
	return nil
}

// close ends everything this PC shows to the network.
func (p *Panel) close() {
	p.leave()
	p.setOnline("")
	p.stop()
}

// remove takes RE:NASCIDO out of the PC. The part that asks for permission comes first: without it nothing changes.
// The program's own folder is emptied after it closes (see cmd/re-nascido).
func (p *Panel) remove() error {
	if tracker.GameRunning() {
		return errGameOpen
	}
	if !setup.Installed(p.Root) {
		return errors.New("Esta cópia não foi instalada. Para remover, apague a pasta dela")
	}
	p.close()
	if needsFirewallClear(firewallRules(), wideRules(p.Exe)) {
		if clearFirewall(p.Exe) != nil {
			return errors.New("O Windows não recebeu a sua permissão, então nada foi removido")
		}
		for i := 0; i < 60 && (firewallRules() != 0 || wideRules(p.Exe) != 0); i++ {
			time.Sleep(500 * time.Millisecond)
		}
		if firewallRules() != 0 || wideRules(p.Exe) != 0 {
			return errors.New("Não consegui confirmar a remoção das regras do firewall; tente de novo")
		}
	}
	dirs := []string{}
	if d, err := setup.GameDir(); err == nil {
		dirs = append(dirs, d)
	}
	if exe := p.load().GameExe; exe != "" {
		dirs = append(dirs, filepath.Dir(exe))
	}
	for _, d := range dirs {
		if _, err := setup.UninstallBlocker(d); err != nil {
			return err
		}
		if err := setup.RemoveAdded(d); err != nil {
			return err
		}
		achievements.Undescribe(filepath.Join(d, "steam_settings"))
		setup.UnquietEmulator(filepath.Join(d, "steam_settings"))
	}
	p.mu.Lock()
	p.removed = true
	p.mu.Unlock()
	return nil
}

// Removed tells whether the player took the program out: what is left goes when it closes.
func (p *Panel) Removed() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.removed
}

func (p *Panel) networks() []door.Network {
	all := door.Networks()
	if all == nil {
		all = []door.Network{}
	}
	return all
}
