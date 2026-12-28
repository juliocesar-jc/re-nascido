package panel

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"reverse-offline/internal/save"
	"reverse-offline/internal/setup"
	"reverse-offline/internal/tracker"
)

// "Conta no máximo": RP, battle pass level and every item, in the player's own save: the ones the shop sold for RP, the
// free and premium ones of every season's battle pass, and the ones of the packs that were sold on Steam. Optional
// and off by default. The save as it was is kept in conta-guardada/<owner>/original.bin; while that file exists, the option is on.

var saveFile = setup.SaveFile // the one Steam keeps; replaced by the tests

// mine is where the player's save is, for the source in use.
type mine struct {
	path    string
	account uint32
	owner   string // its folder in conta-guardada
}

func (p *Panel) mine() (m mine, err error) {
	src := p.source()
	if !src.External {
		m.path, m.account, err = saveFile()
		if err == nil {
			m.owner = strconv.FormatUint(uint64(m.account), 10)
			return m, nil
		}
		// Steam may not know the account with the current save missing: the kept original still names it.
		if owner, account, ok := p.keptSteamOwner(); ok {
			m.path, m.account, m.owner = setup.SteamSavePath(account), account, owner
			return m, nil
		}
		return m, err
	}
	dir, err := src.Dir()
	if err != nil {
		return m, err
	}
	if m.path, err = setup.ExternalSave(dir); err != nil {
		return m, err
	}
	raw, readErr := os.ReadFile(m.path)
	if readErr == nil {
		if s, derr := save.Decode(raw); derr == nil {
			m.account = s.Account
			m.owner = p.externalOwner(m.path, m.account)
			return m, nil
		} else {
			readErr = derr
		}
	}
	// The current save may have been erased or corrupted by the game: an original kept for this exact path still
	// lets the option show as on and lets maxOff restore it.
	if owner, account, ok := p.keptExternalOwner(m.path); ok {
		m.owner, m.account = owner, account
		return m, nil
	}
	return m, readErr
}

func (p *Panel) externalOwner(path string, account uint32) string {
	// Two game folders may have the same account number: each keeps its own progress.
	h := fnv.New32a()
	h.Write([]byte(strings.ToLower(path)))
	return fmt.Sprintf("externo-%d-%08x", account, h.Sum32())
}

type keptMeta struct {
	Path    string `json:"path"`
	Account uint32 `json:"account"`
}

func (p *Panel) keptExternalOwner(path string) (string, uint32, bool) {
	root := p.path("conta-guardada")
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", 0, false
	}
	want := strings.ToLower(filepath.Clean(path))
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "externo-") {
			continue
		}
		owner := e.Name()
		dir := filepath.Join(root, owner)
		if _, err := os.Stat(filepath.Join(dir, "original.bin")); err != nil {
			continue
		}
		var md keptMeta
		if b, err := os.ReadFile(filepath.Join(dir, "meta.json")); err == nil && json.Unmarshal(b, &md) == nil {
			if strings.ToLower(filepath.Clean(md.Path)) == want && p.externalOwner(md.Path, md.Account) == owner {
				return owner, md.Account, true
			}
			continue
		}
		// Legacy backup without meta.json: the folder hash names the save path; the original names the account.
		if !strings.HasSuffix(owner, "-"+fmt.Sprintf("%08x", hashPath(path))) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, "original.bin"))
		if err != nil {
			continue
		}
		s, ok := save.Decode(raw)
		if ok == nil && p.externalOwner(path, s.Account) == owner {
			return owner, s.Account, true
		}
	}
	return "", 0, false
}

func hashPath(path string) uint32 {
	h := fnv.New32a()
	h.Write([]byte(strings.ToLower(path)))
	return h.Sum32()
}

