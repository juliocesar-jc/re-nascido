package takeover

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// play is six people and a made up clock: H hosts, and A, B, C, D, E joined, in the order of succession of next. Things
// take what they take on the real board.
type play struct {
	plan    *Plan
	host    func(t int) bool // H's launcher is running
	online  func(who string, t int) bool
	runs    func(who string, t int) bool
	reaches func(a, b string) bool
	late    map[string]int // seconds more to notice the silence (the network of the house)
	leaves  bool
	seconds int
}

const (
	appears = 7 // seconds for an invitation to be seen
	reads   = 3 // for who looks for one that is there
	links   = 8 // and from there to a link
	reunion = 12
)

type outcome struct {
	on   map[string]string // where each one ended: "" = nowhere
	won  []string          // who became the host, in order
	when map[string]int
}

func (p play) run(t *testing.T) outcome {
	t.Helper()
	yes := func(string, int) bool { return true }
	if p.online == nil {
		p.online = yes
	}
	if p.runs == nil {
		p.runs = yes
	}
	if p.reaches == nil {
		p.reaches = func(a, b string) bool { return true }
	}
	if p.seconds == 0 {
		p.seconds = 400
	}
	all := []string{"H", "A", "B", "C", "D", "E"}
	r := outcome{on: map[string]string{}, when: map[string]int{}}
	turns, move := map[string]*Turns{}, map[string]Move{}
	hosting, linking, linked := map[string]int{}, map[[2]string]int{}, map[[2]string]bool{}
	apart := map[string]int{} // since when each one does not hear H
	back := map[string]int{}  // and since when it could again
	began := map[string]int{} // since when each one looks for the one it looks for
	won := map[string]bool{}
	for _, w := range all {
		if p.plan.member(w) != nil {
			turns[w], move[w] = newTurns(p.plan, w, Usual), Move{To: -1}
			r.on[w] = "H"
		}
	}
	unlink := func(l [2]string) { delete(linked, l); delete(linking, l) }
	zero := time.Unix(0, 0)
	for s := range p.seconds {
		alive := func(w string) bool {
			return p.runs(w, s) && p.online(w, s) && (w != "H" || p.host(s))
		}
		up := map[string]bool{}
		for w := range turns {
			if w == "H" {
				continue
			}
			if alive("H") && alive(w) && r.on["H"] == "H" && r.on[w] == "H" {
				if _, ok := back[w]; !ok {
					back[w] = s
				}
				if s-back[w] >= reunion {
					delete(apart, w)
				}
			} else {
				delete(back, w)
				if _, ok := apart[w]; !ok {
					apart[w] = s
				}
			}
			f, away := apart[w]
			up[w] = !away || s-f < 5+p.late[w]
			up["H"] = up["H"] || up[w]
		}
		for _, w := range all {
			if turns[w] == nil || r.on[w] != "H" || !p.runs(w, s) || w == "H" && !p.host(s) {
				continue
			}
			v := View{Online: p.online(w, s), HostUp: up[w], Leaves: p.leaves && w != "H" && s >= 10}
			if to := move[w].To; to >= 0 {
				l := [2]string{w, p.plan.Next[to]}
				_, v.Found = linking[l]
				v.With = linked[l]
			}
			for l := range linked {
				if l[1] == w && l[0] != "H" && move[l[0]].Vote {
					v.Votes++
					if n := slices.Index(p.plan.Next, l[0]); n >= 0 {
						v.Here = append(v.Here, n)
					}
				}
			}
			was := move[w]
			m := turns[w].step(zero.Add(time.Duration(s)*time.Second), v)
			move[w] = m
			if m.To != was.To {
				began[w] = s
				if was.To >= 0 {
					unlink([2]string{w, p.plan.Next[was.To]})
				}
			}
			switch m.Do {
			case Host:
				if _, ok := hosting[w]; !ok {
					hosting[w] = s
				}
			case Win:
				won[w] = true
				r.won = append(r.won, w)
				r.on[w], r.when[w] = w, s
			default:
				delete(hosting, w)
				for l := range linked {
					if l[1] == w {
						unlink(l)
					}
				}
			}
		}
		for w := range turns { // who finds whom
			for _, n := range p.plan.Next {
				l := [2]string{w, n}
				at, here := hosting[n]
				looks := r.on[w] == "H" && move[w].To >= 0 && p.plan.Next[move[w].To] == n
				if w == n || !here || !looks || !alive(w) || !alive(n) || !p.reaches(w, n) {
					unlink(l)
					continue
				}
				if s-at < appears || s-began[w] < reads {
					continue
				}
				if _, ok := linking[l]; !ok {
					linking[l] = s
				}
				if s-linking[l] >= links {
					linked[l] = true
					if won[n] && turns[w].patient(zero.Add(time.Duration(s)*time.Second)) {
						r.on[w], r.when[w] = n, s
					}
				}
			}
		}
	}
	for w := range r.on {
		if !p.runs(w, p.seconds) || w == "H" && !p.host(p.seconds) {
			r.on[w] = "-"
		} else if r.on[w] == "H" && !p.host(p.seconds) {
			r.on[w] = ""
		}
	}
	return r
}

