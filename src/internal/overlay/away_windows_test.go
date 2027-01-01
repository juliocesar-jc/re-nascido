package overlay

import (
	"strings"
	"testing"

	"renascido/internal/canvas"
	"renascido/internal/hub"
)

func TestTalkGoesWithTheServer(t *testing.T) {
	was, now := sample(hub.Member), Friends{Mark: 2}
	if h, _ := friendsNews(was, now, base, false); !h.fresh {
		t.Error("left, and the old lines stay over the game")
	}
	now.Answer = hub.Answer{State: hub.Out, Why: hub.WhyKicked}
	if h, _ := friendsNews(was, now, base, false); !h.fresh {
		t.Error("sent out, and the old lines stay")
	}
	now.Answer, now.Heir = hub.Answer{}, "Bia"
	if h, _ := friendsNews(was, now, base, false); h.fresh {
		t.Error("while another one takes over the talk stays")
	}
}

func TestPanelAndChatNeverShareAKey(t *testing.T) {
	for _, k := range []string{"F7", "F6", "F8"} {
		for _, in := range []bool{true, false} {
			s := base
			s.Key, s.Chat.Key, s.InMatch = k, k, in
			if x := shortcuts(s, sample(hub.Member)); x.Write == 0 || x.Write == x.Panel {
				t.Error(k, in, x)
			}
		}
	}
}

func TestEnterIsNotForTheNextOne(t *testing.T) {
	f := sample(hub.Host)
	v := *f.View
	v.Asking = []hub.Asker{{Profile: hub.Profile{Name: "Duda"}, ID: "duda"}, {Profile: hub.Profile{Name: "Zeca"}, ID: "zeca"}}
	f.View = &v
	p, a := newPanel(base, f, true)
	p.now = noon
	p.key(canvas.KeyRight)
	w := v
	w.Asking = v.Asking[1:]
	f.View = &w
	p.look(base, f)
	n := len(a.acts)
	if p.key(canvas.KeyOK); len(a.acts) != n || p.askAt != 0 {
		t.Error("it answered somebody else:", a.acts, p.askAt)
	}
	p.now = noon.Add(calm)
	if p.key(canvas.KeyOK); len(a.acts) != n+1 {
		t.Error("and then answers nobody")
	}
}

// With the longest names nothing of a question is cut, in any language.
func TestConfirmFits(t *testing.T) {
	sheet, err := canvas.NewSheet(canvas.Software)
	if err != nil {
		t.Skip(err)
	}
	defer sheet.Close()
	kit := canvas.NewKit(sheet.Canvas)
	for _, lang := range []string{"pt", "en", "es"} {
		s, f := base, sample(hub.Host)
		s.Lang = lang
		v := *f.View
		v.Members = append([]hub.Someone{}, v.Members...)
		for i := range v.Members {
			v.Members[i].Name = "Comandante_Silva"
		}
		f.View = &v
		for _, id := range []string{"kick rafa", "ban rafa"} {
			for at := range 3 {
				p, _ := newPanel(s, f, true)
				p.turnTo(tabPeople, "", "")
				p.open, p.banFor, p.sel = "rafa", at, id
				p.key(canvas.KeyOK)
				if p.asking != id {
					t.Fatal("it does not ask for", id)
				}
				sheet.Cut = func(c string) { t.Error("cut:", lang, c) }
				sheet.Paint(sideW, 720, 1, func() { p.draw(kit, nil, 720) })
			}
		}
	}
}

func TestTallestMessageShows(t *testing.T) {
	sheet, err := canvas.NewSheet(canvas.Software)
	if err != nil {
		t.Skip(err)
	}
	defer sheet.Close()
	kit := canvas.NewKit(sheet.Canvas)
	f := sample(hub.Member)
	f.Events = []hub.Event{{ID: 1, Kind: hub.EvChat, From: "zz", Name: strings.Repeat("W", 16), Text: strings.Repeat("😂", hub.MaxChat)}}
	p, _ := newPanel(base, f, true)
	p.turnTo(tabChat, "", "")
	shot := func(h float64) []byte {
		sheet.Paint(sideW, h, 1, func() { p.draw(kit, nil, h) })
		return append([]byte{}, sheet.Image().Pix...)
	}
	for _, h := range []float64{720, 420} {
		p.f.Events = f.Events
		a := shot(h)
		p.f.Events = nil
		b, n := shot(h), 0
		for i := range a {
			if a[i] != b[i] {
				n++
			}
		}
		if n < 2000 {
			t.Error(h, "the message does not show:", n)
		}
	}
}
