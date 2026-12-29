package lobby

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"sort"
)

const (
	ticketLifetime = 120.0 // seconds a search stays queued
	joinLifetime   = 60.0  // seconds matched players have to join and start signaling
	ticketKeep     = 300.0 // seconds a finished ticket is kept after it would have expired
)

// Ticket states.
const (
	ticketQueued   = "queued"
	ticketOffered  = "offered"
	ticketCanceled = "canceled"
	ticketExpired  = "expired"
	ticketFailed   = "failed"
)

// Ticket is a matchmaking search.
type Ticket struct {
	ID, Owner, Ruleset string
	Request            map[string]any
	Order              int // submission order; earlier tickets are matched first
	Expires            float64
	Sequence           int
	State              string
	SessionID, OfferID string
}

func (t *Ticket) active() bool { return t.State == ticketQueued || t.State == ticketOffered }

func (t *Ticket) finished() bool {
	return t.State == ticketCanceled || t.State == ticketExpired || t.State == ticketFailed
}

func (t *Ticket) wire() map[string]any {
	return map[string]any{"matchmakingTicketSequenceNo": t.Sequence, "ticketId": t.ID,
		"rulesetName": t.Ruleset, "submitRetryWaitSeconds": 1}
}

func (l *Lobby) ticketEvent(t *Ticket, suffix string) {
	l.publish([]string{t.Owner}, "matchmaking:tickets:"+suffix, map[string]any{"tickets": []any{t.wire()}})
}

// failOffer withdraws the offer a ticket holds because its session ended.
func (l *Lobby) failOffer(t *Ticket) {
	t.State = ticketFailed
	t.Sequence++
	l.publish([]string{t.Owner}, "matchmaking:offers:failed",
		map[string]any{"offers": []any{map[string]any{"matchmakingOfferSequenceNo": 2, "offerId": t.OfferID}}})
	l.ticketEvent(t, "failed")
}

func (l *Lobby) activeTicket(account string) *Ticket {
	for _, t := range l.tickets {
		if t.Owner == account && t.active() {
			return t
		}
	}
	return nil
}

// submit starts a search. Re-sending the same request returns the existing ticket.
func (l *Lobby) submit(account string, req map[string]any) (map[string]any, error) {
	ruleset, err := reqStr(req, "rulesetName")
	if err != nil {
		return nil, err
	}
	players, ok := req["players"].([]any)
	if !ok || len(players) != 1 {
		return nil, apiErr(400, "You can only search for a match for yourself, one player at a time.")
	}
	if a, err := reqStr(players[0], "accountId"); err != nil || a != account {
		return nil, apiErr(400, "You can only search for a match for yourself, one player at a time.")
	}
	pa, _ := req["playarea"].(map[string]any)
	if _, ok := pa["regions"].([]any); !ok {
		return nil, apiErr(400, "Choose at least one region to search in.")
	}

	existing := l.activeTicket(account)
	// Searching again from a match already joined means that match is over.
	if existing != nil {
		if s, ok := l.sessions[existing.SessionID]; ok && s.Players[account] != nil {
			l.endSession(s)
			existing = nil
		}
	}
	if existing != nil {
		if !reflect.DeepEqual(existing.Request, req) {
			return nil, apiErr(409, "Stop your current search before changing its settings.")
		}
		return existing.wire(), nil
	}
	if l.inSession(account) {
		return nil, apiErr(409, "Leave your current match before searching for another.")
	}

	l.nextOrder++
	t := &Ticket{ID: newID(), Owner: account, Request: req, Ruleset: ruleset, Order: l.nextOrder,
		Expires: now() + ticketLifetime, Sequence: 1, State: ticketQueued}
	l.tickets[t.ID] = t
	l.queueChanged[ruleset] = now()
	l.ticketEvent(t, "submitted")
	logf("%s started matchmaking (ruleset %s, %d players per match)", account, ruleset, l.MatchPlayers)
	return t.wire(), nil
}

