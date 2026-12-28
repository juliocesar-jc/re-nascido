package lobby

import "slices"

// The seats of a private room, until its match starts: bots fill it, and one of them leaves whenever a person needs the
// place. So the number of bots follows from who is around, and is never something to choose.

// emptyFor is how many seconds a seat stays empty before a bot takes it: someone whose connection blinked comes back.
const emptyFor = 5

// seatWait is how many seconds a place is kept for a friend who may still come. After it the room is filled, so that it
// never starts short of someone who stayed in the menu; whoever comes later still gets in, and a bot leaves.
const seatWait = 120

// coming is how many people from other PCs a place is kept for in room s (nil = one being made by owner), for seatWait
// at most. Whoever closed the game or is in another match is not coming; whoever has not opened it yet is, for
// friendsWait after being let in, or for as long as the others when no friend has opened it yet.
func (l *Lobby) coming(s *Session, owner string) int {
	n, known := 0, 0
	made := now()
	if s != nil {
		made = float64(s.Created)
	}
	kept := func(since float64) bool { return now()-max(since, made) < seatWait }
	for a := range l.heard {
		if IsBot(a) || a == HostAccount {
			continue
		}
		known++
		if a != owner && l.online(a) && !l.inSession(a) && kept(l.came[a]) {
			n++
		}
	}
	since := l.guestsAt
	if s != nil {
		since = max(since, float64(s.Created))
	}
	if late := l.Guests - known; late > 0 && (known == 0 && kept(l.guestsAt) || now()-since < friendsWait) {
		n += late
	}
	return n
}

// people counts the seats of s that are not of bots.
func (s *Session) people() (n int) {
	for _, a := range s.Reserved {
		if !IsBot(a) {
			n++
		}
	}
	return n
}

// spareBot is the bot that leaves when someone needs its seat: the last one that came.
func (s *Session) spareBot() string {
	for _, a := range slices.Backward(s.Reserved) {
		if IsBot(a) {
			return a
		}
	}
	return ""
}

// balance keeps every open room full and with a seat for each person who may still come.
func (l *Lobby) balance() {
	if l.Bots == 0 || l.Guests == 0 {
		return
	}
	for _, s := range l.sessionList() {
		if !s.private() || s.JoinDisabled || !s.allJoined() || !s.reservedHas(HostAccount) && !l.online(HostAccount) {
			continue
		}
		free := s.Capacity - len(s.Reserved) - l.coming(s, "")
		for ; free < 0 && s.spareBot() != ""; free++ {
			l.leaveSession(s, s.spareBot(), "")
		}
		if have := len(s.Reserved) - s.people(); free <= 0 || have+s.refusedBots() >= l.Bots {
			s.emptySince = 0
			continue
		}
		if s.emptySince == 0 {
			s.emptySince = now()
		}
		if now()-s.emptySince < emptyFor {
			continue
		}
		for _, a := range l.BotAccounts() {
			if free > 0 && !s.reservedHas(a) && !s.refused[a] && len(s.Reserved)-s.people()+s.refusedBots() < l.Bots {
				l.seatBot(s, a)
				free--
			}
		}
	}
}

// seatBot brings one more bot into a room that already exists.
func (l *Lobby) seatBot(s *Session, bot string) {
	running := s.Allocated
	s.Reserved = append(s.Reserved, bot)
	l.addPlayer(s, bot, l.botPlayer(bot))
	if running {
		l.refreshSignaling(s, bot)
	} else {
		l.tryAllocate(s)
	}
	logf("%s took an empty seat of session %s, players %d/%d", bot, s.ID[:8], len(s.Players), s.Capacity)
}
