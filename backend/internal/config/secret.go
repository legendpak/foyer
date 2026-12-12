package config

import (
	"fmt"
	"io"
)

const redacted = "[redacted]"

// Secret holds a value read from a secret file. Formatting, logging or encoding
// it shows a placeholder; only Reveal returns the value.
type Secret[T any] struct {
	// A function, because fmt doesn't call Format on unexported fields or after
	// a bad verb, and prints a function only as an address.
	reveal func() T
}

// Key is a 32-byte key for AES-256-GCM.
type Key = Secret[[32]byte]

// NewSecret returns a Secret that holds value.
func NewSecret[T any](value T) Secret[T] { return Secret[T]{func() T { return value }} }

// Reveal returns the secret value, or the zero value if there is none.
func (s Secret[T]) Reveal() T {
	if s.reveal == nil {
		var zero T
		return zero
	}
	return s.reveal()
}

// Format implements fmt.Formatter for every verb.
func (Secret[T]) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, redacted) }

// MarshalText implements encoding.TextMarshaler, which JSON and slog use.
func (Secret[T]) MarshalText() ([]byte, error) { return []byte(redacted), nil }