// cancel stops a search, and ends the match it was offered if any.
func (l *Lobby) cancel(account, tid string) (map[string]any, error) {
	t := l.tickets[tid]
	if t == nil || t.Owner != account {
		return nil, apiErr(404, "That search doesn't exist or has already ended.")
	}
	if t.finished() {
		return empty()
	}
	if s, ok := l.sessions[t.SessionID]; ok {
		l.endSession(s)
	}
	if t.State == ticketQueued {
		l.queueChanged[t.Ruleset] = now()
	}
	t.State = ticketCanceled
	t.Sequence++
	l.ticketEvent(t, "canceled")
	logf("%s stopped matchmaking", account)
	return empty()
}

// ---------------------------------------------------------------- matcher

// fingerprint is a ticket's request without the parts that may differ between players matched together
// (who they are, their attributes and their regions).
func fingerprint(t *Ticket) string {
	var c map[string]any
	b, _ := json.Marshal(t.Request)
	json.Unmarshal(b, &c)
	if ps, ok := c["players"].([]any); ok && len(ps) > 0 {
		if p, ok := ps[0].(map[string]any); ok {
			delete(p, "accountId")
			delete(p, "playerAttributes")
		}
	}
	if pa, ok := c["playarea"].(map[string]any); ok {
		delete(pa, "regions")
	}
	out, _ := json.Marshal(c) // map keys are sorted
	return string(out)
}

func regions(t *Ticket) map[string]bool {
	r := map[string]bool{}
	pa, _ := t.Request["playarea"].(map[string]any)
	rs, _ := pa["regions"].([]any)
	for _, x := range rs {
		if m, ok := x.(map[string]any); ok {
			r[fmt.Sprint(m["name"])] = true
		}
	}
	return r
}

// match turns queued tickets into offers, oldest first. With bots on, each person gets a match of their own
// filled with bots. Otherwise, and always while friends are invited, people with the same request and a region in
// common are grouped; a short group is offered only once the queue has been quiet for FillWait seconds. A group of
// friends starts as soon as everyone around is in it, and bots take the seats left when this PC's player is there
// (its game runs the match, and the bots find their way with the positions read from it). This PC's player,
// searching alone, gets a match with bots when no friend is around nor about to come, or after friendsWait.
func (l *Lobby) match() {
	var queue []*Ticket
	for _, t := range l.tickets {
		if t.State == ticketQueued && l.online(t.Owner) {
			queue = append(queue, t)
		}
	}
	sort.Slice(queue, func(i, j int) bool { return queue[i].Order < queue[j].Order })
	for _, first := range queue {
		if first.State != ticketQueued {
			continue
		}
		if l.Bots > 0 && l.Guests == 0 && !IsBot(first.Owner) {
			l.makeOffer([]*Ticket{first}, l.botsUpTo(l.MatchPlayers-1))
			continue
		}
		group, want := l.group(first, queue), l.MatchPlayers
		if l.Guests > 0 {
			want = l.awaited()
			// Alone in the search: with nobody about to come, or once a friend has stayed in the menu for friendsWait,
			// this PC's player plays against bots instead of waiting for nobody.
			if len(group) == 1 && first.Owner == HostAccount && l.Bots > 0 && (!l.expecting() || l.quiet(first.Ruleset) >= friendsWait) {
				l.makeOffer(group, l.botsUpTo(matchSeats-1))
				continue
			}
		}
		if len(group) < want && !l.fillTimeUp(first.Ruleset, len(group)) {
			continue
		}
		var extra []string
		if host := slices.IndexFunc(group, func(t *Ticket) bool { return t.Owner == HostAccount }); l.Guests > 0 && host >= 0 {
			group[0], group[host] = group[host], group[0] // the match runs on this PC, where the bots find their way
			extra = l.botsUpTo(matchSeats - len(group))
		}
		l.makeOffer(group, extra)
	}
}

// group picks, after first, queued tickets that can play with it, up to a full match.
func (l *Lobby) group(first *Ticket, queue []*Ticket) []*Ticket {
	selected, shared, fp := []*Ticket{first}, regions(first), fingerprint(first)
	for _, t := range queue {
		if t.Order <= first.Order || t.State != ticketQueued || fingerprint(t) != fp {
			continue
		}
		common := map[string]bool{}
		for k := range regions(t) {
			if shared[k] {
				common[k] = true
			}
		}
		if len(common) == 0 {
			continue
		}
		selected = append(selected, t)
		shared = common
		if len(selected) == l.MatchPlayers {
			break
		}
	}
	return selected
}

