// Package id generates short, prefixed, unique identifiers.
package id

import (
	"crypto/rand"
	"encoding/hex"
)

// New returns an ID like "usr_9f8c1a2b3c4d5e6f": prefix + 8 crypto/rand bytes
// as hex. Collision-resistant at this scale.
func New(prefix string) string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic("id: crypto/rand failed: " + err.Error()) // entropy source failure is unrecoverable
	}
	return prefix + "_" + hex.EncodeToString(b)
}
