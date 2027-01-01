package canvas

import (
	"strings"
	"testing"

	"renascido/internal/art"
)

func TestMarks(t *testing.T) {
	s := Marks("{Enter} envia, {0} fica, {Nada} também, {ok} confirma")
	if Plain(s) != "Enter envia, {0} fica, {Nada} também, Enter confirma" || strings.Contains(s, "Enter") {
		t.Errorf("%q", Plain(s))
	}
	if KeyMark("Num 5") != "Num 5" || Plain(Sticks(0)) != "LS + RS" || Plain(Sticks(5)) != "L3 + R3" {
		t.Error("names")
	}
	for key, want := range map[int][3]string{KeyOK: {"Enter", "A", "✕"}, KeyBack: {"Mouse2", "B", "○"}, KeyPrev: {"Q", "LB", "L1"}, KeyNext: {"E", "RB", "R1"},
		KeyExtra: {"R", "X", "□"}, KeyCopy: {"C", "Y", "△"}, KeyReload: {"F5", "Menu", "Options"}, KeyStar: {"F", "Y", "△"}, KeyChat: {"Tab", "View", "Share"}} {
		for i, hold := range []struct {
			pad bool
			ps  int
		}{{false, 5}, {true, 0}, {true, 4}} {
			k := markOf(markFor(key, hold.pad, hold.ps), hold.pad, hold.ps)
			if k == nil || k.label != want[i] || k.ps != (i == 2) || k.pad != (i > 0) {
				t.Errorf("key %d held %v: %+v", key, hold, k)
			}
		}
	}
}

// Each button is where its text left room for it, with and without the picture of the game.
func TestButtonsInText(t *testing.T) {
	sheet, err := NewSheet(Software)
	if err != nil {
		t.Fatal(err)
	}
	defer sheet.Close()
	defer UseButtons(nil)
	full := art.New(13*cell, 26*cell)
	for i := range full.Pix { // every place a plate of 50 by 50
		if x, y := i/4%full.W%cell, i/4/full.W%cell; x >= 15 && x < 65 && y >= 15 && y < 65 {
			full.Pix[i] = 255
		}
	}
	for _, b := range []*art.Bitmap{nil, full} {
		UseButtons(b)
		f := sheet.Sans(20, false)
		text := Marks("Segure {F8} para abrir o painel, ou {Enter} para escrever. {Esc} fecha.")
		l := sheet.Layout(f, text, 200, Left)
		if len(l.spots) != 3 || l.spots[0].y >= l.spots[2].y {
			t.Fatalf("%+v", l.spots)
		}
		for _, s := range l.spots {
			if s.x < 0 || s.x+s.w > 201 || s.y < 0 || s.y > l.h {
				t.Errorf("out of the text: %+v in %v", s, l.h)
			}
		}
		one := sheet.Layout(f, Marks("{F8}"), 0, Left)
		if d := one.w - one.spots[0].w; d < -.5 || d > .5 {
			t.Error("the room is not that of the button:", one.w, one.spots[0].w)
		}
		if b != nil && (one.spots[0].w < 20*inText-.1 || one.spots[0].w > 20*inText+.1) {
			t.Error("its width is not that of the picture:", one.spots[0].w)
		}
		if got := sheet.Fit(f, text, 90); !strings.HasSuffix(got, "…") || sheet.Width(f, got) > 90 {
			t.Errorf("%q", Plain(got))
		}
	}
	UseButtons(art.New(13*cell, 26*cell))
	if using.Load() != nil {
		t.Error("an empty picture is not one")
	}
}
