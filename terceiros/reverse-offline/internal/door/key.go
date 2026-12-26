package door

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
)

// LoadKey reads this person's key, or makes one the first time (or when the file is broken).
func LoadKey(file string) (Key, error) {
	if b, err := os.ReadFile(file); err == nil {
		if seed, err := hex.DecodeString(strings.TrimSpace(string(b))); err == nil && len(seed) == ed25519.SeedSize {
			return Key{ed25519.NewKeyFromSeed(seed)}, nil
		}
	}
	k := NewKey()
	os.MkdirAll(filepath.Dir(file), 0o755)
	return k, os.WriteFile(file, []byte(hex.EncodeToString(k.private.Seed())), 0o600)
}

// NewKey makes a key that is not kept anywhere.
func NewKey() Key {
	_, private, _ := ed25519.GenerateKey(rand.Reader) // never fails: it ends the program instead
	return Key{private}
}
