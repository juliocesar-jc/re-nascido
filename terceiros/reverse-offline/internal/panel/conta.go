package panel

import (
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
		m.owner = strconv.FormatUint(uint64(m.account), 10)
		return m, err
	}
	dir, err := src.Dir()
	if err != nil {
		return m, err
	}
	if m.path, err = setup.ExternalSave(dir); err != nil {
		return m, err
	}
	raw, err := os.ReadFile(m.path)
	if err != nil {
		return m, err
	}
	s, err := save.Decode(raw)
	if err != nil {
		return m, err
	}
	m.account = s.Account
	// Two game folders may have the same account number: each keeps its own progress.
	h := fnv.New32a()
	h.Write([]byte(strings.ToLower(m.path)))
	m.owner = fmt.Sprintf("externo-%d-%08x", m.account, h.Sum32())
	return m, nil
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
	s.Max()
	items := " Todos os itens foram liberados, também os do Passe Premium e dos pacotes que eram vendidos à parte."
	if s.Unlock() < 0 {
		items = " Os itens da loja não foram liberados, porque o save está em um formato que eu não conheço; compre com os pontos."
	}
	if err := save.Write(m.path, s.Encode()); err != nil {
		return "", err
	}
	return "Conta no máximo. O seu progresso de antes está guardado. No jogo, abra o Passe de Batalha para receber as recompensas." + items + p.giveLevel10(), nil
}

func (p *Panel) maxOff() (string, error) {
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