func (o outcome) String() string {
	var b strings.Builder
	for _, w := range []string{"H", "A", "B", "C", "D", "E"} {
		if on, ok := o.on[w]; ok {
			fmt.Fprintf(&b, "%s:%s ", w, on)
		}
	}
	return strings.TrimSpace(b.String())
}

func named(next string, all string) *Plan {
	p := &Plan{Host: "H", Members: []Member{{ID: "H"}}, Next: strings.Split(next, "")[:len(next)]}
	for _, w := range strings.Split(all, "") {
		p.Members = append(p.Members, Member{ID: w})
	}
	return p
}

func TestTurns(t *testing.T) {
	six := named("ABC", "ABCDE")
	until := func(n int) func(int) bool { return func(s int) bool { return s < n } }
	always := func(int) bool { return true }
	away := func(who string, from, to int) func(string, int) bool {
		return func(w string, s int) bool { return !(strings.Contains(who, w) && s >= from && s < to) }
	}
	for _, c := range []struct {
		name, want string
		won        string
		play
	}{
		{"nothing happens", "H:H A:H B:H C:H D:H E:H", "", play{plan: six, host: always}},
		{"the host crashes", "H:- A:A B:A C:A D:A E:A", "A", play{plan: six, host: until(10)}},
		{"the host leaves and says so", "H:- A:A B:A C:A D:A E:A", "A", play{plan: six, host: until(11), leaves: true}},
		{"the first one is gone too", "H:- A:- B:B C:B D:B E:B", "B", play{plan: six, host: until(10), runs: away("A", 10, 999)}},
		{"the first one goes in the middle of it", "H:- A:- B:B C:B D:B E:B", "B", play{plan: six, host: until(10), runs: away("A", 30, 999)}},
		{"two are gone", "H:- A:- B:- C:C D:C E:C", "C", play{plan: six, host: until(10), runs: away("AB", 10, 999)}},
		{"only two are left", "H:- A:- B:- C:C D:- E:C", "C", play{plan: six, host: until(10), runs: away("ABD", 10, 999)}},
		{"the host was away for a moment", "H:H A:H B:H C:H D:H E:H", "", play{plan: six, host: always, online: away("H", 10, 20)}},
		{"the host was away for longer", "H:A A:A B:A C:A D:A E:A", "A", play{plan: six, host: always, online: away("H", 10, 90)}},
		{"the host is back in the middle of it", "H:H A:H B:H C:H D:H E:H", "", play{plan: six, host: always, online: away("H", 10, 28)}},
		{"a guest lost their internet", "H:H A:H B:H C:H D:H E:H", "", play{plan: six, host: always, online: away("B", 10, 120)}},
		{"the first one lost their internet", "H:H A:H B:H C:H D:H E:H", "", play{plan: six, host: always, online: away("A", 10, 200)}},
		{"the first one comes after the second won", "H:- A:B B:B C:B D:B E:B", "B", play{plan: six, host: until(10), online: away("A", 5, 90)}},
		{"the first one comes in the turn of the second", "H:- A:B B:B C:B D:B E:B", "B", play{plan: six, host: until(10), online: away("A", 5, 60)}},
		{"a guest comes later", "H:- A:A B:A C:A D:A E:A", "A", play{plan: six, host: until(10), online: away("E", 5, 200)}},
		{"nobody reaches the first one", "H:- A:B B:B C:B D:B E:B", "B", play{plan: six, host: until(10), reaches: func(a, b string) bool { return a == "B" || b == "B" || a+b != "CA" && a+b != "DA" && a+b != "EA" }}},
		{"one does not reach the first one", "H:- A:A B:A C:A D:A E:", "A", play{plan: six, host: until(10), reaches: func(a, b string) bool { return a+b != "EA" }}},
		{"two of them only lost the host", "H:H A:H B:H C:H D:H E:H", "", play{plan: six, host: always, online: away("AB", 10, 40)}},
		{"some notice later", "H:- A:A B:A C:A D:A E:A", "A", play{plan: six, host: until(10), late: map[string]int{"A": 15, "D": 15}}},
		{"three people", "H:- A:A B:A", "A", play{plan: named("AB", "AB"), host: until(10)}},
		{"nobody may take over", "H:- A: B: C: D: E:", "", play{plan: named("", "ABCDE"), host: until(10)}},
		{"nobody may take over and the host comes back", "H:H A:H B:H C:H D:H E:H", "", play{plan: named("", "ABCDE"), host: always, online: away("H", 10, 90)}},
		{"two people: there is no one to gather", "H:- A:", "", play{plan: named("A", "A"), host: until(10)}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := c.play.run(t)
			if got.String() != c.want || strings.Join(got.won, "") != c.won {
				t.Errorf("got  %s, won %v\nwant %s, won %s", got, got.won, c.want, c.won)
			}
			last := 0
			for _, s := range got.when {
				last = max(last, s)
			}
			t.Logf("%s after %d s", got, last-10)
		})
	}
}

