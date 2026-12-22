package panel

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"reverse-offline/internal/save"
	"reverse-offline/internal/setup"
	"reverse-offline/internal/tracker"
)

// "Conta no máximo": RP and battle pass level in the player's own save. Optional and off by default. The save as
// it was is kept in conta-guardada/<account>/original.bin; while that file exists, the option is on.

var saveFile = setup.SaveFile // replaced by the tests

func (p *Panel) kept(account uint32, name string) string {
	return p.path(filepath.Join("conta-guardada", strconv.FormatUint(uint64(account), 10), name))
}

func (p *Panel) maxed() bool {
	_, account, err := saveFile()
	if err != nil {
		return false
	}
	_, err = os.Stat(p.kept(account, "original.bin"))
	return err == nil
}

// mySave finds and opens the player's save; the game must be closed, or it would write over the change.
func mySave() (path string, account uint32, s *save.Save, raw []byte, err error) {
	if tracker.GameRunning() {
		return "", 0, nil, nil, errors.New("feche o jogo primeiro")
	}
	if path, account, err = saveFile(); err == nil {
		s, raw, err = save.Read(path, account)
	}
	return
}

func (p *Panel) maxOn() (string, error) {
	path, account, s, raw, err := mySave()
	if err != nil {
		return "", err
	}
	orig := p.kept(account, "original.bin")
	if _, err := os.Stat(orig); errors.Is(err, os.ErrNotExist) { // never replace the progress already kept
		if err := save.Write(orig, raw); err != nil {
			return "", errors.New("não consegui guardar o seu progresso, então não mudei nada: " + err.Error())
		}
	} else if err != nil {
		return "", err
	}
	s.Max()
	if err := save.Write(path, s.Encode()); err != nil {
		return "", err
	}
	return "Conta no máximo. O seu progresso de antes está guardado. No jogo, abra o Passe de Batalha para receber as recompensas grátis.", nil
}

func (p *Panel) maxOff() (string, error) {
	path, account, err := saveFile()
	if err != nil {
		return "", err
	}
	if tracker.GameRunning() {
		return "", errors.New("feche o jogo primeiro")
	}
	orig := p.kept(account, "original.bin")
	_, raw, err := save.Read(orig, account)
	if err != nil {
		return "", errors.New("não consegui ler o progresso guardado, então não mudei nada: " + err.Error())
	}
	now := time.Now().Format("2006-01-02_150405")
	if cur, err := os.ReadFile(path); err == nil {
		if err := save.Write(p.kept(account, "maximo_"+now+".bin"), cur); err != nil {
			return "", err
		}
	}
	if err := save.Write(path, raw); err != nil {
		return "", err
	}
	if err := os.Rename(orig, p.kept(account, "original_"+now+".bin")); err != nil {
		return "", err
	}
	return "Pronto, o seu progresso de antes voltou.", nil
}

// refill tops the points up before the game opens, while the option is on; it returns what to tell the player.
func (p *Panel) refill() string {
	if !p.maxed() {
		return ""
	}
	path, _, s, _, err := mySave()
	if err == nil {
		s.Max()
		err = save.Write(path, s.Encode())
	}
	if err != nil {
		return " Não consegui completar os seus pontos: " + err.Error() + "."
	}
	return " Pontos completos."
}
