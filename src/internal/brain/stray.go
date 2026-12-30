package brain

import (
	"math"

	"renascido/internal/nav"
)

// A creature's blow can throw a body to where the grid has no floor: onto a counter, behind a rail. No path leads out of
// there and no direction counts as safe, so the bot stood where it had landed for the rest of its life (two minutes in a
// match on the police station), and whoever was after it stood still as well, for no path led there either.

const (
	noWayAfter = 3.0  // s with nobody in sight and no path to its target before a bot leaves the target alone
	noWayLook  = 0.75 // s between two looks for a path
	noWayFor   = 10.0 // s
	strayTry   = 1.2  // s in one direction before it tries another, if it is getting nowhere
	strayFar   = 15.0 // m
	ledge      = 60   // nodes (15 square metres): a part of the grid smaller than this is no place to be
)

type strayState struct {
	body   nav.Vec  // where the game has the body: what the bot asks for runs ahead of it, through walls
	good   *nav.Vec // the last place on the grid,
	home   nav.Area // the part of it that is,
	in     *nav.Map // and the map
	on     bool     // it is on its way back
	way    int      // the direction it is trying,
	yaw    float64  // which way that is,
	twice  bool     // it went on in it for a second time,
	until  float64  // until when,
	from   nav.Vec  // and where it began
	stood  nav.Vec  // where the body has been
	since  float64  // since when
	looked float64
	lost   float64 // since when no path leads to its target (0 = one does)
	asked  float64
}

// strayWays are the directions a stray body tries, from the straight one.
var strayWays = []float64{0, .8, -.8, 1.6, -1.6, 2.4, -2.4, math.Pi}

// Idle is for how long the body has stayed on one spot.
func (b *Brain) Idle(now float64) float64 {
	if b.stray.since == 0 {
		return 0
	}
	return now - b.stray.since
}

// will tells whether a part of the grid will do for this bot: one of some size, and not smaller than the one it was
// thrown out of. From a gallery down to the hall is fine, from the hall up to a ledge is not.
func (b *Brain) will(a nav.Area) bool {
	s := &b.stray
	return a.Size >= ledge && (s.in != b.Map || a.ID == s.home.ID || a.Size >= s.home.Size)
}

// standing keeps count of it, and of the last good place.
func (b *Brain) standing(now float64, resolved *nav.Vec) {
	s := &b.stray
	if s.body = *b.pos; resolved != nil {
		s.body = *resolved
	}
	if s.since == 0 || dist2(s.body[0], s.body[2], s.stood[0], s.stood[2]) > 0.7 {
		s.stood, s.since = s.body, now
	}
	if now-s.looked > 0.3 && b.Map != nil {
		if a := b.Map.Area(s.body); b.will(a) {
			p := s.body
			s.good, s.home, s.in = &p, a, b.Map
			s.looked, s.on, s.way, s.until = now, false, 0, 0
		}
	}
}

// backToTheMap walks a stray body straight to the grid, and round what is in the way. started is where the tick began and
// moving whether the bot already goes somewhere, which counts for nothing if the body does not follow. It returns moving.
func (b *Brain) backToTheMap(now, dt, speed float64, started nav.Vec, moving bool) bool {
	s := &b.stray
	at := s.body
	if b.Rooted || b.rollT0 != nil || moving && !s.on && b.Idle(now) < strayTry || b.Map == nil || b.LOS && !b.Melee || b.will(b.Map.Area(at)) {
		return moving // or it can fight from there
	}
	to := s.good
	if to == nil || dist2(to[0], to[2], at[0], at[2]) > strayFar || dist2(to[0], to[2], at[0], at[2]) < 0.5 {
		p, ok := b.Map.Nearest(at, 1.5, strayFar, b.will)
		if !ok {
			return moving
		}
		s.good, to = &p, &p
	}
	if now >= s.until {
		switch {
		case !s.on:
			s.way, s.twice = 0, false
		case dist2(at[0], at[2], s.from[0], s.from[2]) < 1.5: // something is in the way
			s.way, s.twice = s.way+1, false
		case s.way > 0 && !s.twice: // well clear of it first
			s.twice = true
		default:
			s.way, s.twice = 0, false // round it: straight on again
		}
		s.on, s.until, s.from = true, now+strayTry, at
		if !s.twice {
			s.yaw = wrap(yawTo(to[0]-at[0], to[2]-at[2]) + strayWays[s.way%len(strayWays)])
		}
	}
	yaw := s.yaw
	b.State, b.path = "back", nil
	if b.pos[0], b.pos[2] = started[0], started[2]; dist2(at[0], at[2], b.pos[0], b.pos[2]) > 0.8 {
		b.pos[0], b.pos[2] = at[0], at[2] // it did not follow: the next direction begins at the body
	}
	b.stepTo(b.pos[0]+math.Sin(yaw), b.pos[2]+math.Cos(yaw), dt, speed)
	b.moveYaw = yaw
	return true
}

// noWay leaves a target alone that no path leads to.
func (b *Brain) noWay(now float64, at nav.Vec) {
	s := &b.stray
	if b.LOS || b.Errand != nil || b.Map == nil {
		s.lost = 0
		return
	}
	if b.Rooted || now-s.asked < noWayLook {
		return
	}
	s.asked = now
	if !b.will(b.Map.Area(s.body)) || len(b.Map.Path(s.body, at)) > 0 {
		s.lost = 0
		return
	}
	if s.lost == 0 {
		s.lost = now
	}
	if now-s.lost < noWayAfter {
		return
	}
	s.lost = 0
	if x, ok := b.seen[b.target]; ok {
		x.noWay = now + noWayFor
		b.seen[b.target] = x
	}
	if b.visit.slot == b.target {
		b.endVisit(now + visitRest)
	}
	b.nextChoice = 0
}
