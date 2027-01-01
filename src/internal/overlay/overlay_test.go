package overlay

import "testing"

func shownAs(m Match, id string) string {
	l, at := m.values(id, "pt")
	return l[at]
}

func TestTurn(t *testing.T) {
	m := Match{Bots: 5}
	if m = m.turn("bots", 1); m.Bots != 1 {
		t.Error(m)
	}
	if m = m.turn("bots", -1); m.Bots != 5 {
		t.Error(m)
	}
	if m = m.turn("stage", -1); m.Stage != 5 || shownAs(m, "stage") != "Área de treino" {
		t.Error(m)
	}
	if m = m.turn("minutes", 1); m.Minutes != 1 || shownAs(m, "minutes") != "1 min" {
		t.Error(m)
	}
	if m = m.turn("minutes", -1); m.Minutes != 0 || shownAs(m, "minutes") != "5 min" {
		t.Error(m)
	}
	if m = (Match{Bots: 0, Stage: 9, Minutes: 99}).turn("stage", 1).turn("minutes", -1).turn("bots", 1); m != (Match{1, 1, 30}) {
		t.Error("values from outside the lists:", m)
	}
}
