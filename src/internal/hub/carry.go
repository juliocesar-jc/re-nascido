package hub

// When who hosts is gone, somebody who was inside opens the server again on their PC (see internal/takeover). All they
// know of it is what they saw as a member, and that is what the new Hub begins with.

// Take is New for a server that goes on from old, the last View its new host had. c.Settings is not used. The people who
// were inside may come back without a yes, whatever the lock says, and mutes and the score go on.
//
// Nothing else is decided by who hosted before: it is in the list no more and nobody new comes in, whatever it was. Owes
// says so, and it ends when the new host makes it public or sets a password. Helpers go on only if they are friends of
// the new host, and a public server begins by asking for a yes.
func Take(c Config, old *View) (*Hub, error) {
	s := old.Server
	c.Settings = Settings{Name: s.Name, Welcome: s.Welcome, Public: true, Confirm: true, Reserved: s.Reserved}
	h, err := New(c)
	if err != nil {
		return nil, err
	}
	now := h.enter()
	defer h.exit()
	h.owes, h.set.Public, h.set.Locked = true, false, true
	for _, m := range old.Members {
		if !validID(m.ID) || m.ID == c.ID {
			continue
		}
		p := h.remember(m.ID)
		p.Name = CleanName(m.Name)
		p.accepted, p.invited, p.brought = true, true, true
		_, friend := h.cfg.Who(m.ID)
		p.helper, p.muted, p.since = m.Role == Helper && friend, m.Muted, now
	}
	for _, x := range old.Score[:min(len(old.Score), maxScore)] {
		if validID(x.ID) {
			x.Name = CleanName(x.Name)
			h.score[x.ID] = &x
		}
	}
	h.matches = max(0, old.Matches)
	h.event(h.by(EvTook, h.people[c.ID], ""), now)
	return h, nil
}

// Unwelcome is who may not come back now: banned, or sent out a moment ago.
func (h *Hub) Unwelcome() []string {
	now := h.enter()
	defer h.exit()
	var r []string
	for _, b := range h.cfg.Bans.all(now) {
		r = append(r, b.ID)
	}
	for id, p := range h.people {
		if now.Before(p.until) && p.why == WhyKicked {
			r = append(r, id)
		}
	}
	return r
}
