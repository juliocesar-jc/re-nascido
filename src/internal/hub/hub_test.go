package hub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"
)

func id(n int) string { return fmt.Sprintf("%064x", n) }

func at(n int) string { return fmt.Sprintf("10.0.%d.%d", n/250, n%250+1) }

const boss = 0xb055

// world is a hub whose time only passes when the test says so.
type world struct {
	*Hub
	t       *testing.T
	mu      sync.Mutex
	now     time.Time
	known   map[string]bool
	friends map[string]bool
	left    []string
}

func open(t *testing.T, s Settings) *world { return openWith(t, s, nil) }

func openWith(t *testing.T, s Settings, b *Bans) *world {
	t.Helper()
	w := &world{t: t, now: time.Unix(1_800_000_000, 0), known: map[string]bool{}, friends: map[string]bool{}}
	if s.Name == "" {
		s.Name = "Noite"
	}
	h, err := New(Config{ID: id(boss), Me: Profile{Name: "Host"}, Settings: s, Bans: b, Now: w.clock,
		Who: func(id string) (bool, bool) { return w.known[id], w.friends[id] },
		Out: func(id, addr string) { w.mu.Lock(); w.left = append(w.left, addr); w.mu.Unlock() }})
	if err != nil {
		t.Fatal(err)
	}
	w.Hub = h
	return w
}

func (w *world) clock() time.Time { w.mu.Lock(); defer w.mu.Unlock(); return w.now }

// pass moves time in steps, with these people still there.
func (w *world) pass(d time.Duration, here ...int) {
	for d > 0 {
		step := min(d, 5*time.Second)
		w.mu.Lock()
		w.now = w.now.Add(step)
		w.mu.Unlock()
		for _, n := range here {
			w.look(n)
		}
		w.Tick()
		d -= step
	}
}

func (w *world) look(n int) Update {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return w.Poll(ctx, id(n), Mark{})
}

func (w *world) join(n int, pass ...string) Answer {
	return w.Join(id(n), Profile{Name: fmt.Sprint("P", n)}, at(n), strings.Join(pass, ""))
}

func (w *world) in(all ...int) {
	w.t.Helper()
	for _, n := range all {
		if a := w.join(n); a.State != In {
			w.t.Fatalf("P%d: %+v", n, a)
		}
	}
}

func (w *world) state(n int, want string) {
	w.t.Helper()
	if a := w.look(n).Answer; a.State != want {
		w.t.Fatalf("P%d is %+v, want %s", n, a, want)
	}
}

func (w *world) do(by int, a Act, want string) {
	w.t.Helper()
	got := ""
	var e *Error
	if err := w.Do(id(by), a); errors.As(err, &e) {
		got = e.Code
	} else if err != nil {
		got = err.Error()
	}
	if got != want {
		w.t.Fatalf("%+v by P%d = %q, want %q", a, by, got, want)
	}
}

func secret(s string) *Secret { x := Secret(s); return &x }

func kinds(all []Event) (r []string) {
	for _, e := range all {
		r = append(r, e.Kind)
	}
	return
}

// Every thing to do, by every role, against every kind of person.
func TestPermissions(t *testing.T) {
	const helper, helper2, member, member2, queued, asking, outsider = 1, 2, 3, 4, 6, 7, 8
	acts := map[string]Act{
		Say: {Text: "oi"}, Ready: {On: true}, Choose: {Vote: 1}, Report: {Link: &Link{}}, Present: {Profile: &Profile{Name: "Z"}}, Leave: {}, Playing: {On: true},
		Accept: {ID: id(asking)}, Refuse: {ID: id(asking)}, Mute: {ID: id(member2), On: true}, Kick: {ID: id(member2)}, Lock: {On: true}, Call: {},
		BanThem: {ID: id(member2), For: Hour}, Unban: {ID: id(99)}, MakeHelp: {ID: id(member2), On: true}, MakeHeir: {ID: id(member2)},
		Ask: {Text: "q", Options: []string{"a", "b"}, Seconds: 30}, Zero: {}, Change: {Settings: &Settings{Name: "x", Public: true}}, Shut: {},
	}
	if len(acts) != len(needs) {
		t.Fatal("something to do is missing here")
	}
	all := []string{Member, Helper, Host}
	staff, host := []string{Helper, Host}, []string{Host}
	may := map[string][]string{Say: all, Ready: all, Choose: all, Report: all, Present: all, Playing: all, Leave: {Member, Helper},
		Accept: staff, Refuse: staff, Mute: staff, Kick: staff, Lock: staff, Call: staff,
		BanThem: host, Unban: host, MakeHelp: host, MakeHeir: host, Ask: host, Zero: host, Change: host, Shut: host}
	fresh := func(do string) *world {
		w := open(t, Settings{Public: true})
		w.in(helper, helper2, member, member2, 5)
		w.known[id(queued)] = true // needs no yes
		w.join(queued)
		w.do(boss, Act{Do: MakeHelp, ID: id(helper), On: true}, "")
		w.do(boss, Act{Do: MakeHelp, ID: id(helper2), On: true}, "")
		w.do(boss, Act{Do: Change, Settings: &Settings{Name: "x", Public: true, Confirm: true}}, "")
		w.state(queued, Queue)
		if a := w.join(asking); a.State != Waiting {
			t.Fatalf("%+v", a)
		}
		if do != Ask {
			w.do(boss, Act{Do: Ask, Text: "q", Options: []string{"a", "b"}, Seconds: 30}, "")
		}
		w.cfg.Bans.add(Ban{ID: id(99)}, w.now)
		return w
	}
	who := map[string]int{Member: member, Helper: helper, Host: boss, "queued": queued, "asking": asking, "outsider": outsider}
	for do, a := range acts {
		a.Do = do
		for role, n := range who {
			want := ErrNotAllowed
			switch {
			case slices.Contains(may[do], role) || do == Leave && (role == "queued" || role == "asking"):
				want = ""
			case !slices.Contains(all, role):
				want = ErrNotHere
			}
			fresh(do).do(n, a, want)
			if role != Host && slices.Contains(all, role) && May(role, do) != (want == "") {
				t.Errorf("May(%s, %s) disagrees", role, do)
			}
		}
	}
	// against whom
	for _, c := range []struct {
		by, to int
		want   string
	}{{helper, boss, ErrNotAllowed}, {helper, helper2, ErrNotAllowed}, {helper, helper, ErrNotAllowed}, {helper, member, ""}, {helper, queued, ""},
		{boss, helper, ""}, {boss, boss, ErrNotAllowed}, {boss, 77, ErrGone}, {member, helper, ErrNotAllowed}} {
		for _, do := range []string{Kick, Mute} {
			fresh("").do(c.by, Act{Do: do, ID: id(c.to), On: true}, c.want)
		}
	}
	w := fresh("")
	w.do(boss, Act{Do: BanThem, ID: id(boss), For: Hour}, ErrNotAllowed)
	w.do(boss, Act{Do: BanThem, ID: id(member)}, ErrUnknown) // never forever by mistake
	w.state(member, In)
	w.do(boss, Act{Do: "format"}, ErrUnknown)
	w.do(boss, Act{Do: MakeHelp, ID: id(helper)}, "")
	w.do(helper, Act{Do: Kick, ID: id(member)}, ErrNotAllowed) // no longer a helper
}

