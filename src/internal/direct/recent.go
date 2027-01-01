package direct

import "time"

// Recent is how the link has been lately: the average of the last n answers, how much one differs from the next, and how
// many questions were sent and lost since the link began.
func (l *Link) Recent(n int) (ping, variation time.Duration, sent, lost int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	r := l.rtts[max(0, len(l.rtts)-n):]
	for i, d := range r {
		ping += d
		if i > 0 {
			variation += (d - r[i-1]).Abs()
		}
	}
	if len(r) > 0 {
		ping /= time.Duration(len(r))
		variation /= time.Duration(max(1, len(r)-1))
	}
	return ping, variation, l.stats.Sent, l.stats.Lost
}
