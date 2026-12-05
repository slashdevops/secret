package secret

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"
)

const (
	// minValueLength is the shortest value a Registry accepts. Matching
	// shorter values would redact ordinary words. A shorter String is still
	// redacted by its own formatting methods; only the Writer layer skips it.
	minValueLength = 8

	// minFragmentLength is the shortest fragment matched on its own. 16 keeps
	// JSON keys such as "service_account" (15) out, and every full line of a
	// PEM key (64) in.
	minFragmentLength = 16
)

// A Fragmenter returns the parts of a registered value that are secret on
// their own and must be removed wherever they appear, such as the lines of a
// private key held inside a larger document. Fragments shorter than 16 bytes
// are ignored, so that they do not redact ordinary words.
//
// The value itself, and its JSON-escaped and Go-quoted forms, are always
// matched; a Fragmenter only adds to them.
type Fragmenter func(value string) []string

// RunFragments is the default [Fragmenter]. It returns every run of 16 or
// more base64, base64url or hex characters in value. A backslash escape (\n,
// \", A and so on) ends a run, so the lines of a PEM key stored in JSON
// with escaped newlines come out as separate fragments.
//
// It errs towards redacting too much: a long identifier inside a registered
// value is redacted wherever it appears. Use [JSONFields] for documents whose
// other fields must stay readable.
func RunFragments(value string) []string {
	var runs []string

	start := -1
	flush := func(end int) {
		if start >= 0 && end-start >= minFragmentLength {
			runs = append(runs, value[start:end])
		}
		start = -1
	}

	for i := 0; i < len(value); i++ {
		c := value[i]

		if c == '\\' {
			flush(i)
			if i+1 < len(value) && value[i+1] == 'u' {
				i += 5
			} else {
				i++
			}

			continue
		}

		if isRunByte(c) {
			if start < 0 {
				start = i
			}

			continue
		}

		flush(i)
	}

	flush(len(value))

	return runs
}

// JSONFields returns a [Fragmenter] for values that are JSON objects holding
// secret string fields among non-secret ones, such as a cloud service-account
// key file. For such a value it returns each named field's value, decoded,
// and that value's [RunFragments]; the other fields are matched only as part
// of the whole document, so identifiers such as a project or client ID stay
// readable elsewhere in the output.
//
// A value that is not a JSON object, or holds none of the named fields as a
// non-empty string, falls back to [RunFragments], so a value the Fragmenter
// does not recognise is over-redacted rather than leaked.
func JSONFields(names ...string) Fragmenter {
	return func(value string) []string {
		if !strings.HasPrefix(strings.TrimSpace(value), "{") {
			return RunFragments(value)
		}

		var fields map[string]any
		if err := json.Unmarshal([]byte(value), &fields); err != nil {
			return RunFragments(value)
		}

		var out []string
		for _, name := range names {
			field, ok := fields[name].(string)
			if !ok || field == "" {
				continue
			}

			out = append(out, field)
			out = append(out, RunFragments(field)...)
		}

		if len(out) == 0 {
			return RunFragments(value)
		}

		return out
	}
}

// An Option configures a [Registry].
type Option func(*Registry)

// WithFragmenter sets the [Fragmenter] a Registry applies to every value.
// A nil Fragmenter restores the default, [RunFragments].
func WithFragmenter(f Fragmenter) Option {
	return func(r *Registry) {
		if f == nil {
			f = RunFragments
		}

		r.fragmenter = f
	}
}

// Registry is a set of credential values, and the patterns derived from them
// that every [Writer] using it removes from output.
//
// Values can be added, never removed: a credential that was live in the
// process may still be in a buffer or an error about to be written.
//
// A Registry is safe for concurrent use. Writers read it without locking;
// Register and Configure publish a new immutable matcher.
type Registry struct {
	matcher    atomic.Pointer[matcher]
	values     map[string]struct{}
	fragmenter Fragmenter
	mu         sync.Mutex
}

// defaultRegistry is the registry used by [New], [String.Set],
// [String.UnmarshalText] and the package-level functions.
var defaultRegistry = NewRegistry()

// NewRegistry returns an empty Registry configured by opts.
func NewRegistry(opts ...Option) *Registry {
	r := &Registry{
		values:     map[string]struct{}{},
		fragmenter: RunFragments,
	}

	for _, opt := range opts {
		opt(r)
	}

	return r
}

// Default returns the default registry, which [New], [String.Set] and
// [String.UnmarshalText] register values with.
func Default() *Registry {
	return defaultRegistry
}