func TestSeatsQueueAndReserved(t *testing.T) {
	w := open(t, Settings{Public: true, Reserved: 2})
	w.friends[id(20)], w.friends[id(21)] = true, true
	w.in(1, 2, 3) // with who hosts, four: the other two seats are for friends
	if a := w.join(4); a.State != Queue || a.Place != 1 {
		t.Fatalf("%+v", a)
	}
	if a := w.join(5); a.Place != 2 {
		t.Fatalf("%+v", a)
	}
	w.in(20) // a friend goes past who cannot use that seat
	w.do(1, Act{Do: Leave}, "")
	w.state(4, In)
	if a := w.look(5).Answer; a.State != Queue || a.Place != 1 {
		t.Fatalf("%+v", a)
	}
	w.in(21)
	if v := w.look(2).View; len(v.Members) != Seats || v.Members[0].ID != id(boss) || v.Queue != 1 || v.InLine != nil {
		t.Fatalf("%+v", v)
	}
	if u := w.look(5); u.View != nil || u.Events != nil {
		t.Error("the queue reads what is said inside")
	}
	w.friends[id(22)] = true
	if a := w.join(22); a.State != Queue || a.Place != 2 {
		t.Fatalf("%+v", a)
	}
	w.do(20, Act{Do: Leave}, "") // the seat of a friend: the first of the queue may not take it
	w.state(22, In)
	w.do(boss, Act{Do: Change, Settings: &Settings{Name: "x", Public: true}}, "")
	w.do(2, Act{Do: Leave}, "")
	w.state(5, In)
	for n := 100; n < 100+maxQueue; n++ {
		if a := w.join(n); a.State != Queue {
			t.Fatalf("%+v", a)
		}
	}
	if a := w.join(200); a.Why != WhyFull {
		t.Fatalf("%+v", a)
	}
	w.pass(30*time.Second, 3, 4, 5, 21, 22, 100, 101)
	if n := w.Card().Queue; n != 2 {
		t.Errorf("%d still in the queue", n)
	}
}

func TestPrivateAndPassword(t *testing.T) {
	if _, err := New(Config{ID: id(boss), Settings: Settings{Name: "x"}}); err == nil {
		t.Error("private without a password")
	}
	w := open(t, Settings{Password: secret("abacaxi")})
	if c := w.Card(); c != (Card{Password: true}) {
		t.Errorf("a private server tells %+v", c)
	}
	good, bad := PasswordKey(" abacaxi ", id(boss)), PasswordKey("banana", id(boss))
	if good == PasswordKey("abacaxi", id(1)) {
		t.Error("the same for two hosts")
	}
	if a := w.join(1); a.State != Password || a.Left != triesEach || a.Wrong {
		t.Fatalf("%+v", a)
	}
	for left := triesEach - 1; left >= 0; left-- {
		if a := w.join(1, bad); a.State != Password || !a.Wrong || a.Left != left || (a.Until != 0) != (left == 0) {
			t.Fatalf("%+v, want %d", a, left)
		}
	}
	if a := w.join(1, good); a.State != Password || a.Until == 0 {
		t.Fatalf("still trying: %+v", a)
	}
	// new keys from the same address share another count
	for n := range triesAddress - triesEach {
		w.Join(id(50+n), Profile{}, at(1), bad)
	}
	if a := w.Join(id(70), Profile{}, at(1), good); a.State != Password || a.Left != 0 {
		t.Fatalf("%+v", a)
	}
	// new keys and new addresses share the last one, which is not for known people
	for n := 1000; n < 1000+triesAll; n++ {
		w.join(n, bad)
	}
	w.known[id(3)] = true
	if a := w.join(2, good); a.State != Password || a.Left != 0 {
		t.Fatalf("%+v", a)
	}
	if a := w.join(3, good); a.State != In {
		t.Fatalf("%+v", a)
	}
	w.pass(triesFor+time.Second, 3)
	if a := w.join(1, good); a.State != In {
		t.Fatalf("%+v", a)
	}
	w.do(1, Act{Do: Leave}, "")
	w.in(1) // knew it once
	w.do(1, Act{Do: Leave}, "")
	w.do(boss, Act{Do: Change, Settings: &Settings{Name: "x", Password: secret("outra")}}, "")
	if a := w.join(1, good); !a.Wrong {
		t.Fatalf("%+v", a)
	}
	w.state(3, In)
	w.do(boss, Act{Do: Change, Settings: &Settings{Name: "x", Password: secret("")}}, ErrNeedsPassword)
	w.do(boss, Act{Do: Change, Settings: &Settings{Name: "x", Public: true, Password: secret("")}}, "")
	w.in(1)
	s := Settings{Password: secret("abacaxi")}
	if x := fmt.Sprintf("%v %+v %#v %s %q", s, *s.Password, *s.Password, *s.Password, *s.Password); strings.Contains(x, "abacaxi") {
		t.Error(x)
	}
}