func (p *Panel) keptSteamOwner() (string, uint32, bool) {
	entries, err := os.ReadDir(p.path("conta-guardada"))
	if err != nil {
		return "", 0, false
	}
	var found []string
	var account uint32
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), "externo-") {
			continue
		}
		n, err := strconv.ParseUint(e.Name(), 10, 32)
		if err != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(p.path("conta-guardada"), e.Name(), "original.bin")); err != nil {
			continue
		}
		found, account = append(found, e.Name()), uint32(n)
	}
	if len(found) == 1 {
		return found[0], account, true
	}
	return "", 0, false
}

func (p *Panel) kept(m mine, name string) string {
	return p.path(filepath.Join("conta-guardada", m.owner, name))
}

func (p *Panel) maxed() bool {
	m, err := p.mine()
	if err != nil {
		return false
	}
	_, err = os.Stat(p.kept(m, "original.bin"))
	return err == nil
}

// mySave finds and opens the player's save; the game must be closed, or it would write over the change.
func (p *Panel) mySave() (m mine, s *save.Save, raw []byte, err error) {
	if tracker.GameRunning() {
		return m, nil, nil, errors.New("feche o jogo primeiro")
	}
	if m, err = p.mine(); err == nil {
		s, raw, err = save.Read(m.path, m.account)
	}
	return
}

func (p *Panel) maxOn() (string, error) {
	p.files.Lock()
	msg, err := p.maxOnLocked()
	p.files.Unlock()
	if err != nil {
		return "", err
	}
	return msg + p.giveLevel10(), nil
}

func (p *Panel) maxOnLocked() (string, error) {
	m, s, raw, err := p.mySave()
	if err != nil {
		return "", err
	}
	orig := p.kept(m, "original.bin")
	if _, err := os.Stat(orig); errors.Is(err, os.ErrNotExist) { // never replace the progress already kept
		if err := save.Write(orig, raw); err != nil {
			return "", errors.New("não consegui guardar o seu progresso, então não mudei nada: " + err.Error())
		}
	} else if err != nil {
		return "", err
	}
	if b, err := json.Marshal(keptMeta{Path: m.path, Account: m.account}); err == nil {
		_ = os.WriteFile(p.kept(m, "meta.json"), b, 0o644)
	}
	s.Max()
	items := " Todos os itens foram liberados, também os do Passe Premium e dos pacotes que eram vendidos à parte."
	if s.Unlock() < 0 {
		items = " Os itens da loja não foram liberados, porque o save está em um formato que eu não conheço; compre com os pontos."
	}
	if err := save.Write(m.path, s.Encode()); err != nil {
		return "", err
	}
	return "Conta no máximo. O seu progresso de antes está guardado. No jogo, abra o Passe de Batalha para receber as recompensas." + items, nil
}

func (p *Panel) maxOff() (string, error) {
	p.files.Lock()
	defer p.files.Unlock()
	m, err := p.mine()
	if err != nil {
		return "", err
	}
	if tracker.GameRunning() {
		return "", errors.New("feche o jogo primeiro")
	}
	orig := p.kept(m, "original.bin")
	_, raw, err := save.Read(orig, m.account)
	if err != nil {
		return "", errors.New("não consegui ler o progresso guardado, então não mudei nada: " + err.Error())
	}
	now := time.Now().Format("2006-01-02_150405")
	if cur, err := os.ReadFile(m.path); err == nil {
		if err := save.Write(p.kept(m, "maximo_"+now+".bin"), cur); err != nil {
			return "", err
		}
	}
	if err := save.Write(m.path, raw); err != nil {
		return "", err
	}
	if err := os.Rename(orig, p.kept(m, "original_"+now+".bin")); err != nil {
		return "", err
	}
	return "Pronto, o seu progresso de antes voltou.", nil
}

// refill tops the points up before the game opens, while the option is on; it returns what to tell the player.
func (p *Panel) refill() string {
	p.files.Lock()
	defer p.files.Unlock()
	if !p.maxed() {
		return ""
	}
	m, s, _, err := p.mySave()
	if err == nil {
		s.Max()
		s.Unlock()
		err = save.Write(m.path, s.Encode())
	}
	if err != nil {
		return " Não consegui completar os seus pontos: " + err.Error() + "."
	}
	return " Pontos completos."
}
