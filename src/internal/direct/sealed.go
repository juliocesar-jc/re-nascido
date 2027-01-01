package direct

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
)

// Everybody with the code of a server can read the notes of its places, so nothing in them says where anybody is: the
// invitation has only a key made for that place, and the two answers that follow, of who joins and of who hosts, are
// closed with the secret of that key and the one of the guest. Only the two of them can open them.

// box is what closes the answers of the two in one place, the way from who hosts and the way to them.
type box struct{ fromHost, fromGuest cipher.AEAD }

func (m *Meeting) box(mine *ecdh.PrivateKey, host bool, theirs [32]byte) (box, error) {
	pub, err := ecdh.X25519().NewPublicKey(theirs[:])
	if err != nil {
		return box{}, err
	}
	secret, err := mine.ECDH(pub)
	if err != nil {
		return box{}, err
	}
	h, g := mine.PublicKey().Bytes(), theirs[:]
	if !host {
		h, g = g, h
	}
	salt := sha256.Sum256(slices.Concat(h, g, m.at()))
	aead := func(info string) cipher.AEAD {
		k, _ := hkdf.Key(sha256.New, secret, salt[:], "RE-NASCIDO card box v1 "+info, 32)
		b, _ := aes.NewCipher(k)
		c, _ := cipher.NewGCM(b)
		return c
	}
	return box{aead("host"), aead("guest")}, nil
}

// at names this place.
func (m *Meeting) at() []byte { return m.host.Public().(ed25519.PublicKey) }

func seal(c cipher.AEAD, text []byte) []byte {
	n := make([]byte, c.NonceSize())
	rand.Read(n)
	return c.Seal(n, n, text, nil)
}

func unseal(c cipher.AEAD, b []byte) ([]byte, bool) {
	if len(b) < c.NonceSize() {
		return nil, false
	}
	b, err := c.Open(nil, b[:c.NonceSize()], b[c.NonceSize():], nil)
	return b, err == nil
}

// raw is a code without its letters, and readRaw the way back.
func (c Code) raw() []byte {
	b, _ := letters.DecodeString(c.String()[len(invitePrefix):])
	return b
}

func readRaw(host bool, b []byte) (Code, error) {
	p := answerPrefix
	if host {
		p = invitePrefix
	}
	return ReadCode(p + letters.EncodeToString(b))
}

// answer is what who joins says in the box: 1 byte with what there is, key, signature, proof of the password, the length
// of the name, the name, the code.
type answer struct {
	name, id string
	proof    []byte
	code     Code
}

const (
	hasKey   = 1
	hasProof = 2
	sumLen   = sha256.Size
	longName = 80 // bytes
	// or it does not fit in a note
	maxVerdict = 420
)

func (m *Meeting) answerText(host [32]byte, name string, code []byte) []byte {
	return slices.Concat([]byte("RE-NASCIDO answer v2\n"), m.at(), host[:], []byte{byte(len(name))}, []byte(name), code)
}

// proofText is what a proof of the password is about: these two people, this place and the keys they made for it. It is
// never the same twice.
func (m *Meeting) proofText(hostID, guestID string, host, guest [32]byte) []byte {
	return slices.Concat([]byte("RE-NASCIDO proof v1\n"+hostID+"\n"+guestID+"\n"), m.at(), host[:], guest[:])
}

func (m *Meeting) writeAnswer(me ed25519.PrivateKey, name string, host [32]byte, proof []byte, code Code) []byte {
	for len(name) > longName {
		name = name[:longName]
	}
	raw := code.raw()
	b := make([]byte, 1+ed25519.PublicKeySize+ed25519.SignatureSize+sumLen)
	if me != nil {
		b[0] |= hasKey
		copy(b[1:], me.Public().(ed25519.PublicKey))
		copy(b[1+ed25519.PublicKeySize:], ed25519.Sign(me, m.answerText(host, name, raw)))
	}
	if len(proof) == sumLen {
		b[0] |= hasProof
		copy(b[1+ed25519.PublicKeySize+ed25519.SignatureSize:], proof)
	}
	return slices.Concat(b, []byte{byte(len(name))}, []byte(name), raw)
}

// readAnswer understands it. guest is the key the box was closed with: the code inside has to be of the same one.
func (m *Meeting) readAnswer(b []byte, host, guest [32]byte) (a answer, ok bool) {
	const head = 1 + ed25519.PublicKeySize + ed25519.SignatureSize + sumLen
	if len(b) < head+1 || len(b) < head+1+int(b[head]) || b[head] > longName {
		return a, false
	}
	key, sig := b[1:1+ed25519.PublicKeySize], b[1+ed25519.PublicKeySize:head-sumLen]
	raw := b[head+1+int(b[head]):]
	a.name = string(b[head+1 : head+1+int(b[head])])
	c, err := readRaw(false, raw)
	if err != nil || c.Key != guest || len(c.Addrs) == 0 {
		return a, false
	}
	a.code = c
	if b[0]&hasKey != 0 && ed25519.Verify(key, m.answerText(host, a.name, raw), sig) {
		a.id = hex.EncodeToString(key)
	}
	if b[0]&hasProof != 0 {
		a.proof = bytes.Clone(b[head-sumLen : head])
	}
	return a, true
}

// Verdict is why somebody does not come in, only for them to read. The words are of whoever asks (see internal/hub).
type Verdict struct {
	Why    string `json:"w,omitempty"`
	Reason string `json:"r,omitempty"`
	Until  int64  `json:"u,omitempty"`
	Left   int    `json:"l,omitempty"` // tries, for a wrong password
	Wrong  bool   `json:"x,omitempty"`
}

// Denied is the error of Join with what who hosts said. It is an ErrRefused too.
type Denied struct{ Verdict }

func (*Denied) Error() string        { return ErrRefused.Error() }
func (*Denied) Is(target error) bool { return target == ErrRefused }

func (v Verdict) text() []byte {
	for {
		var b bytes.Buffer
		e := json.NewEncoder(&b)
		e.SetEscapeHTML(false)
		e.Encode(v)
		if b.Len() <= maxVerdict || v.Reason == "" {
			return b.Bytes()
		}
		r := []rune(v.Reason)
		v.Reason = string(r[:len(r)*3/4])
	}
}