// The proof of the password that goes with a code, before there is a way to talk.
func TestKnockProof(t *testing.T) {
	w := open(t, Settings{Password: secret("abacaxi")})
	proof := func(pass, text string) *Proof {
		return &Proof{[]byte(text), Prove(PasswordKey(pass, id(boss)), []byte(text))}
	}
	knock := func(n int, p *Proof) Answer { return w.Knock(id(n), Profile{Name: "P"}, p) }
	if a := knock(1, nil); a.State != Password || a.Wrong || a.Left != triesEach {
		t.Fatalf("%+v", a)
	}
	other := proof("abacaxi", "a conversation")
	other.Text = []byte("another one")
	for i, p := range []*Proof{proof("banana", "x"), other, {}} {
		if a := knock(1, p); a.State != Password || !a.Wrong || a.Left != triesEach-1-i {
			t.Fatalf("%d: %+v", i, a)
		}
	}
	if a := knock(1, proof("abacaxi", "x")); a.State != Come {
		t.Fatalf("%+v", a)
	}
	if a := w.join(1); a.State != In { // it was proved already
		t.Fatalf("%+v", a)
	}
	if h := w.Here(); len(h) != 1 || h[at(1)] != id(1) {
		t.Error(h)
	}
	for range triesEach {
		knock(2, proof("banana", "x"))
	}
	if a := knock(2, proof("abacaxi", "x")); a.State != Password || a.Until == 0 {
		t.Fatalf("still trying: %+v", a)
	}
	if a := w.join(2, PasswordKey("abacaxi", id(boss))); a.State != Password { // the other way in counts the same tries
		t.Fatalf("%+v", a)
	}
}

func TestListedPassword(t *testing.T) {
	w := open(t, Settings{Password: secret("curta")})
	w.do(boss, Act{Do: Change, Settings: &Settings{Name: "x", Public: true}}, ErrShort)
	w.do(boss, Act{Do: Change, Settings: &Settings{Name: "x", Public: true, Password: secret("curtas")}}, ErrShort)
	w.do(boss, Act{Do: Change, Settings: &Settings{Name: "x", Public: true, Password: secret("comprida")}}, "")
	w.do(boss, Act{Do: Change, Settings: &Settings{Name: "y", Public: true}}, "")
}

func TestBarred(t *testing.T) {
	h, err := New(Config{ID: id(boss), Me: Profile{Name: "Host"}, Settings: Settings{Name: "x", Public: true}, Barred: func(s string) bool { return s == id(1) }})
	if err != nil {
		t.Fatal(err)
	}
	if a := h.Join(id(1), Profile{}, at(1), ""); a.State != Refused || a.Why != WhyNo {
		t.Errorf("%+v", a)
	}
	if a := h.Knock(id(1), Profile{}, nil); a.State != Refused || h.Knock(id(2), Profile{}, nil).State != Come {
		t.Errorf("%+v", a)
	}
}

func TestConfirmAndLock(t *testing.T) {
	w := open(t, Settings{Public: true, Confirm: true})
	w.known[id(1)] = true
	w.in(1)
	w.do(boss, Act{Do: MakeHelp, ID: id(1), On: true}, "")
	if a := w.join(2); a.State != Waiting {
		t.Fatalf("%+v", a)
	}
	if v := w.look(1).View; len(v.Asking) != 1 || v.Asking[0].Name != "P2" {
		t.Fatalf("%+v", v)
	}
	w.do(1, Act{Do: Lock, On: true}, "")
	w.do(1, Act{Do: Accept, ID: id(2)}, "") // a yes is a yes
	w.state(2, In)
	if v := w.look(2).View; v.Asking != nil {
		t.Error("a member sees who asks")
	}
	w.do(1, Act{Do: Accept, ID: id(2)}, ErrGone)
	w.known[id(3)] = true
	if a := w.join(3); a.Why != WhyLocked {
		t.Fatalf("%+v", a)
	}
	w.do(1, Act{Do: Lock}, "")
	w.in(3)
	w.join(4)
	w.do(1, Act{Do: Refuse, ID: id(4)}, "")
	if a := w.join(4); a.Why != WhyNo {
		t.Fatalf("%+v", a)
	}
	w.pass(refusedFor, 1, 2, 3)
	if a := w.join(4); a.State != Waiting {
		t.Fatalf("%+v", a)
	}
	w.do(2, Act{Do: Leave}, "")
	w.in(2) // got a yes tonight
	w.do(boss, Act{Do: Change, Settings: &Settings{Name: "x", Public: true}}, "")
	w.state(4, In) // the door was opened to everybody

	// by the code: nobody gets an address before the yes
	w = open(t, Settings{Public: true, Confirm: true})
	knock := func(n int) string { return w.Knock(id(n), Profile{Name: "K"}, nil).State }
	if knock(1) != Waiting || knock(1) != Waiting {
		t.Fatal("not waiting")
	}
	w.do(boss, Act{Do: Lock, On: true}, "")
	if knock(2) != Refused {
		t.Fatal("locked")
	}
	w.do(boss, Act{Do: Accept, ID: id(1)}, "")
	if knock(1) != Come {
		t.Fatal("the yes was lost")
	}
	w.in(1)
	w.do(boss, Act{Do: Lock}, "")
	knock(2)
	w.pass(silentAfter+5*time.Second, 1)
	if v := w.look(boss).View; len(v.Asking) != 0 {
		t.Error("who stopped knocking still waits")
	}
	for n := 10; n < 10+maxAsking; n++ {
		knock(n)
	}
	if a := w.join(40); a.State != Waiting {
		t.Fatalf("%+v", a)
	}
	if n := len(w.look(boss).View.Asking); n != maxAsking {
		t.Error(n, "wait")
	}
}

