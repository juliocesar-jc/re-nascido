package takeover

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"renascido/internal/direct"
)

// The real thing: six processes on this PC, the public board, the public STUN servers, and a web server in place of the
// game's behind the tunnel. The links themselves stay inside this PC or its house. It takes minutes and needs internet, so it
// only runs when asked: RN_TAKEOVER_PUBLIC = crash (the host is killed), two (the first successor too) or leave (the host
// says it leaves).
const (
	publicEnv = "RN_TAKEOVER_PUBLIC"
	personEnv = "RN_TAKEOVER_PERSON" // number and secret, for the processes this test starts
	webPort   = 15080
	gamePort  = 15070
	people    = 6
)

func TestPublic(t *testing.T) {
	how := os.Getenv(publicEnv)
	if how == "" || os.Getenv(personEnv) != "" {
		t.Skip("set " + publicEnv)
	}
	type said struct {
		who  int
		what string
		at   time.Time
	}
	out := make(chan said, 1000)
	secret := hex.EncodeToString(random(16))
	cmds := make([]*exec.Cmd, people)
	ins := make([]io.WriteCloser, people)
	for i := range people {
		c := exec.Command(os.Args[0], "-test.run=^TestPublicPerson$", "-test.v")
		c.Env = append(os.Environ(), personEnv+"="+strconv.Itoa(i)+" "+secret)
		r, _ := c.StdoutPipe()
		ins[i], _ = c.StdinPipe()
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		cmds[i] = c
		defer func() { c.Process.Kill(); c.Wait() }()
		go func() {
			for s := bufio.NewScanner(r); s.Scan(); {
				if w, ok := strings.CutPrefix(s.Text(), "SAY "); ok {
					out <- said{i, w, time.Now()}
				}
			}
		}()
	}
	began := time.Now()
	wait := func(limit time.Duration, n int, prefix string, not ...int) map[int]said {
		got := map[int]said{}
		for end := time.After(limit); len(got) < n; {
			select {
			case s := <-out:
				t.Logf("%6.1f s  P%d %s", s.at.Sub(began).Seconds(), s.who, s.what)
				if strings.HasPrefix(s.what, prefix) {
					got[s.who] = s
				}
			case <-end:
				t.Fatalf("only %d of %d: %s", len(got), n, prefix)
			}
		}
		return got
	}
	plan := wait(3*time.Minute, people, "plan ")
	first, _ := strconv.Atoi(strings.TrimPrefix(plan[0].what, "plan P"))
	began = time.Now()
	left := people - 1
	switch how {
	case "leave":
		io.WriteString(ins[0], "leave\n")
	case "two":
		cmds[first].Process.Kill()
		left--
		fallthrough
	default:
		cmds[0].Process.Kill()
	}
	got := wait(4*time.Minute, left, "plays on ")
	last, on := time.Duration(0), ""
	for _, s := range got {
		if on == "" {
			on = s.what
		}
		if s.what != on {
			t.Error("not all in the same place:", on, s.what)
		}
		last = max(last, s.at.Sub(began))
	}
	if on == "plays on P0" || how == "two" && on == fmt.Sprintf("plays on P%d", first) {
		t.Error(on)
	}
	t.Logf("RESULT %s: all %d %s after %.1f s", how, left, on, last.Seconds())
}

