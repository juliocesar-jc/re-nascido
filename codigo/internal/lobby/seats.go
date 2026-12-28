package lobby

// Who may still come. Bots take seats only in public matches (see match). A private room, the one with a password, is
// for people alone, whatever the options: its owner starts it once every other member has marked "ready", and the game
// gives bots no part in that. With bots in it, nobody could start.

// seatWait is how many seconds a public match waits for a friend who was let in and has not opened the game.
const seatWait = 120

// expecting reports that a friend may still play the next public match: one has the game open and is in no match, or
// one who was let in has not opened it yet and seatWait has not gone by.
func (l *Lobby) expecting() bool {
	known := 0
	for a := range l.heard {
		if IsBot(a) || a == HostAccount {
			continue
		}
		known++
		if l.online(a) && !l.inSession(a) {
			return true
		}
	}
	expected := l.Guests
	if l.invitedKnown {
		expected = l.invited
	}
	return expected > known && now()-l.guestsAt < seatWait
}
