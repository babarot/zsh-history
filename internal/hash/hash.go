// Package hash names a command by a hash of its text, the same in Go and in
// zsh. The records keep only the hash, and the commands in $HISTFILE are
// matched to them by it.
package hash

import (
	_ "embed"
	"fmt"
)

// Zsh defines _zhist_hash, which sets REPLY to the hash of its argument, the
// same value Sum returns.
//
//go:embed hash.zsh
var Zsh string

const (
	offset = 2166136261
	prime  = 16777619
	// seed and step make the second half differ from the first
	seed = 0x5bd1e995
	step = 0x9e37
)

// Sum is the hash of a command: two 32-bit FNV-1a over its bytes, the second
// with another seed and each byte offset, as 16 hex digits. It works on bytes,
// not characters, so that zsh gives the same value in any locale and for text
// that is not valid UTF-8.
func Sum(command string) string {
	a, b := uint32(offset), uint32(offset^seed)
	for i := 0; i < len(command); i++ {
		k := uint32(command[i])
		a = (a ^ k) * prime
		b = (b ^ (k + step)) * prime
	}
	return fmt.Sprintf("%08x%08x", a, b)
}
