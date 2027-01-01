package launcher

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"renascido/internal/hub"
	"renascido/internal/listing"
	"renascido/internal/panel"
)

func listed(id, name, host string, players, seats int, door listing.Entry) panel.ListedServer {
	return panel.ListedServer{ID: id, Card: listing.Card{Name: name, HostName: host, Players: players, Max: seats, Entry: door}}
}

func ids(l []entry) (s string) {
	for _, e := range l {
		s += e.id
	}
	return s
}

func TestEntries(t *testing.T) {
	s := &sight{list: panel.ServerList{Servers: []panel.ListedServer{listed("a", "Noite de RE", "Ana", 2, 6, listing.Free), listed("b", "Só veteranos", "Bruno", 6, 6, listing.Password)}},
		places: []panel.Place{{ID: "a", Name: "Ana", Favorite: true, Last: 50}, {ID: "z", Name: "Zeca", Server: "Do Zeca", Last: 90}}}
	s.list.Servers[1].Person = panel.Person{Nick: "Bru", Friend: true}
	all := s.entries([]found{{ID: "b"}, {ID: "n", Name: "Nico", Players: 1, Same: true}, {ID: "o", Name: "Old"}})
	if ids(all) != "abnoz" {
		t.Fatal(ids(all))
	}
	if !all[0].star || all[0].last != 50 || all[1].host != "Bru" || !all[1].near || !all[2].near || !all[3].other || !all[4].closed {
		t.Errorf("%+v", all)
	}
	for v, want := range map[tableView]string{
		{}: "abno", {chip: chipSeat}: "an", {chip: chipOpen}: "ano", {chip: chipStar}: "a", {chip: chipRecent}: "za", {chip: chipFriend}: "b", {chip: chipNear}: "bno",
		{find: "SO vet"}: "b", {find: "bru"}: "b", {find: "ana noite"}: "a", {find: "nada"}: "",
		{sort: colSeats}: "bano", {sort: colHost, up: true}: "abno", {sort: colHost}: "onba", {chip: chipRecent, sort: colName, up: true}: "az",
	} {
		if got := ids(v.pick(all)); got != want {
			t.Errorf("%+v: %s, want %s", v, got, want)
		}
	}
}

func TestBest(t *testing.T) {
	all := []entry{{id: "full", name: "x", players: 6, seats: 6}, {id: "pass", name: "x", players: 5, seats: 6, door: listing.Password}, {id: "ask", name: "x", players: 5, seats: 6, door: listing.Confirm},
		{id: "closed", name: "x", closed: true, players: 4, seats: 6}, {id: "one", name: "x", players: 1, seats: 6}, {id: "three", name: "x", players: 3, seats: 6}, {id: "again", name: "x", players: 3, seats: 6}}
	if e, ok := best(all); !ok || e.id != "three" {
		t.Error(e, ok)
	}
	all[2].friend = true // lets this player in without asking
	if e, _ := best(all); e.id != "ask" {
		t.Error(e)
	}
	if _, ok := best(all[:2]); ok {
		t.Error("there is none")
	}
}

func TestHabits(t *testing.T) {
	root := t.TempDir()
	os.Mkdir(filepath.Join(root, "config"), 0o755)
	if readHabits(root) != (habits{}) {
		t.Error("nothing was kept yet")
	}
	h := habits{Chip: chipStar, Sort: colSeats, Up: true, Folded: true}
	h.write(root)
	if got := readHabits(root); got != h {
		t.Error(got)
	}
	os.WriteFile(habitsFile(root), []byte(`{"filter":99,"sort":-4}`), 0o644)
	if got := readHabits(root); got != (habits{Chip: chips - 1}) {
		t.Error(got)
	}
	os.WriteFile(habitsFile(root), []byte(`rubbish`), 0o644)
	if readHabits(root) != (habits{}) {
		t.Error("rubbish was believed")
	}
}

func TestUntil(t *testing.T) {
	now := time.Date(2026, 12, 31, 20, 40, 0, 0, time.Local)
	for d, want := range map[time.Duration]int{time.Hour: 0, 4 * time.Hour: 1, 24 * time.Hour: 1, 72 * time.Hour: 3} {
		if day, _ := until(now.Add(d), now); day != want {
			t.Error(d, day)
		}
	}
	if b := (ban{time: 1}); time.Unix(b.until(now), 0).Sub(now) != 24*time.Hour || (ban{time: 2}).until(now) != 0 {
		t.Error("the times of a ban")
	}
}

// Every code of the hub and every kind of event has its words.
func TestHubHasWords(t *testing.T) {
	u := made(&ui{lang: "pt"})
	for _, c := range []string{hub.ErrNotAllowed, hub.ErrNotHere, hub.ErrGone, hub.ErrText, hub.ErrMuted, hub.ErrVoteOpen, hub.ErrBadVote, hub.ErrNeedsPassword, hub.ErrShort, hub.ErrNotSaved, hub.ErrWait} {
		if s := u.hubWords(&hub.Error{Code: c, Wait: 3}); s == "" || s == u.tr("er_unknown") {
			t.Errorf("%s: %q", c, s)
		}
	}
	for _, k := range []string{hub.EvChat, hub.EvJoined, hub.EvLeft, hub.EvReady, hub.EvAllReady, hub.EvDropped, hub.EvBack, hub.EvCall, hub.EvRoom, hub.EvVote, hub.EvResult} {
		if _, s, ok := u.told(hub.Event{Kind: k, Name: "Bia", Text: "Oi"}); !ok || s == "" {
			t.Error(k)
		}
	}
}