// Requests with nobody behind them do not keep a real one out, nor push a friend away.
func TestGhosts(t *testing.T) {
	w := open(t, Settings{Public: true, Confirm: true})
	knock := func(n int) Answer {
		w.mu.Lock()
		w.now = w.now.Add(time.Millisecond)
		w.mu.Unlock()
		return w.Knock(id(n), Profile{Name: "K"}, nil)
	}
	w.friends[id(10)] = true // a friend who still needs a yes is the oldest of all
	for n := 10; n < 10+maxAsking; n++ {
		knock(n)
	}
	if a := knock(40); a.State != Waiting {
		t.Fatalf("the ghosts kept them out: %+v", a)
	}
	if a := knock(10); a.State != Waiting {
		t.Errorf("a friend gave their place to a stranger: %+v", a)
	}
	a := knock(11)
	if a.Why != WhyBusy || a.Until != w.now.Add(refusedFor).Unix() {
		t.Errorf("the oldest stranger: %+v", a)
	}
	w.do(boss, Act{Do: Accept, ID: id(40)}, "")
	if a := knock(40); a.State != Come {
		t.Errorf("%+v", a)
	}
	w = open(t, Settings{Public: true, Confirm: true})
	for n := 10; n < 10+maxAsking; n++ {
		w.friends[id(n)] = true
		knock(n)
	}
	if a := knock(40); a.Why != WhyBusy {
		t.Errorf("only friends wait, and a stranger took a place: %+v", a)
	}
}

func TestKickAndBan(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config", "bans.json")
	b, err := OpenBans(file)
	if err != nil {
		t.Fatal(err)
	}
	w := openWith(t, Settings{Public: true}, b)
	w.in(1, 2, 3)
	w.do(boss, Act{Do: Kick, ID: id(1), Text: "saiu das\n partidas\u202e"}, "")
	a := w.look(1).Answer
	if a.Why != WhyKicked || a.Reason != "saiu das partidas" || a.Until != w.now.Add(kickedFor).Unix() {
		t.Fatalf("%+v", a)
	}
	if !slices.Equal(w.left, []string{at(1)}) || w.Inside(at(1)) || !w.Inside(at(2)) || w.Inside("") {
		t.Fatalf("the game server is still open to them: %v", w.left)
	}
	w.pass(kickedFor-time.Second, 2, 3)
	if a = w.join(1); a.Why != WhyKicked {
		t.Fatalf("%+v", a)
	}
	w.pass(time.Second, 2, 3)
	w.in(1)

	w.do(boss, Act{Do: BanThem, ID: id(1), For: Hour, Text: "ofensas"}, "")
	w.do(boss, Act{Do: BanThem, ID: id(2), For: Day}, "")
	w.do(boss, Act{Do: BanThem, ID: id(3), For: Forever}, "")
	if a = w.look(1).Answer; a.Why != WhyBanned || a.Reason != "ofensas" || a.Until != w.now.Add(time.Hour).Unix() {
		t.Fatalf("%+v", a)
	}
	// another server, later, with the same file
	if b, err = OpenBans(file); err != nil {
		t.Fatal(err)
	}
	later := openWith(t, Settings{Public: true}, b)
	later.now = w.now.Add(time.Hour - time.Second)
	if a = later.join(1); a.Why != WhyBanned {
		t.Fatalf("%+v", a)
	}
	if a = later.Knock(id(1), Profile{}, nil); a.Why != WhyBanned {
		t.Fatalf("%+v", a)
	}
	later.now = w.now.Add(time.Hour)
	later.in(1)
	later.do(boss, Act{Do: BanThem, ID: id(3), For: Day}, "") // change the time, without them here
	later.now = w.now.Add(25*time.Hour + time.Second)
	later.in(2, 3)
	if n := len(later.Bans()); n != 0 {
		t.Errorf("%d bans left", n)
	}
	later.do(boss, Act{Do: BanThem, ID: id(3), For: Forever}, "")
	later.do(boss, Act{Do: Unban, ID: id(3)}, "")
	later.do(boss, Act{Do: Unban, ID: id(3)}, ErrGone)
	later.in(3)
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(file), ".*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
	// a broken file does not stop the server, and is not lost
	os.WriteFile(file, []byte(`[{"id":`), 0o600)
	if b, err = OpenBans(file); err == nil || b == nil {
		t.Error("nobody was told")
	}
	if _, err := os.Stat(file + ".broken"); err != nil {
		t.Error(err)
	}
	// no place to save: the ban holds and who hosts is told
	os.WriteFile(filepath.Join(filepath.Dir(file), "file"), nil, 0o600)
	b, _ = OpenBans("")
	b.file = filepath.Join(filepath.Dir(file), "file", "bans.json")
	w = openWith(t, Settings{Public: true}, b)
	w.in(1)
	w.do(boss, Act{Do: BanThem, ID: id(1), For: Day}, ErrNotSaved)
	w.state(1, Refused)
}

