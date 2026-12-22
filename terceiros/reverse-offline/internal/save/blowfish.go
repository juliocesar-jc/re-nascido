package save

import "math/big"

// Blowfish (Schneier, 1993). Its tables are the first 1042 words of pi's fraction, computed here.
type cipher struct {
	p [18]uint32
	s [4][256]uint32
}

func newCipher(key []byte) *cipher {
	c := piTables
	for i, j := 0, 0; i < len(c.p); i++ {
		var d uint32
		for n := 0; n < 4; n++ {
			d = d<<8 | uint32(key[j%len(key)])
			j++
		}
		c.p[i] ^= d
	}
	var l, r uint32
	for i := 0; i < len(c.p); i += 2 {
		l, r = c.encrypt(l, r)
		c.p[i], c.p[i+1] = l, r
	}
	for b := range c.s {
		for i := 0; i < 256; i += 2 {
			l, r = c.encrypt(l, r)
			c.s[b][i], c.s[b][i+1] = l, r
		}
	}
	return &c
}

func (c *cipher) f(x uint32) uint32 {
	return ((c.s[0][x>>24] + c.s[1][x>>16&255]) ^ c.s[2][x>>8&255]) + c.s[3][x&255]
}

func (c *cipher) encrypt(l, r uint32) (uint32, uint32) {
	for i := 0; i < 16; i++ {
		l ^= c.p[i]
		l, r = r^c.f(l), l
	}
	return r ^ c.p[17], l ^ c.p[16]
}

func (c *cipher) decrypt(l, r uint32) (uint32, uint32) {
	for i := 17; i > 1; i-- {
		l ^= c.p[i]
		l, r = r^c.f(l), l
	}
	return r ^ c.p[0], l ^ c.p[1]
}

// cbc runs over the whole blocks of b in place, starting from IV 0; the rest stays as it is.
func (c *cipher) cbc(b []byte, enc bool) {
	var pl, pr uint32
	for ; len(b) >= 8; b = b[8:] {
		l, r := le.Uint32(b), le.Uint32(b[4:])
		if enc {
			l, r = c.encrypt(l^pl, r^pr)
			pl, pr = l, r
		} else {
			cl, cr := l, r
			l, r = c.decrypt(l, r)
			l, r = l^pl, r^pr
			pl, pr = cl, cr
		}
		le.PutUint32(b, l)
		le.PutUint32(b[4:], r)
	}
}

var piTables = func() (c cipher) {
	const words, guard = 18 + 4*256, 64
	// Machin: pi = 16 atan(1/5) - 4 atan(1/239), in fixed point
	atan := func(x int64) *big.Int {
		term := new(big.Int).Lsh(big.NewInt(1), words*32+guard)
		term.Quo(term, big.NewInt(x))
		sum, xx := new(big.Int).Set(term), big.NewInt(x*x)
		for n := int64(3); term.Sign() != 0; n += 2 {
			term.Quo(term, xx)
			t := new(big.Int).Quo(term, big.NewInt(n))
			if n%4 == 3 {
				sum.Sub(sum, t)
			} else {
				sum.Add(sum, t)
			}
		}
		return sum
	}
	pi := new(big.Int).Mul(atan(5), big.NewInt(16))
	pi.Sub(pi, new(big.Int).Mul(atan(239), big.NewInt(4)))
	pi.Rsh(pi, guard)
	b := pi.FillBytes(make([]byte, words*4+1))[1:] // without the 3
	next := func() uint32 {
		v := uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
		b = b[4:]
		return v
	}
	for i := range c.p {
		c.p[i] = next()
	}
	for s := range c.s {
		for i := range c.s[s] {
			c.s[s][i] = next()
		}
	}
	return c
}()