// TestPublicPerson is one launcher.
func TestPublicPerson(t *testing.T) {
	who, secret, _ := strings.Cut(os.Getenv(personEnv), " ")
	n, err := strconv.Atoi(who)
	if err != nil {
		t.Skip("only for TestPublic")
	}
	say := func(f string, a ...any) { fmt.Printf("\nSAY "+f+"\n", a...) }
	die := func(err error) { say("failed: %v", err); os.Exit(1) }
	name := func(i int) string { return fmt.Sprintf("P%d", i) }
	var (
		ctx    = context.Background()
		inside = fmt.Sprintf("127.77.%d.1", n+1) // of the server here
		game   = fmt.Sprintf("127.78.%d.1", n+1) // where the game here looks for one
		byLink = map[*direct.Link]*direct.Tunnel{}
		seat   = 1
		leave  = make(chan bool, 1)
	)
	key := func(i int) ed25519.PrivateKey {
		h := sha256.Sum256([]byte(secret + "key" + name(i)))
		return ed25519.NewKeyFromSeed(h[:])
	}
	names := func(id string) string {
		for i := range people {
			if (signs{key(i)}).ID() == id {
				return name(i)
			}
		}
		return "nobody"
	}
	me := key(n)
	p := &Person{Me: signs{me}}
	link := func(host bool) (*direct.Link, direct.NAT, error) {
		l, err := direct.New(direct.Options{Host: host})
		if err != nil {
			return nil, direct.NAT{}, err
		}
		_, nat := l.Find(ctx, direct.Servers)
		return l, nat, nil
	}
	p.Side = func(host bool) direct.Side {
		return direct.Side{Name: name(n), Me: me, Board: func() (*direct.DHT, error) { return direct.NewDHT(direct.Bootstrap) },
			Link: func(context.Context) (*direct.Link, error) { l, _, err := link(host); return l, err }}
	}
	lock := make(chan bool, 1)
	p.Prepare = func(l *direct.Link, host bool, _ string) error {
		lock <- true
		defer func() { <-lock }()
		go func() {
			select {
			case <-l.Connected():
				l.Reunite(ctx, direct.Bootstrap)
			case <-l.Done():
			}
		}()
		if host {
			seat++
			direct.Serve(l, inside, webPort, gamePort, fmt.Sprintf("127.77.%d.%d", n+1, seat))
			return nil
		}
		byLink[l] = direct.OfferLater(l)
		return nil
	}
	was := time.Now()
	p.Say = func(d Do, id string) {
		to := ""
		if id != "" {
			to = " and looks for " + names(id)
		}
		say("is now %s%s", [...]string{"at rest", "waiting", "looking", "gathering", "the host", "lost"}[d], to)
	}
	p.JoinAt = func(ctx context.Context, m *direct.Meeting, s direct.Side, prepare func(*direct.Link) error, news func(direct.Found, bool)) (*direct.Link, error) {
		to, began := names(s.Expect), time.Now()
		l, err := m.Join(ctx, s, prepare, func(f direct.Found, yes bool) {
			say("  found %s after %.1f s, accepted %v", to, time.Since(began).Seconds(), yes)
			news(f, yes)
		})
		say("  the search for %s ended after %.1f s: %v", to, time.Since(began).Seconds(), err)
		return l, err
	}
	p.HostAt = func(ctx context.Context, m *direct.Meeting, s direct.Side, ready func(), came func(*direct.Request)) error {
		began := time.Now()
		err := m.Host(ctx, s, func() { say("  a place is ready after %.1f s", time.Since(began).Seconds()) }, func(r *direct.Request) {
			say("  hears %s after %.1f s", names(r.ID), time.Since(began).Seconds())
			came(r)
		})
		say("  a place closed after %.1f s: %v", time.Since(began).Seconds(), err)
		return err
	}
	first, nat, err := link(n == 0)
	if err != nil {
		die(err)
	}
	first.Close()
	p.Net = func() Net { return NetOf(nat) }
	if err := p.Ready(); err != nil {
		die(err)
	}
	serve := func() {
		l, err := net.Listen("tcp4", fmt.Sprintf("%s:%d", inside, webPort))
		if err != nil {
			die(err)
		}
		go http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, name(n)) }))
	}
	// plays asks the server for its name by the way the game takes.
	plays := func(l *direct.Link) {
		lock <- true
		t := byLink[l]
		<-lock
		err := t.Listen(game, webPort, gamePort)
		for end := time.Now().Add(5 * time.Second); err != nil && time.Now().Before(end); { // the tunnel of before is still closing
			time.Sleep(100 * time.Millisecond)
			err = t.Listen(game, webPort, gamePort)
		}
		if err != nil {
			die(err)
		}
		c := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
		for range 20 {
			r, err := c.Get(fmt.Sprintf("http://%s:%d/", game, webPort))
			if err == nil {
				b, _ := io.ReadAll(r.Body)
				r.Body.Close()
				say("plays on %s", b)
				return
			}
			time.Sleep(200 * time.Millisecond)
		}
		say("does not reach the server")
	}
	at := func(i int) *direct.Meeting { return direct.SecretMeeting([]byte(secret + name(i))) }
	var (
		group *Group
		guest *Guest
	)
	go func() {
		if s := bufio.NewScanner(os.Stdin); s.Scan() && n == 0 {
			leave <- true
			return
		}
		os.Exit(0) // the test is gone
	}()
	if n == 0 {
		serve()
		group = p.NewGroup()
		for i := 1; i < people; i++ {
			go func() {
				c, stop := context.WithCancel(ctx)
				defer stop()
				err := at(i).Host(c, p.Side(true), func() { say("invites %s", name(i)) }, func(r *direct.Request) {
					say("hears %s", r.Name)
					p.Prepare(r.Link, true, r.ID)
					line := Wire(r.Link)
					group.Add(r.ID, line)
					r.Accept()
					go welcome(ctx, r, line)
				})
				say("stopped inviting %s: %v", name(i), err)
			}()
		}
		go func() {
			hosted := group
			<-leave
			hosted.Close(true)
			os.Exit(0)
		}()
		for len(group.Plan().Members) < people {
			time.Sleep(100 * time.Millisecond)
		}
	} else {
		var line *Line
		host := ""
		for line == nil {
			l, err := at(n).Join(ctx, p.Side(false), func(l *direct.Link) error {
				err := p.Prepare(l, false, "")
				line = Wire(l)
				return err
			}, func(f direct.Found, accepted bool) { host = f.ID; say("found %s, accepted %v", f.Name, accepted) })
			if err != nil {
				say("did not get in: %v", err)
				line = nil
				continue
			}
			plays(l)
		}
		guest = p.Join(host, line)
		for guest.Plan() == nil || len(guest.Plan().Members) < people {
			time.Sleep(100 * time.Millisecond)
		}
	}
	plan := group.orGuest(guest)
	say("plan %s", names(plan.Next[0]))
	for time.Since(was) < 10*time.Minute {
		var r Result
		if group != nil {
			r = group.Watch(ctx)
		} else {
			r = guest.Watch(ctx)
		}
		group, guest = r.Group, r.Guest
		switch r.Why {
		case TookOver:
			serve()
			say("plays on %s", name(n))
		case Moved:
			plays(guest.Line().Link)
		default:
			say("over: %s", r.Why)
			return
		}
	}
}

func (g *Group) orGuest(o *Guest) *Plan {
	if g != nil {
		return g.Plan()
	}
	return o.Plan()
}
