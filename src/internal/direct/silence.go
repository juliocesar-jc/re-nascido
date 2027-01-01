package direct

// Silence cuts this side of the link off, as a PC that loses its power does: no goodbye, nothing more comes or goes, and
// neither side learns of it but by the silence. Only for the tests of what happens then.
func (l *Link) Silence() {
	l.mu.Lock()
	for _, c := range l.fan {
		c.Close()
	}
	l.mu.Unlock()
	l.v4.Close()
	if l.v6 != nil {
		l.v6.Close()
	}
}