// Configure applies opts to the default registry. See [Registry.Configure].
func Configure(opts ...Option) {
	defaultRegistry.Configure(opts...)
}

// Configure applies opts to r. Values already registered are kept, and the
// patterns derived from them are rebuilt, so Configure can be called at any
// time: Writers created earlier see the change, and no value is lost.
func (r *Registry) Configure(opts ...Option) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, opt := range opts {
		opt(r)
	}

	r.rebuild()
}

// Register adds credential values to the default registry. See
// [Registry.Register].
func Register(values ...string) {
	defaultRegistry.Register(values...)
}

// Register adds credential values to r, so that every [Writer] using r
// removes them from now on. [New] calls it on the default registry; call it
// directly for a credential that is not held in a [String], such as the raw
// bytes handed to a library.
//
// Empty values, values shorter than 8 bytes and values already registered are
// ignored, so registering the same value again costs a map lookup.
func (r *Registry) Register(values ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	added := false
	for _, v := range values {
		if len(v) < minValueLength {
			continue
		}
		if _, ok := r.values[v]; ok {
			continue
		}

		r.values[v] = struct{}{}
		added = true
	}

	if added {
		r.rebuild()
	}
}

// rebuild publishes a matcher for the current values. r.mu must be held.
func (r *Registry) rebuild() {
	if len(r.values) == 0 {
		r.matcher.Store(nil)
		return
	}

	r.matcher.Store(newMatcher(r.values, r.fragmenter))
}

// Scrub returns s with every credential registered with the default registry
// replaced by [Redacted].
func Scrub(s string) string {
	return defaultRegistry.Scrub(s)
}

// Scrub returns s with every credential registered with r replaced by
// [Redacted].
func (r *Registry) Scrub(s string) string {
	m := r.matcher.Load()
	if m == nil {
		return s
	}

	// A read-only view of s, not a copy: clean input, the common case, then
	// costs no allocation. containsAny and scrub only read their input, and
	// scrub returns a new slice when it replaces anything; the result is
	// copied into a new string.
	p := unsafe.Slice(unsafe.StringData(s), len(s))
	if !m.containsAny(p) {
		return s
	}

	return string(m.scrub(p))
}

// ScrubError scrubs err against the default registry. See
// [Registry.ScrubError].
func ScrubError(err error) error {
	return defaultRegistry.ScrubError(err)
}

// ScrubError returns err unchanged when its message holds no credential
// registered with r. Otherwise it returns an error whose message is scrubbed
// and which still unwraps to err, so errors.Is and errors.As keep working.
//
// Use it where an error leaves the process by a path that does not go
// through a [Writer], such as an error returned to a serverless runtime.
func (r *Registry) ScrubError(err error) error {
	if err == nil {
		return nil
	}

	msg := err.Error()
	if scrubbed := r.Scrub(msg); scrubbed != msg {
		return &scrubbedError{msg: scrubbed, err: err}
	}

	return err
}

type scrubbedError struct {
	err error
	msg string
}

func (e *scrubbedError) Error() string { return e.msg }

func (e *scrubbedError) Unwrap() error { return e.err }

// matcher finds and removes the registered credentials and their derived
// forms. It is immutable once built.
//
// Finding nothing must be cheap, because that is the answer for almost every
// write. A plain search costs one substring search per pattern, and a private
// key alone yields about 40 patterns. So containsAny first runs a prefilter
// whose cost does not depend on the number of patterns.
//
// How the prefilter works:
//   - It samples the output at every gramStride-th byte and tests the 8-byte
//     gram there against a Bloom filter.
//   - The filter holds the grams at offsets 0..gramStride-1 of every pattern
//     of at least longPatternLength bytes.
//
// Why it cannot miss a match:
//   - Any occurrence of such a pattern spans at least gramStride+gramLength-1
//     bytes.
//   - So one sampled position falls inside it at an offset below gramStride,
//     and the gram there is in the filter.
//
// A filter hit only means "maybe", and is confirmed by the plain search;
// false hits cost time, never correctness. Shorter patterns, which only
// arise from values of 8 to 15 bytes, are always searched directly.
type matcher struct {
	// patterns are sorted longest first, so a value is removed whole before
	// any of its fragments, and the result does not depend on map order.
	patterns [][]byte

	// short are the patterns too short for the prefilter.
	short [][]byte

	// bloom is the prefilter's bit set, bloomBits wide, with two hashes.
	bloom []uint64
}