func TestVote(t *testing.T) {
	w := open(t, Settings{Public: true})
	w.in(1, 2, 3)
	bad := func(o []string, s int) {
		t.Helper()
		w.do(boss, Act{Do: Ask, Text: "q", Options: o, Seconds: s}, ErrBadVote)
	}
	bad([]string{"a"}, 30)
	bad([]string{"a", "a "}, 30)
	bad([]string{"a", "\u200b"}, 30)
	bad([]string{"a", "b", "c", "d", "e"}, 30)
	bad([]string{"a", "b"}, 3)
	bad([]string{"a", "b"}, 1<<40)
	q := Act{Do: Ask, Text: "10 minutos?", Options: []string{"Sim", "Não"}, Seconds: 30}
	w.do(boss, q, "")
	w.do(boss, q, ErrVoteOpen)
	v := func(n, c int, want string) { t.Helper(); w.do(n, Act{Do: Choose, Vote: w.votes, Choice: c}, want) }
	v(1, 0, "")
	v(2, 0, "")
	v(2, 1, "") // changed their mind
	v(3, 0, "")
	v(boss, 0, "")
	v(1, 2, ErrBadVote)
	v(1, -1, ErrBadVote)
	w.do(1, Act{Do: Choose, Vote: w.votes + 1}, ErrGone)
	w.do(3, Act{Do: Leave}, "") // who left does not count
	got := w.look(1).View.Vote
	if len(got.Ballots) != 3 || got.Left != 30_000 || got.Over || got.Winner != -1 || got.By != "Host" {
		t.Fatalf("%+v", got)
	}
	w.pass(30*time.Second, 1, 2)
	v(1, 1, ErrGone)
	u := w.look(2)
	if got = u.View.Vote; !got.Over || got.Winner != 0 || u.Events[len(u.Events)-1].Text != "Sim" {
		t.Fatalf("%+v", got)
	}
	w.do(boss, q, "")
	v(1, 0, "")
	v(2, 1, "")
	w.pass(30*time.Second, 1, 2)
	if got = w.look(1).View.Vote; got.Winner != -1 {
		t.Errorf("a tie was won by %d", got.Winner)
	}
	w.pass(resultStays, 1, 2)
	if w.look(1).View.Vote != nil {
		t.Error("the result never leaves")
	}
}

func TestChat(t *testing.T) {
	w := open(t, Settings{Public: true})
	w.in(1, 2)
	w.do(1, Act{Do: Say, Text: strings.Repeat("ã", 500)}, "")
	ev := w.look(2).Events
	if last := ev[len(ev)-1]; utf8.RuneCountInString(last.Text) != MaxChat || last.From != id(1) || last.Name != "P1" {
		t.Fatalf("%+v", last)
	}
	w.do(1, Act{Do: Say, Text: " \u200b\u202e\n"}, ErrText)
	for range chatBurst - 1 {
		w.do(1, Act{Do: Say, Text: "a"}, "")
	}
	w.do(1, Act{Do: Say, Text: "a"}, ErrWait)
	w.do(2, Act{Do: Say, Text: "a"}, "") // each one has their own
	w.pass(chatHush-time.Second, 1, 2)
	w.do(1, Act{Do: Say, Text: "a"}, ErrWait)
	w.pass(time.Second, 1, 2)
	w.do(1, Act{Do: Say, Text: "a"}, "")

	w.do(boss, Act{Do: Mute, ID: id(1), On: true}, "")
	w.do(1, Act{Do: Say, Text: "a"}, ErrMuted)
	w.do(1, Act{Do: Leave}, "")
	w.in(1)
	w.do(1, Act{Do: Say, Text: "a"}, ErrMuted) // coming back does not help
	w.do(boss, Act{Do: Mute, ID: id(1)}, "")
	w.do(1, Act{Do: Say, Text: "a"}, "")

	var q Quiet
	q.Set(id(1), true)
	for _, e := range q.Filter(w.look(2).Events) {
		if e.From == id(1) && e.Kind == EvChat {
			t.Error("still read")
		}
	}
	if q.Set(id(1), false); q.Has(id(1)) {
		t.Error("still quiet")
	}
	for range 3 * maxEvents {
		w.do(2, Act{Do: Say, Text: "x"}, "")
		w.pass(chatEach, 1, 2)
	}
	if n := len(w.look(1).Events); n != maxEvents {
		t.Errorf("%d kept", n)
	}
	// only what is new
	u := w.look(1)
	w.do(2, Act{Do: Say, Text: "novo"}, "")
	if u = w.Poll(context.Background(), id(1), u.Mark); len(u.Events) != 1 || u.Events[0].Text != "novo" {
		t.Fatalf("%+v", u.Events)
	}
	w.Close()
	if len(w.events) != 0 || w.look(1).Answer.Why != WhyClosed || w.look(boss).Answer.Why != WhyClosed {
		t.Error("something is left after closing")
	}
	w.do(boss, Act{Do: Say, Text: "x"}, ErrNotHere)
	w.Close()
}