// fillTimeUp reports that a group of size players may start short-handed.
func (l *Lobby) fillTimeUp(ruleset string, size int) bool {
	wait := l.FillWait
	if l.Guests > 0 {
		wait = max(wait, friendsWait)
	}
	return l.FillWait > 0 && size >= 2 && l.quiet(ruleset) >= float64(wait)
}

// quiet is for how many seconds nobody has joined or left the search for ruleset.
func (l *Lobby) quiet(ruleset string) float64 {
	since, ok := l.queueChanged[ruleset]
	if !ok {
		return 0
	}
	return now() - since
}

// makeOffer opens a match for the selected tickets plus extra (bot) seats and offers it to each ticket owner.
func (l *Lobby) makeOffer(selected []*Ticket, extra []string) {
	first := selected[0]
	var accts []string
	for _, t := range selected {
		accts = append(accts, t.Owner)
	}
	// The first one runs the match in their game. When the player on this PC is in it that is them: the length they
	// chose for the round is set in their game, and the bots are here too.
	if i := slices.Index(accts, HostAccount); i > 0 {
		accts = append([]string{HostAccount}, slices.Delete(accts, i, i+1)...)
	}
	accts = append(accts, extra...)
	s := l.newSession(accts, len(selected)+len(extra), now()+joinLifetime, "")
	s.UseCrossPlay, _ = first.Request["useCrossPlay"].(bool)
	if len(extra) > 0 {
		if v, _ := l.script()["bot_representative"].(bool); v {
			s.Representative = extra[0]
		}
	}
	s.OfferID = newID()
	for _, t := range selected {
		l.queueChanged[t.Ruleset] = now()
		t.State, t.SessionID, t.OfferID = ticketOffered, s.ID, s.OfferID
		l.publish([]string{t.Owner}, "matchmaking:offers:created", map[string]any{"offers": []any{map[string]any{
			"matchmakingOfferSequenceNo": 1, "offerId": s.OfferID, "rulesetName": t.Ruleset,
			"location": map[string]any{"gameSessionId": s.ID}}}})
	}
	logf("matched %v into session %s", s.Reserved, s.ID[:8])
}

// sweep expires old searches, ends sessions that ran out of time or lost signaling, and forgets old tickets.
func (l *Lobby) sweep() {
	t := now()
	for _, tk := range l.tickets {
		if tk.State == ticketQueued && l.Guests > 0 && l.online(tk.Owner) {
			// Friends may take long to open the game, and after a search runs out the game shows the next one but never
			// sends it, until it is restarted.
			tk.Expires = max(tk.Expires, t+ticketLifetime)
		}
		if tk.State == ticketQueued && tk.Expires <= t {
			l.queueChanged[tk.Ruleset] = t
			tk.State = ticketExpired
			tk.Sequence++
			l.ticketEvent(tk, "timedOut")
		}
	}
	for _, s := range l.sessionList() {
		switch {
		case s.Allocated:
			if l.Sig != nil && !l.Sig.IsAlive(s.ID) {
				l.endSession(s)
			}
		case l.Sig != nil && s.sigDeadline != 0 && s.allJoined():
			if s.sigDeadline <= t {
				if s.private() && len(s.Players) < 2 && !s.JoinDisabled {
					// A private room waiting alone for someone is not a failed
					// connection: keep it open so the person can still join and start or renew signaling.
					s.sigDeadline = t + float64(max(s.sigTimeout, 60))
				} else {
					l.endSession(s)
				}
			} else {
				l.tryAllocate(s)
			}
		case s.Deadline <= t || (s.sigDeadline != 0 && s.sigDeadline <= t):
			l.endSession(s)
		}
	}
	for id, tk := range l.tickets {
		if !tk.active() && tk.Expires+ticketKeep < t {
			delete(l.tickets, id)
		}
	}
}
