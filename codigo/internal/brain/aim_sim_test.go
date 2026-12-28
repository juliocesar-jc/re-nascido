package brain

import (
	"math"
	"math/rand/v2"
	"testing"

	"renascido/internal/nav"
)

// levelConfig is what the launcher stores for each difficulty (internal/panel presets).
func levelConfig(level int) Config {
	c := Defaults()
	type p struct {
		miss, spread, fire float64
		burst              int
		pause, react       float64
		rng, track, lead   float64
		memory             float64
	}
	v := []p{
		{.55, .85, 4.5, 5, 1.3, .85, 28, 8, .08, 1.2},
		{.25, .42, 6.5, 9, .65, .50, 28, 18, .18, 2.5},
		{.05, .22, 8.5, 11, .38, .28, 30, 28, .25, 4.0},
		{.03, .16, 9.2, 11, .25, .22, 36, 34, .29, 4.8},
	}[level]
	c.MissChance, c.Spread, c.FireRate = v.miss, v.spread, v.fire
	c.Burst = [2]int{max(1, v.burst/2), v.burst}
	c.BurstPause = [2]float64{v.pause, float64(int(v.pause*25+0.5)) / 10}
	c.Reaction = [2]float64{v.react, v.react + .4}
	c.ShootRange, c.AimTrack, c.Lead, c.Memory, c.AILevel = v.rng, v.track, v.lead, v.memory, level
	return c
}

// A simulated person to shoot at: where they are at time t.
type mover func(t float64) (x, z float64)

func movers(dist float64, r *rand.Rand) map[string]mover {
	// side to side, changing direction every lo..hi seconds, at v m/s
	zig := func(v, lo, hi float64) mover {
		var ts, zs []float64
		t, z, dir := 0.0, 0.0, 1.0
		for t < 120 {
			ts, zs = append(ts, t), append(zs, z)
			d := lo + r.Float64()*(hi-lo)
			z += dir * v * d
			t += d
			if math.Abs(z) > 6 || r.Float64() < 0.75 {
				dir = -dir
			}
		}
		ts, zs = append(ts, t), append(zs, z)
		return func(t float64) (float64, float64) {
			i := 0
			for i+2 < len(ts) && ts[i+1] <= t {
				i++
			}
			return dist, zs[i] + (zs[i+1]-zs[i])*(t-ts[i])/(ts[i+1]-ts[i])
		}
	}
	return map[string]mover{
		"parado":     func(float64) (float64, float64) { return dist, 0 },
		"de lado":    zig(3.9, 0.6, 1.4),
		"correndo":   zig(5.0, 1.2, 2.4),
		"ziguezague": zig(3.9, 0.22, 0.5),
		"andando":    zig(1.8, 0.8, 1.6),
	}
}

type aimResult struct{ shots, hits int }

// shootAt runs one bot against one mover for secs seconds: the bot sees a position that is refreshed every 100 ms,
// as the tracker gives it, and each shot is judged against where the person really is when it lands.
func shootAt(cfg Config, m mover, secs float64) aimResult {
	Reset()
	b := New(cfg, nil)
	b.Reset()
	b.pos = &nav.Vec{0, 0, 0}
	res := nav.Vec{0, 0, 0}
	const dt = 1.0 / 80
	var out aimResult
	sx, sz := m(0)
	nextRead := 0.0
	for now := dt; now < secs; now += dt {
		if now >= nextRead {
			sx, sz = m(now)
			nextRead += 0.1
		}
		b.losT, b.LOS = now, true
		act := b.Step(now, dt, Host{X: sx, Z: sz}, &res)
		if act.Pos != nil {
			res = *act.Pos
		}
		if !act.Shot || act.Aim == nil {
			continue
		}
		out.shots++
		tx, tz := m(now + shotDelay)
		a, e := act.Aim[0], act.Aim[1]
		dx, dz := a[0]-e[0], a[2]-e[2]
		l := math.Hypot(dx, dz)
		if l < 0.01 {
			continue
		}
		dx, dz = dx/l, dz/l
		wx, wz := tx-e[0], tz-e[2]
		along := wx*dx + wz*dz
		side := math.Abs(wx*dz - wz*dx)
		y := e[1] + (a[1]-e[1])*along/l
		if along > 0 && side < 0.25 && y > 0.15 && y < 1.75 {
			out.hits++
		}
	}
	return out
}

func TestAimSimulation(t *testing.T) {
	names := []string{"Fácil", "Médio", "Difícil", "Pesadelo"}
	order := []string{"parado", "andando", "de lado", "correndo", "ziguezague"}
	for _, dist := range []float64{8, 16, 26} {
		for level := 0; level < 4; level++ {
			line := ""
			for _, k := range order {
				var sum aimResult
				for seed := uint64(1); seed <= 6; seed++ {
					r := shootAt(levelConfig(level), movers(dist, rand.New(rand.NewPCG(seed, 7)))[k], 60)
					sum.shots += r.shots
					sum.hits += r.hits
				}
				pct := 0.0
				if sum.shots > 0 {
					pct = 100 * float64(sum.hits) / float64(sum.shots)
				}
				line += k + " " + f1(pct) + "% (" + f1(float64(sum.hits)/360) + "/s)  "
			}
			t.Logf("%2.0f m %-8s %s", dist, names[level], line)
		}
	}
}

func f1(v float64) string {
	n := int(math.Round(v * 10))
	return itoa(n/10) + "." + itoa(n%10)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}