// One guest who goes silent and says that they host now does not take a server from who hosts it, and with more people the
// host waits for as long as anybody else.
func TestFormerHost(t *testing.T) {
	zero := time.Unix(0, 0)
	for _, c := range []struct {
		plan *Plan
		from int // second in which it looks for somebody, 0 = never
	}{{named("A", "A"), 0}, {named("AB", "AB"), 25}} {
		turns := newTurns(c.plan, "H", Usual)
		turns.step(zero, View{Online: true, HostUp: true})
		from := 0
		for s := 1; s < 500; s++ {
			at := zero.Add(time.Duration(s) * time.Second)
			if m := turns.step(at, View{Online: true, Found: true, With: true}); m.Do == Seek && from == 0 {
				from = s - 1
			} else if turns.patient(at) != (s > 25) {
				t.Fatal("patient at", s)
			}
		}
		if from != c.from {
			t.Error(len(c.plan.Members), "people: looks after", from, "and not", c.from)
		}
	}
}

// Who does not want to host does not, whatever the plan says.
func TestMayNot(t *testing.T) {
	turns := newTurns(named("AB", "AB"), "A", Usual)
	turns.allow(false, "A")
	for s := range 300 {
		if m := turns.step(time.Unix(int64(s), 0), View{Online: true, Votes: 5}); m.Do == Host || m.Do == Win {
			t.Fatal("hosts after", s)
		}
	}
}

// Whatever internet fails and whenever, two hosts never come out while more than half is needed.
func TestOneHost(t *testing.T) {
	hosts := 0
	for seed := range 400 {
		x := uint32(seed)*2654435761 + 1
		roll := func(n int) int { x ^= x << 13; x ^= x >> 17; x ^= x << 5; return int(x % uint32(n)) }
		type hole struct{ from, to int }
		holes := map[string]hole{}
		for _, w := range []string{"H", "A", "B", "C", "D", "E"} {
			if roll(2) == 0 {
				f := roll(150)
				holes[w] = hole{f, f + roll(100)}
			}
		}
		cut := map[string]bool{}
		for _, a := range "ABCDE" {
			for _, b := range "ABC" {
				cut[string(a)+string(b)] = roll(6) == 0
			}
		}
		death := 5 + roll(80)
		p := play{plan: named("ABC", "ABCDE"), host: func(s int) bool { return s < death }, seconds: 150,
			online:  func(w string, s int) bool { h, ok := holes[w]; return !ok || s < h.from || s >= h.to },
			reaches: func(a, b string) bool { return !cut[a+b] && !cut[b+a] }}
		got := p.run(t)
		if hosts += len(got.won); len(got.won) > 1 {
			t.Errorf("seed %d: %v won, %s", seed, got.won, got)
		}
	}
	if hosts < 100 {
		t.Error("too few takeovers for this to mean something:", hosts)
	}
}