const (
	gramLength        = 8
	gramStride        = 9
	longPatternLength = gramStride + gramLength - 1 // 16
	bloomBitsLog2     = 18                          // 32 KiB: stays in cache
	bloomBits         = 1 << bloomBitsLog2
)

var redactedBytes = []byte(Redacted)

func newMatcher(values map[string]struct{}, fragmenter Fragmenter) *matcher {
	set := make(map[string]struct{}, len(values)*8)
	add := func(p string) {
		if len(p) >= minValueLength {
			set[p] = struct{}{}
		}
	}
	addEncoded := func(v string) {
		add(v)

		// The forms a log handler or error message may re-encode a value in.
		add(jsonEscaped(v, true))
		add(jsonEscaped(v, false))
		add(goQuoted(v))
	}

	for v := range values {
		addEncoded(v)

		for _, fragment := range fragmenter(v) {
			if len(fragment) >= minFragmentLength {
				addEncoded(fragment)
			}
		}
	}

	patterns := make([][]byte, 0, len(set))
	for p := range set {
		patterns = append(patterns, []byte(p))
	}

	slices.SortFunc(patterns, func(a, b []byte) int {
		if c := cmp.Compare(len(b), len(a)); c != 0 {
			return c
		}

		return bytes.Compare(a, b)
	})

	m := &matcher{
		patterns: patterns,
		bloom:    make([]uint64, bloomBits/64),
	}

	for _, p := range patterns {
		if len(p) < longPatternLength {
			m.short = append(m.short, p)
			continue
		}

		for offset := range gramStride {
			m.addGram(binary.LittleEndian.Uint64(p[offset:]))
		}
	}

	return m
}

func (m *matcher) addGram(g uint64) {
	h1, h2 := gramHashes(g)
	m.bloom[h1/64] |= 1 << (h1 % 64)
	m.bloom[h2/64] |= 1 << (h2 % 64)
}

func (m *matcher) mayHoldGram(g uint64) bool {
	h1, h2 := gramHashes(g)

	return m.bloom[h1/64]&(1<<(h1%64)) != 0 && m.bloom[h2/64]&(1<<(h2%64)) != 0
}

// gramHashes returns two independent bit positions for a gram.
func gramHashes(g uint64) (uint64, uint64) {
	const shift = 64 - bloomBitsLog2

	h1 := (g * 0x9E3779B97F4A7C15) >> shift
	h2 := ((g ^ (g >> 29)) * 0xBF58476D1CE4E5B9) >> shift

	return h1, h2
}

// containsAny reports whether p holds any registered pattern.
func (m *matcher) containsAny(p []byte) bool {
	for _, pattern := range m.short {
		if bytes.Contains(p, pattern) {
			return true
		}
	}

	for i := 0; i+gramLength <= len(p); i += gramStride {
		if m.mayHoldGram(binary.LittleEndian.Uint64(p[i:])) {
			return m.containsAnyLong(p)
		}
	}

	return false
}

// containsAnyLong searches p for every long pattern; it confirms a
// prefilter hit.
func (m *matcher) containsAnyLong(p []byte) bool {
	for _, pattern := range m.patterns {
		if len(pattern) >= longPatternLength && bytes.Contains(p, pattern) {
			return true
		}
	}

	return false
}

// scrub returns p with every registered pattern replaced by Redacted. It
// returns p itself, without allocating, when there is nothing to replace.
func (m *matcher) scrub(p []byte) []byte {
	out := p
	for _, pattern := range m.patterns {
		if bytes.Contains(out, pattern) {
			out = bytes.ReplaceAll(out, pattern, redactedBytes)
		}
	}

	return out
}

// jsonEscaped returns v as encoding/json writes it inside a string, without
// the quotes, with or without HTML escaping.
func jsonEscaped(v string, escapeHTML bool) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(escapeHTML)
	if err := enc.Encode(v); err != nil {
		return ""
	}

	s := strings.TrimSuffix(buf.String(), "\n")

	return strings.TrimSuffix(strings.TrimPrefix(s, `"`), `"`)
}

// goQuoted returns v as strconv.Quote writes it (used by the %q verb and by
// slog's text handler), without the quotes.
func goQuoted(v string) string {
	q := strconv.Quote(v)

	return q[1 : len(q)-1]
}

func isRunByte(c byte) bool {
	switch {
	case 'A' <= c && c <= 'Z', 'a' <= c && c <= 'z', '0' <= c && c <= '9':
		return true
	case c == '+', c == '/', c == '=', c == '_', c == '-':
		return true
	default:
		return false
	}
}
