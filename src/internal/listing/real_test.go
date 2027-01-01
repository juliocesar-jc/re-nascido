package listing

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"renascido/internal/direct"
)

// The real public board. Off unless RENASCIDO_REAL_DHT says how many servers to announce from this PC (6 is enough). Each
// has its own socket and shares nothing with who lists. Every run has a space of its own, never the public one.
func TestReal(t *testing.T) {
	n, _ := strconv.Atoi(os.Getenv("RENASCIDO_REAL_DHT"))
	if n < 1 || n > 30 {
		t.Skip("RENASCIDO_REAL_DHT is not set")
	}
	s := Space(fmt.Sprint("test ", rand.Uint64()))
	dht := func() *direct.DHT {
		d, err := direct.NewDHT(direct.Bootstrap)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(d.Close)
		return d
	}
	list := func(what string, known []ed25519.PublicKey, each func(Card)) Listed {
		began, first := time.Now(), time.Duration(0)
		l := List(t.Context(), dht(), s, known, func(c Card) {
			if first == 0 {
				first = time.Since(began)
			}
			if each != nil {
				each(c)
			}
		})
		t.Logf("%s: %d of %d, %d slots, %d broken; first after %.1f s, all in %.1f s", what, len(l.Cards), n, l.Slots, l.Broken, first.Seconds(), time.Since(began).Seconds())
		return l
	}
	list("nobody yet", nil, nil)

	type one struct {
		stop  func()
		over  chan struct{}
		began time.Time
		board *cut
	}
	var (
		mu    sync.Mutex
		all   []*one
		known []ed25519.PublicKey
		said  = make(chan time.Duration, 100)
	)
	for i := range n {
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		o := &one{stop, make(chan struct{}), time.Now(), &cut{Board: dht()}}
		key := newKey()
		all, known = append(all, o), append(known, public(key))
		go func() {
			defer close(o.over)
			err := Announce(ctx, o.board, s, key, func() Card { return aCard(fmt.Sprint("Test ", i)) }, nil, func(in bool) {
				if in {
					said <- time.Since(o.began)
				} else if ctx.Err() == nil {
					t.Log("a server fell out of the list")
				}
			})
			if err != nil {
				t.Error(err)
			}
		}()
	}
	// one list after another, until all are there
	visible := map[string]float64{}
	for end := time.Now().Add(2 * time.Minute); len(visible) < n && time.Now().Before(end); {
		List(t.Context(), dht(), s, nil, func(c Card) {
			mu.Lock()
			defer mu.Unlock()
			if visible[c.Name] == 0 {
				visible[c.Name] = time.Since(all[0].began).Seconds()
			}
		})
	}
	t.Logf("seconds until another client saw each: %.1f", sorted(visible))
	for len(said) > 0 {
		t.Logf("a host was told it is in the list after %.1f s", (<-said).Seconds())
	}
	list("list, hosts known", known, nil)
	for i := range 3 {
		if l := list(fmt.Sprint("list ", i+1), nil, nil); len(l.Cards) < n*8/10 {
			t.Error("too few")
		}
	}

	if os.Getenv("RENASCIDO_REAL_LONG") != "" {
		vandal := dht()
		var wg sync.WaitGroup
		took := make([]int, levels[0])
		for i := range took {
			wg.Go(func() { took[i] = vandal.Put(t.Context(), s.slot(dayOf(time.Now()), i), []byte("rubbish")) })
		}
		wg.Wait()
		t.Log("wrote over the first level; computers that took each:", took)
		list("written over", nil, nil)
		list("written over, hosts known", known, nil)
		time.Sleep(refresh + 40*time.Second)
		list("one refresh later", nil, nil)
	}

	// one is cut off, the others say goodbye
	all[0].board.off.Store(true)
	cutAt := time.Now()
	for _, o := range all {
		o.stop()
	}
	for _, o := range all {
		<-o.over
	}
	t.Logf("all said goodbye in %.1f s", time.Since(cutAt).Seconds())
	if l := list("after closing (one was cut off)", known, nil); len(l.Cards) > 1 {
		t.Error("closed servers are still listed")
	}
	if os.Getenv("RENASCIDO_REAL_LONG") != "" {
		time.Sleep(lasts - time.Since(cutAt))
		if l := list("10 minutes after", known, nil); len(l.Cards) > 0 {
			t.Error("the one that was cut off is still listed")
		}
	}
}

func sorted(m map[string]float64) (r []float64) {
	for _, v := range m {
		r = append(r, v)
	}
	slices.Sort(r)
	return r
}
