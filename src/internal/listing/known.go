package listing

import (
	"context"
	"crypto/ed25519"
)

// Known reads only the cards that some hosts keep under their own keys, and none of the slots: a few searches, for who
// wants to hear of them without having the list open. each is called as in List, one at a time.
func Known(ctx context.Context, b Board, s Space, hosts []ed25519.PublicKey, each func(Card)) {
	var keys []ed25519.PublicKey
	for _, k := range hosts[:min(len(hosts), maxKnown)] {
		if len(k) == ed25519.PublicKeySize {
			keys = append(keys, k)
		}
	}
	s.readAll(ctx, b, newTurns(), keys, make([]found, len(keys)), func(i int, f found) {
		if f.ok && string(f.card.Host) == string(keys[i]) {
			each(f.card)
		}
	})
}
