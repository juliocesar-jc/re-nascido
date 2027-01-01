package sfx

import "sync"

// The mixer: what is sounding now, added up a little at a time.

const atOnce = 8 // more than this and the oldest stops

type voice struct {
	pcm []int16
	at  int
}

type mixer struct {
	sync.Mutex
	voices []voice
	made   [count][]int16
	game   map[ID][]int16 // what was read from the game, in place of ours
}

func (m *mixer) use(sounds map[ID][]int16) {
	m.Lock()
	defer m.Unlock()
	m.game = sounds
}

// pcm is a sound as it will be heard.
func (m *mixer) pcm(id ID) []int16 {
	if s := m.game[id]; s != nil {
		return s
	}
	if m.made[id] == nil {
		m.made[id] = Render(id)
	}
	return m.made[id]
}

// long is how many seconds a sound is heard for, without the silence it may end with.
func (m *mixer) long(id ID) float64 {
	m.Lock()
	defer m.Unlock()
	pcm := m.pcm(id)
	peak, end := 0, 0
	for _, v := range pcm {
		peak = max(peak, int(v), -int(v))
	}
	for i, v := range pcm {
		if max(int(v), -int(v)) > peak/50 {
			end = i + 1
		}
	}
	return float64(end) / Rate
}

// add begins a sound, at volume percent.
func (m *mixer) add(id ID, volume int) {
	pcm := m.pcm(id)
	if volume < 100 { // the ear hears loudness by ratios: the square makes half of the slider sound like half
		scaled := make([]int16, len(pcm))
		for i, v := range pcm {
			scaled[i] = int16(int(v) * volume * volume / 10000)
		}
		pcm = scaled
	}
	if len(m.voices) == atOnce {
		m.voices = m.voices[1:]
	}
	m.voices = append(m.voices, voice{pcm: pcm})
}

// fill writes the next samples; false = there was nothing to say.
func (m *mixer) fill(out []int16) bool {
	sounding := len(m.voices) > 0
	for i := range out {
		sum := 0
		for v := range m.voices {
			if p := &m.voices[v]; p.at < len(p.pcm) {
				sum += int(p.pcm[p.at])
				p.at++
			}
		}
		out[i] = int16(max(-32767, min(32767, sum)))
	}
	left := m.voices[:0]
	for _, v := range m.voices {
		if v.at < len(v.pcm) {
			left = append(left, v)
		}
	}
	m.voices = left
	return sounding
}
