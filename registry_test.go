package secret

import (
	"bytes"
	"math/rand/v2"
	"strings"
	"testing"
)

// TestPrefilterNeverMissesAMatch cross-checks the prefilter against a plain
// search at every length and alignment, so a sampling or hashing mistake that
// would let a credential through cannot go unnoticed.
func TestPrefilterNeverMissesAMatch(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	alphabet := "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/="

	randomString := func(n int) string {
		var b strings.Builder
		for range n {
			_ = b.WriteByte(alphabet[rng.IntN(len(alphabet))])
		}
		return b.String()
	}

	for length := minValueLength; length <= 80; length++ {
		value := randomString(length)
		m := newMatcher(map[string]struct{}{value: {}}, RunFragments)

		for prefix := range 2*gramStride + 1 {
			line := []byte(randomString(prefix) + value + randomString(rng.IntN(20)))

			if !m.containsAny(line) {
				t.Fatalf("prefilter missed a %d-byte value at offset %d", length, prefix)
			}
			if bytes.Contains(m.scrub(line), []byte(value)) {
				t.Fatalf("scrub left a %d-byte value at offset %d", length, prefix)
			}
		}
	}
}

func TestPrefilterRejectsUnrelatedText(t *testing.T) {
	sa, _ := serviceAccountJSON(t)
	m := newMatcher(map[string]struct{}{sa: {}}, keyFields)

	if m.containsAny(benchmarkLine) {
		t.Error("an ordinary log line was reported as holding a credential")
	}
}

func TestWithFragmenterNilRestoresTheDefault(t *testing.T) {
	value := `{"private_key":"SENTINELkey0123456789abcdef","client_id":"` + fixtureClientID + `"}`
	line := "client_id=" + fixtureClientID

	narrowed := NewRegistry(WithFragmenter(keyFields))
	narrowed.Register(value)
	if got := narrowed.Scrub(line); got != line {
		t.Fatalf("JSONFields redacted a non-secret field: %q", got)
	}

	restored := NewRegistry(WithFragmenter(keyFields), WithFragmenter(nil))
	restored.Register(value)
	if got := restored.Scrub(line); got == line {
		t.Errorf("WithFragmenter(nil) did not restore RunFragments: %q", got)
	}
}
