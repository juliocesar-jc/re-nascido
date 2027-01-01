package panel

import (
	"context"
	"sync"
	"time"

	"renascido/internal/achievements"
	"renascido/internal/overlay"
)

// The server of friends as the overlay takes it. What is what is explained in friends.go.

func (p *Panel) overlaySource() overlay.Source {
	return overlay.Source{State: p.overlayState, Do: p.overlayDo, Logo: Logo,
		Friends: func(ctx context.Context, mark uint64) overlay.Friends {
			return p.overlayFriends(p.WaitFriends(ctx, mark))
		},
		Act: p.Act, Mute: p.MutePerson, Bans: p.Bans,
		Next: func(m overlay.Match, fill bool) error {
			return p.NextMatch(MatchChoices{Minutes: m.Minutes, Stage: m.Stage, Bots: m.Bots, Fill: fill})
		},
		Save: p.saveOverlay, Open: p.openPage, Won: p.trophies, Places: p.overlayPlaces}
}

func (p *Panel) overlayFriends(st FriendsState) overlay.Friends {
	f := overlay.Friends{Mark: st.Mark, Hosting: st.Hosting, Code: st.Code, Lost: st.Lost, Answer: st.Answer, View: st.View, At: st.At, Events: st.Events,
		People: make(map[string]overlay.Person, len(st.People))}
	if !st.Hosting && st.Host.Name != "" {
		f.Host = p.roster.shown(st.Host.ID, st.Host.Name)
	}
	if x := st.Fall; st.Phase == PhaseFell && x != nil {
		if f.Heir = p.roster.shown(x.Next.ID, x.Next.Name); x.Here {
			f.Heir = p.load().PlayerName
		}
	}
	f.Chosen = st.View != nil && !st.Hosting && st.Direct && !st.NotMe && st.View.Heir == st.View.You && p.FriendSettings().TakeOver
	for id, x := range st.People {
		f.People[id] = overlay.Person{Nick: x.Nick, Muted: x.Muted, Met: x.Met}
	}
	return f
}

// Shown is the chat as the overlay draws it, for the launcher to show a sample.
func (c ChatChoices) Shown() overlay.Chat { return c.overlay() }

// Its twin is in saveOverlay.
func (c ChatChoices) overlay() overlay.Chat {
	return overlay.Chat{Style: c.Style, Place: c.Place, Size: c.Size, Seconds: c.Seconds, InMatch: c.InMatch, Key: c.WriteKey, Sound: c.Sound}
}

func (p *Panel) saveOverlay(c overlay.Chat, quiet bool) error {
	_, err := p.edit(func(s *Settings) {
		s.OverlayQuiet = quiet
		s.Together.Chat = ChatChoices{Style: c.Style, Place: c.Place, Size: c.Size, Seconds: c.Seconds, InMatch: c.InMatch, WriteKey: c.Key, Sound: c.Sound}
	})
	if err != nil {
		return err
	}
	p.party.change(func(*FriendsState) {})
	return nil
}

// openPage brings the launcher forward at one of its pages.
func (p *Panel) openPage(page string) {
	if p.Page != nil {
		p.Page(page)
	}
	if p.Front != nil {
		p.Front()
	}
}

const wonFor = time.Minute // to ask Steam takes a program of its own, and the overlay asks each time it opens

type wonCache struct {
	mu   sync.Mutex
	at   time.Time
	list []achievements.State
}

func (p *Panel) trophies() (r []overlay.Trophy) {
	c := &p.wonSeen
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Since(c.at) > wonFor {
		if l, err := p.achievements(nil); err == nil {
			c.list = l
		}
		c.at = time.Now()
	}
	lang := p.Language()
	for _, s := range c.list {
		t := achievements.Name(s.ID, lang)
		r = append(r, overlay.Trophy{Title: t.Title, About: t.About, Earned: s.Earned})
	}
	return r
}

func (p *Panel) overlayPlaces() (r []overlay.Place) {
	for _, x := range p.Places() {
		r = append(r, overlay.Place{ID: x.ID, Name: p.roster.shown(x.ID, x.Name), Server: x.Server})
	}
	return r
}