func TestReadyCallAndLines(t *testing.T) {
	w := open(t, Settings{Public: true})
	w.in(1, 2)
	w.do(1, Act{Do: Ready, On: true}, "")
	w.do(2, Act{Do: Ready, On: true}, "")
	u := w.look(1)
	if want := []string{EvJoined, EvJoined, EvReady, EvReady, EvAllReady}; !slices.Equal(kinds(u.Events), want) || u.View.Ready != 2 || u.View.Of != 2 {
		t.Fatalf("%v %+v", kinds(u.Events), u.View)
	}
	w.do(boss, Act{Do: Call}, "")
	w.do(boss, Act{Do: Call}, ErrWait)
	w.Where(id(1), "match")
	w.Where(id(1), "menu")
	w.Where(id(2), "<b>")
	if v := w.look(2).View; v.Ready != 1 || v.Members[1].Where != "menu" || v.Members[2].Where != "" {
		t.Fatalf("%+v", v)
	}
	before := len(w.look(2).Events)
	for i := range 100 { // who toggles does not wipe the chat
		w.Do(id(1), Act{Do: Ready, On: i%2 == 0})
		w.Do(id(1), Act{Do: Leave})
		w.join(1)
	}
	if n := len(w.look(2).Events) - before; n > 2*linesBurst {
		t.Errorf("%d lines", n)
	}
}

func TestDroppedKeepsTheSeat(t *testing.T) {
	w := open(t, Settings{Public: true})
	w.in(1, 2, 3, 4, 5)
	w.join(6)
	w.do(boss, Act{Do: MakeHeir, ID: id(1)}, "")
	w.pass(20*time.Second, 2, 3, 4, 5, 6)
	v := w.look(2).View
	if i := slices.IndexFunc(v.Members, func(m Someone) bool { return m.ID == id(1) }); i < 0 || v.Members[i].Dropped == 0 || v.Of != 4 {
		t.Fatalf("%+v", v)
	}
	w.state(6, Queue)
	w.state(1, In) // back in time
	w.pass(seatKept+20*time.Second, 2, 3, 4, 5, 6)
	w.state(6, In)
	w.state(1, Out)
	if v = w.look(2).View; v.Heir != "" || w.Inside(at(1)) {
		t.Error("still there")
	}
	if k := kinds(w.look(2).Events); !slices.Contains(k, EvDropped) || !slices.Contains(k, EvBack) || !slices.Contains(k, EvLeft) {
		t.Error(k)
	}
}

func TestViewScoreLinkRoom(t *testing.T) {
	w := open(t, Settings{Public: true, Welcome: "Sem xingar"})
	w.in(1, 2)
	w.do(1, Act{Do: Report, Link: &Link{Ping: -5, Variation: 1 << 40, Loss: 0.4321}}, "")
	w.Link(id(2), Link{Ping: 41, Variation: 3, Loss: -7})
	w.Room("1234A")
	w.Room("<b>")
	w.Match(id(2), map[string]int{id(1): 10, id(2): 20, id(77): 99})
	w.Match(id(1), map[string]int{id(1): 10, id(2): 5})
	v := w.look(1).View
	if *v.Members[1].Link != (Link{0, 9999, 0.4}) || *v.Members[2].Link != (Link{41, 3, -1}) || v.Room != "1234A" || v.Matches != 2 {
		t.Fatalf("%+v", v)
	}
	if len(v.Score) != 2 || v.Score[0].ID != id(2) || v.Score[0].Points != 25 || v.Score[1].Wins != 1 {
		t.Fatalf("%+v", v.Score)
	}
	w.do(boss, Act{Do: Zero}, "")
	b, _ := json.Marshal(w.look(1))
	if strings.Contains(string(b), "10.0.") {
		t.Error("somebody's address is told to the others")
	}
	if a := w.Addresses(); a[id(1)] != at(1) || len(a) != 2 {
		t.Error(a)
	}
	// nobody passes for another, and one PC is one person
	if w.Join(id(3), Profile{Name: "host"}, at(3), ""); w.look(1).View.Members[3].Name != "host (2)" {
		t.Errorf("%+v", w.look(1).View.Members)
	}
	w.Join(id(4), Profile{Name: "N"}, at(1), "")
	w.state(4, In)
	w.state(1, Out)
	if a := w.Join(id(boss), Profile{}, at(9), ""); a.Why != WhyBad {
		t.Error(a)
	}
	if a := w.Join("../x", Profile{}, at(9), ""); a.Why != WhyBad {
		t.Error(a)
	}
}

func TestPeopleAreForgotten(t *testing.T) {
	w := open(t, Settings{Public: true})
	for n := 1; n <= maxPeople+50; n++ {
		w.in(n)
		w.do(n, Act{Do: Leave}, "")
	}
	if n := len(w.people); n > maxPeople {
		t.Errorf("%d people", n)
	}
}

