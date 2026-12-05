package secret

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
)

// Redacted is what every formatting path renders instead of a credential,
// and what a [Writer] writes in its place.
//
// It contains no character that JSON or Go quoting escapes, so a redacted
// JSON log line stays valid.
const Redacted = "[REDACTED]"

// String holds a credential so that it cannot be printed by accident.
//
// The zero value is an empty credential and renders as "". A non-empty one
// renders as [Redacted] through fmt (every verb), log/slog, encoding/json,
// encoding.TextMarshaler and YAML. Use [String.Reveal] to read the value, and
// only where it is handed to the system that consumes it.
//
// String implements [encoding.TextUnmarshaler], so configuration decoders
// that support it (such as mapstructure's TextUnmarshallerHookFunc) can fill
// it, and the github.com/spf13/pflag Value interface, so it can back a
// command-line flag directly. Both paths register the value with the default
// registry.
type String struct {
	// value is a pointer so that reflection-based printers, which cannot call
	// methods on unexported struct fields, print an address instead of the
	// credential.
	value *string
}

// New returns a String holding value and registers value with the default
// registry, so every [Writer] that uses it removes the value from output
// from now on.
func New(value string) String {
	if value == "" {
		return String{}
	}

	Register(value)

	return String{value: &value}
}

// Reveal returns the credential. Call it only where the value is handed to
// the system that consumes it, such as an HTTP Authorization header.
func (s String) Reveal() string {
	if s.value == nil {
		return ""
	}

	return *s.value
}

// IsZero reports whether the String holds no credential.
func (s String) IsZero() bool {
	return s.value == nil || *s.value == ""
}

// String implements fmt.Stringer. It returns [Redacted], or "" when empty.
func (s String) String() string {
	if s.IsZero() {
		return ""
	}

	return Redacted
}

// GoString implements fmt.GoStringer, for the %#v verb.
func (s String) GoString() string {
	return s.String()
}

// Format implements fmt.Formatter, so that every verb, including %x, %q and
// %d, renders the redacted form rather than the value.
func (s String) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, s.String())
}

// LogValue implements slog.LogValuer.
func (s String) LogValue() slog.Value {
	return slog.StringValue(s.String())
}

// MarshalJSON implements json.Marshaler.
func (s String) MarshalJSON() ([]byte, error) {
	return json.Marshal(s.String())
}

// MarshalText implements encoding.TextMarshaler.
func (s String) MarshalText() ([]byte, error) {
	return []byte(s.String()), nil
}

// MarshalYAML implements the Marshaler interface of gopkg.in/yaml.v3.
func (s String) MarshalYAML() (any, error) {
	return s.String(), nil
}

// UnmarshalText implements encoding.TextUnmarshaler. It registers the value
// with the default registry.
func (s *String) UnmarshalText(text []byte) error {
	*s = New(string(text))

	return nil
}

// Set implements the github.com/spf13/pflag Value interface. It registers the
// value with the default registry.
func (s *String) Set(value string) error {
	*s = New(value)

	return nil
}

// Type implements the github.com/spf13/pflag Value interface. It reports
// "string" so that help output reads the same as for a plain string flag.
func (s *String) Type() string {
	return "string"
}