// Many people at once doing everything, while who hosts sends them away: never more than six, nobody stuck. For -race too.
func TestManyAtOnce(t *testing.T) {
	h, err := New(Config{ID: id(boss), Settings: Settings{Name: "x", Public: true, Reserved: 1},
		Who: func(s string) (bool, bool) { return s < id(5), s < id(5) }, Out: func(string, string) {}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithTimeout(context.Background(), 700*time.Millisecond)
	defer stop()
	var wg sync.WaitGroup
	for n := 1; n <= 16; n++ {
		wg.Go(func() {
			var m Mark
			for i := 0; ctx.Err() == nil; i++ {
				h.Join(id(n), Profile{Name: "x"}, at(n), "")
				c, cancel := context.WithTimeout(ctx, 5*time.Millisecond)
				u := h.Poll(c, id(n), m)
				cancel()
				if m = u.Mark; u.View != nil && len(u.View.Members) > Seats {
					t.Errorf("%d inside", len(u.View.Members))
				}
				h.Do(id(n), Act{Do: []string{Say, Ready, Leave, Kick, Report}[i%5], Text: "oi", On: true, ID: id(n + 1), Link: &Link{Ping: i}})
				time.Sleep(time.Millisecond)
			}
		})
	}
	wg.Go(func() {
		for i := 0; ctx.Err() == nil; i++ {
			h.Do(id(boss), Act{Do: []string{Mute, MakeHelp, Lock, MakeHeir}[i%4], ID: id(i%16 + 1), On: i%8 < 4})
			h.Card()
			h.Inside(at(i % 16))
			time.Sleep(time.Millisecond)
		}
	})
	wg.Wait()
	done := make(chan Update)
	last := h.Poll(ctx, id(boss), Mark{}).Mark
	go func() { done <- h.Poll(context.Background(), id(boss), last) }()
	h.Close()
	select {
	case u := <-done:
		if u.Answer.Why != WhyClosed {
			t.Error(u.Answer)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("still waiting after closing")
	}
}

func FuzzClean(f *testing.F) {
	for _, s := range []string{"", "Ana", " a  b ", "\u202eabc", "e\u0301\u0301\u0301\u0301", "\u3164", "\xff\xfe", strings.Repeat("a ", 90)} {
		f.Add(s, 16)
	}
	f.Fuzz(func(t *testing.T, s string, most int) {
		most = max(1, min(most, 300))
		c := Clean(s, most)
		if !utf8.ValidString(c) || utf8.RuneCountInString(c) > most || strings.TrimSpace(c) != c || strings.Contains(c, "  ") {
			t.Fatalf("%q -> %q", s, c)
		}
		for _, r := range c {
			if !unicode.IsGraphic(r) {
				t.Fatalf("%q kept %U", s, r)
			}
		}
		if Clean(c, most) != c {
			t.Fatalf("%q changes again", c)
		}
	})
}

// Somebody who was inside opens the server again: the same people come back without a yes, and nobody new does while the
// password is not set.
func TestTake(t *testing.T) {
	old := open(t, Settings{Welcome: "oi", Password: secret("segredo"), Reserved: 2})
	old.friends[id(1)] = true
	for _, n := range []int{1, 2, 3} {
		if a := old.join(n, PasswordKey("segredo", id(boss))); a.State != In {
			t.Fatal(a)
		}
	}
	old.do(boss, Act{Do: MakeHelp, ID: id(2), On: true}, "")
	old.do(boss, Act{Do: Mute, ID: id(3), On: true}, "")
	old.do(boss, Act{Do: Kick, ID: id(1)}, "")
	old.Match(id(2), map[string]int{id(2): 7})
	if got := old.Unwelcome(); len(got) != 1 || got[0] != id(1) {
		t.Error(got)
	}
	old.pass(kickedFor+time.Second, 2, 3)
	if got := old.Unwelcome(); len(got) != 0 {
		t.Error(got)
	}
	v := old.look(2).View
	h, err := Take(Config{ID: id(2), Me: Profile{Name: "Novo"}, Now: old.clock, Barred: func(x string) bool { return x == id(9) }}, v)
	if err != nil {
		t.Fatal(err)
	}
	w := &world{Hub: h, t: t}
	w.in(3, boss)
	if a := w.join(4); a.Why != WhyLocked {
		t.Error("somebody new:", a)
	}
	if m := w.look(2).View.Members[1]; m.Role != Member || !m.Muted {
		t.Errorf("%+v", m)
	}
	n := w.look(2).View
	if !n.Server.Owes || !n.Server.Locked || n.Server.Public || n.Server.Welcome != "oi" || n.Matches != 1 || len(n.Score) != 1 || n.Score[0].Wins != 1 || !n.Members[1].Muted || h.Card().Public {
		t.Errorf("%+v", n)
	}
	if ev := w.look(3).Events; len(ev) == 0 || ev[0].Kind != EvTook || ev[0].From != id(2) {
		t.Error(ev)
	}
	w.do(2, Act{Do: Lock}, ErrNeedsPassword)
	w.do(2, Act{Do: Change, Settings: &Settings{Name: "Outra", Public: true}}, ErrNeedsPassword)
	w.do(2, Act{Do: Change, Settings: &Settings{Name: "Outra", Locked: true}}, "")
	w.do(2, Act{Do: Change, Settings: &Settings{Name: "Outra", Password: secret("novo"), Locked: true}}, "")
	if s := w.look(2).View.Server; s.Owes || s.Locked || !s.Password {
		t.Errorf("%+v", s)
	}
	if a := w.join(4); a.State != Password {
		t.Error(a)
	}
	if a := w.join(4, PasswordKey("novo", id(2))); a.State != In {
		t.Error(a)
	}
}

// Whatever the old host chose, nobody new finds a server that was taken over until its new host says so. Who was inside
// comes and goes, unless they are sent out.
func TestTakePublic(t *testing.T) {
	old := open(t, Settings{Public: true})
	for n := 1; n <= 4; n++ {
		old.in(n)
	}
	old.do(boss, Act{Do: MakeHelp, ID: id(2), On: true}, "")
	old.do(boss, Act{Do: MakeHelp, ID: id(3), On: true}, "")
	h, err := Take(Config{ID: id(1), Now: old.clock, Who: func(x string) (bool, bool) { return x == id(3), x == id(3) }}, old.look(1).View)
	if err != nil {
		t.Fatal(err)
	}
	w := &world{Hub: h, t: t}
	w.in(2, 3, 4)
	roles := map[string]string{}
	v := w.look(1).View
	for _, m := range v.Members {
		roles[m.ID] = m.Role
	}
	if s := v.Server; s.Public || !s.Locked || !s.Owes || h.Card().Public || roles[id(2)] != Member || roles[id(3)] != Helper {
		t.Errorf("%+v %v", v.Server, roles)
	}
	if a := w.join(5); a.Why != WhyLocked {
		t.Error("somebody new:", a)
	}
	w.do(2, Act{Do: Leave}, "")
	if a := h.Knock(id(2), Profile{Name: "x"}, nil); a.State != Come {
		t.Error("the way back:", a)
	}
	w.in(2)
	w.do(1, Act{Do: Kick, ID: id(4)}, "")
	old.pass(kickedFor+time.Second, 1, 2, 3)
	if a := w.join(4); a.Why != WhyLocked {
		t.Error("sent out, and back:", a)
	}
	w.do(1, Act{Do: Change, Settings: &Settings{Name: "Minha", Public: true, Confirm: true, Password: secret("")}}, "")
	if s := w.look(1).View.Server; !s.Public || s.Locked || s.Owes || !h.Card().Public {
		t.Errorf("%+v", s)
	}
	if a := w.join(5); a.State != Waiting {
		t.Error(a)
	}
}

// What the host asks for now is also for who was already waiting: nobody gets in without the yes or the password.
func TestChangeSiftsWhoWaits(t *testing.T) {
	w := open(t, Settings{Public: true, Confirm: true})
	w.join(1)
	w.join(2)
	w.state(1, Waiting)
	private := Settings{Name: "x", Password: secret("segredo123")}
	w.do(boss, Act{Do: Change, Settings: &private}, "")
	w.state(1, Out)
	if a := w.join(1); a.State != Password {
		t.Errorf("%+v", a)
	}
	if a := w.join(1, PasswordKey("segredo123", id(boss))); a.State != In {
		t.Errorf("%+v", a)
	}

	w = open(t, Settings{Public: true})
	w.in(1, 2, 3, 4, 5)
	w.known[id(7)] = true
	w.join(6)
	w.join(7)
	w.state(6, Queue)
	w.do(boss, Act{Do: Change, Settings: &Settings{Name: "x", Public: true, Confirm: true}}, "")
	w.state(6, Waiting)
	w.state(7, Queue)
	w.do(1, Act{Do: Leave}, "")
	w.state(6, Waiting)
	w.state(7, In)
	w.do(boss, Act{Do: Accept, ID: id(6)}, "")
	w.state(6, Queue)
	w.do(boss, Act{Do: Change, Settings: &Settings{Name: "y", Public: true, Confirm: true}}, "") // a yes is kept
	w.state(6, Queue)
}

// Who becomes a friend with the server open is one from then on.
func TestAgain(t *testing.T) {
	w := open(t, Settings{Public: true, Reserved: 1})
	w.in(1, 2, 3, 4) // the last seat is kept
	w.join(5)
	w.state(5, Queue)
	w.known[id(5)], w.friends[id(5)] = true, true
	w.Again()
	w.state(5, In)

	w = open(t, Settings{Public: true, Reserved: 1})
	w.in(1, 2, 3, 4)
	w.join(5)
	w.known[id(1)], w.friends[id(1)] = true, true // already inside: the kept seat is taken, and the free one is for anybody
	w.Again()
	w.state(5, In)
}

func TestAllReadyOncePerWhile(t *testing.T) {
	w := open(t, Settings{Public: true})
	w.in(1)
	w.do(1, Act{Do: Say, Text: "oi"}, "")
	for i := range 2000 {
		w.mu.Lock()
		w.now = w.now.Add(500 * time.Millisecond)
		w.mu.Unlock()
		w.do(1, Act{Do: Ready, On: i%2 == 0}, "")
	}
	n := 0
	for _, k := range kinds(w.look(boss).Events) {
		if k == EvAllReady {
			n++
		}
	}
	if n < 2 || n > 1000/15+1 || !slices.Contains(kinds(w.look(boss).Events), EvChat) {
		t.Error(n, "times, and the chat may be gone")
	}
	w.do(1, Act{Do: Ready, On: true}, "") // not lost, only late
	w.pass(20*time.Second, 1)
	all := kinds(w.look(boss).Events)
	if all[len(all)-1] != EvAllReady {
		t.Error("never told:", all[len(all)-3:])
	}
}

func TestKickEndsHelper(t *testing.T) {
	w := open(t, Settings{Public: true})
	w.in(1)
	w.do(boss, Act{Do: MakeHelp, ID: id(1), On: true}, "")
	w.do(boss, Act{Do: Kick, ID: id(1)}, "")
	w.pass(kickedFor + time.Second)
	w.in(1)
	if r := w.look(1).View.Role; r != Member {
		t.Error("sent out, and back as", r)
	}
}

func TestTidyDropsNumbersNearTheEnd(t *testing.T) {
	u := Update{Events: []Event{{ID: 1, Kind: EvChat}, {ID: 1<<64 - 1, Kind: EvChat}, {ID: 2, Kind: EvChat}}}
	u.Tidy()
	if len(u.Events) != 2 || u.Events[1].ID != 2 {
		t.Errorf("%+v", u.Events)
	}
}
