package secret

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
)

// The non-secret identifiers in the fixture key file. They are long enough to
// be mistaken for credential fragments, which is the point.
const (
	fixtureProjectID = "example-project-prod-4711"
	fixtureClientID  = "112233445566778899001"
	fixtureKeyID     = "8f14e45fceea167a5a36dedd4bea2543b2c5f8a1"
)

// keyFields are the secret fields of a service-account key file.
var keyFields = JSONFields("private_key", "private_key_id")

// serviceAccountJSON returns a service-account key file with a real RSA key,
// with every field such a file carries, and the base64 lines of that key.
func serviceAccountJSON(t testing.TB) (string, []string) {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}

	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}

	keyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))

	sa, err := json.Marshal(map[string]string{
		"type":                        "service_account",
		"project_id":                  fixtureProjectID,
		"private_key_id":              fixtureKeyID,
		"private_key":                 keyPEM,
		"client_email":                "sync-bot@" + fixtureProjectID + ".iam.gserviceaccount.com",
		"client_id":                   fixtureClientID,
		"auth_uri":                    "https://accounts.google.com/o/oauth2/auth",
		"token_uri":                   "https://oauth2.googleapis.com/token",
		"auth_provider_x509_cert_url": "https://www.googleapis.com/oauth2/v1/certs",
		"client_x509_cert_url":        "https://www.googleapis.com/robot/v1/metadata/x509/sync-bot%40" + fixtureProjectID + ".iam.gserviceaccount.com",
		"universe_domain":             "googleapis.com",
	})
	if err != nil {
		t.Fatalf("marshal service account: %v", err)
	}

	var lines []string
	for line := range strings.SplitSeq(keyPEM, "\n") {
		if len(line) >= minFragmentLength && !strings.HasPrefix(line, "-----") {
			lines = append(lines, line)
		}
	}

	return string(sa), lines
}

func TestWriterRemovesEveryEncoding(t *testing.T) {
	token := sentinel(t)
	sa, keyLines := serviceAccountJSON(t)

	quoted := func(s string) string { return fmt.Sprintf("%q", s) }
	jsonString := func(s string) string { b, _ := json.Marshal(s); return string(b) }

	tests := map[string]string{
		"raw token":                         "token=" + token + " end",
		"token in a URL query":              "GET https://example.com/?t=" + token + "&x=1",
		"raw key file":                      "open " + sa + ": file name too long",
		"key file, JSON-escaped":            `{"msg":"x","config":` + jsonString(sa) + `}`,
		"key file, Go-quoted":               "config=" + quoted(sa),
		"key file, quoted twice":            quoted(quoted(sa)),
		"only the private key, decoded":     "key: " + strings.Join(keyLines, "\n"),
		"one key line in an unrelated line": "fragment " + keyLines[3] + " leaked",
	}

	for _, fragmenter := range []struct {
		name string
		f    Fragmenter
	}{{"RunFragments", RunFragments}, {"JSONFields", keyFields}} {
		r := NewRegistry(WithFragmenter(fragmenter.f))
		r.Register(token, sa)

		for name, line := range tests {
			t.Run(fragmenter.name+"/"+name, func(t *testing.T) {
				var out bytes.Buffer
				n, err := r.NewWriter(&out).Write([]byte(line))
				if err != nil {
					t.Fatalf("Write: %v", err)
				}
				if n != len(line) {
					t.Errorf("Write reported %d bytes, want len(p) = %d", n, len(line))
				}

				got := out.String()
				for _, needle := range append([]string{token, fixtureKeyID}, keyLines...) {
					if strings.Contains(got, needle) {
						t.Fatalf("output still holds a credential fragment:\n%s", got)
					}
				}
				if !strings.Contains(got, Redacted) {
					t.Errorf("output has no redaction marker:\n%s", got)
				}
			})
		}
	}
}

// TestJSONFieldsKeepsMetadata pins that JSONFields redacts the secret fields
// only: the project ID, client ID, client email and URLs appear in ordinary
// output and must pass through.
func TestJSONFieldsKeepsMetadata(t *testing.T) {
	sa, keyLines := serviceAccountJSON(t)
	m := newMatcher(map[string]struct{}{sa: {}}, keyFields)

	for _, line := range []string{
		"group admins-" + fixtureProjectID + "@example.com synced",
		"client_id=" + fixtureClientID,
		"sync-bot@" + fixtureProjectID + ".iam.gserviceaccount.com",
		"https://www.googleapis.com/robot/v1/metadata/x509/sync-bot%40" + fixtureProjectID + ".iam.gserviceaccount.com",
		`{"auth_provider_x509_cert_url":"https://www.googleapis.com/oauth2/v1/certs","auth_uri":"https://accounts.google.com/o/oauth2/auth"}`,
	} {
		if got := string(m.scrub([]byte(line))); got != line {
			t.Errorf("non-secret metadata was redacted:\n got %s\nwant %s", got, line)
		}
	}

	for _, secretPart := range append([]string{fixtureKeyID}, keyLines...) {
		if got := string(m.scrub([]byte("x " + secretPart + " y"))); strings.Contains(got, secretPart) {
			t.Errorf("a secret field survived: %s", got)
		}
	}
}

// TestRunFragmentsOverRedacts documents the default's trade-off: without
// JSONFields, long identifiers inside a registered document are redacted too.
func TestRunFragmentsOverRedacts(t *testing.T) {
	sa, _ := serviceAccountJSON(t)
	m := newMatcher(map[string]struct{}{sa: {}}, RunFragments)

	if got := string(m.scrub([]byte("client_id=" + fixtureClientID))); strings.Contains(got, fixtureClientID) {
		t.Errorf("RunFragments kept %s; the default is expected to err towards redacting", got)
	}
}

func TestJSONFieldsFallsBack(t *testing.T) {
	for name, value := range map[string]string{
		"not JSON":             "plain-token-value-0123456789abcdef",
		"invalid JSON":         `{"private_key": "unterminated-0123456789abcdef`,
		"no named field":       `{"other":"value-0123456789abcdef0123"}`,
		"named field not text": `{"private_key":12345678901234567890}`,
	} {
		t.Run(name, func(t *testing.T) {
			got := keyFields(value)
			want := RunFragments(value)
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Errorf("JSONFields(%q) = %q, want the RunFragments fallback %q", value, got, want)
			}
		})
	}
}

func TestWriterPassesCleanOutputThroughUnchanged(t *testing.T) {
	r := NewRegistry()
	r.Register(sentinel(t))

	line := []byte(`time=2026-12-05T10:00:00Z level=INFO msg="starting" version=v1.2.3` + "\n")

	var out bytes.Buffer
	if _, err := r.NewWriter(&out).Write(line); err != nil {
		t.Fatalf("Write: %v", err)
	}

	if !bytes.Equal(out.Bytes(), line) {
		t.Errorf("clean output was modified:\n got %q\nwant %q", out.Bytes(), line)
	}
}

// TestWriterKeepsJSONLogLinesValid pins that the replacement contains nothing
// that needs escaping, so a JSON log line stays parseable after redaction.
func TestWriterKeepsJSONLogLinesValid(t *testing.T) {
	sa, _ := serviceAccountJSON(t)
	token := sentinel(t)
	r := NewRegistry()
	r.Register(sa, token)

	var out bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(r.NewWriter(&out), nil))
	logger.Info("leak", "sa", sa, "token", token, "err", errors.New("open "+sa+": not found"))

	if !json.Valid(bytes.TrimSpace(out.Bytes())) {
		t.Fatalf("redacted JSON log line is not valid JSON:\n%s", out.String())
	}
}

// TestHandlersWriteOneRecordPerCall pins the assumption Writer relies on: the
// standard slog handlers hand it each record in a single Write call, so a
// credential is never split across two calls.
func TestHandlersWriteOneRecordPerCall(t *testing.T) {
	for name, newHandler := range map[string]func(io.Writer) slog.Handler{
		"text": func(w io.Writer) slog.Handler { return slog.NewTextHandler(w, nil) },
		"json": func(w io.Writer) slog.Handler { return slog.NewJSONHandler(w, nil) },
	} {
		t.Run(name, func(t *testing.T) {
			var c countingWriter
			logger := slog.New(newHandler(&c))

			logger.Info("one", "a", strings.Repeat("x", 10_000), "b", map[string]any{"nested": []int{1, 2, 3}})
			logger.Info("two", "err", errors.New("boom"))

			if c.writes != 2 {
				t.Errorf("handler made %d Write calls for 2 records, want 2", c.writes)
			}
		})
	}
}

type countingWriter struct{ writes int }

func (c *countingWriter) Write(p []byte) (int, error) {
	c.writes++
	return len(p), nil
}

func TestWriterIsSafeForConcurrentUse(t *testing.T) {
	token := sentinel(t)
	r := NewRegistry()
	r.Register(token)

	var (
		mu  sync.Mutex
		out bytes.Buffer
	)
	w := r.NewWriter(writerFunc(func(p []byte) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		return out.Write(p)
	}))

	var wg sync.WaitGroup
	for i := range 32 {
		wg.Go(func() {
			// Registering and configuring concurrently with writes exercises
			// the copy-on-write matcher swap.
			r.Register(fmt.Sprintf("%s-%02d", token, i))
			if i%8 == 0 {
				r.Configure(WithFragmenter(keyFields))
			}
			_, _ = fmt.Fprintf(w, "line %d token=%s\n", i, token)
		})
	}
	wg.Wait()

	if strings.Contains(out.String(), token) {
		t.Fatalf("concurrent writes leaked the token:\n%s", out.String())
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func TestWriterReturnsUnderlyingError(t *testing.T) {
	token := sentinel(t)
	r := NewRegistry()
	r.Register(token)

	errBoom := errors.New("boom")
	w := r.NewWriter(writerFunc(func([]byte) (int, error) { return 0, errBoom }))

	for _, line := range []string{"clean line", "token " + token} {
		if _, err := w.Write([]byte(line)); !errors.Is(err, errBoom) {
			t.Errorf("Write(%q) error = %v, want %v", line, err, errBoom)
		}
	}
}

// TestWriterSeesLaterRegistrationAndConfiguration pins that a Writer reads its
// registry on every write: one created before a value is registered, or
// before Configure, still applies both.
func TestWriterSeesLaterRegistrationAndConfiguration(t *testing.T) {
	r := NewRegistry()

	var out bytes.Buffer
	w := r.NewWriter(&out)

	token := sentinel(t)
	r.Register(token)
	sa, _ := serviceAccountJSON(t)
	r.Register(sa)

	fmt.Fprintf(w, "token=%s client_id=%s\n", token, fixtureClientID)
	if strings.Contains(out.String(), token) {
		t.Fatalf("a value registered after the Writer was created leaked: %s", out.String())
	}

	out.Reset()
	r.Configure(WithFragmenter(keyFields))

	fmt.Fprintf(w, "token=%s client_id=%s key_id=%s\n", token, fixtureClientID, fixtureKeyID)
	got := out.String()
	if strings.Contains(got, token) || strings.Contains(got, fixtureKeyID) {
		t.Fatalf("Configure lost a registered value: %s", got)
	}
	if !strings.Contains(got, fixtureClientID) {
		t.Errorf("Configure(WithFragmenter(JSONFields)) did not apply to an existing Writer: %s", got)
	}
}

func TestRegisterIgnoresShortAndEmptyValues(t *testing.T) {
	r := NewRegistry()
	r.Register("", "short")

	if got := r.Scrub("a short word"); got != "a short word" {
		t.Errorf("a value under %d bytes was registered: Scrub returned %q", minValueLength, got)
	}
	if r.matcher.Load() != nil {
		t.Error("registering only ignored values built a matcher")
	}
}

func TestShortValuesAreMatched(t *testing.T) {
	r := NewRegistry()
	r.Register("8bytes!!") // shorter than the prefilter's minimum

	if got := r.Scrub("x 8bytes!! y"); got != "x "+Redacted+" y" {
		t.Errorf("Scrub = %q, want the short value redacted", got)
	}
}

func TestScrubErrorKeepsTheErrorChain(t *testing.T) {
	token := sentinel(t)
	r := NewRegistry()
	r.Register(token)

	errBase := errors.New("base")
	err := fmt.Errorf("request with %s failed: %w", token, errBase)

	got := r.ScrubError(err)
	if strings.Contains(got.Error(), token) {
		t.Errorf("ScrubError left the token in %q", got.Error())
	}
	if !errors.Is(got, errBase) {
		t.Error("ScrubError broke errors.Is")
	}

	clean := errors.New("nothing secret")
	if r.ScrubError(clean) != clean { //nolint:errorlint // identity is the property under test
		t.Error("ScrubError wrapped an error that held no credential")
	}
	if r.ScrubError(nil) != nil {
		t.Error("ScrubError(nil) != nil")
	}
}

func TestDefaultRegistryFunctions(t *testing.T) {
	token := sentinel(t)
	Register(token)

	if Default() != defaultRegistry {
		t.Fatal("Default() is not the registry New registers with")
	}

	var out bytes.Buffer
	fmt.Fprintf(NewWriter(&out), "t=%s", token)
	if strings.Contains(out.String(), token) {
		t.Errorf("NewWriter leaked a value registered with Register: %s", out.String())
	}
	if strings.Contains(Scrub(token), token) {
		t.Error("Scrub left a value registered with Register")
	}
	if err := ScrubError(errors.New(token)); strings.Contains(err.Error(), token) {
		t.Error("ScrubError left a value registered with Register")
	}

	// Configuring the default keeps what is registered. Non-JSON values fall
	// back to RunFragments, so this does not change other tests' behaviour.
	Configure(WithFragmenter(keyFields))
	defer Configure(WithFragmenter(nil))
	if strings.Contains(Scrub(token), token) {
		t.Error("Configure dropped a registered value")
	}
}

func TestRunFragments(t *testing.T) {
	got := RunFragments(`a\nMIIEvQIBADANBgkqhkiG9w0BAQEFAASC\nAAAA "id":"0123456789abcdef0123" Ax<yz`)
	want := []string{"MIIEvQIBADANBgkqhkiG9w0BAQEFAASC", "0123456789abcdef0123"}

	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("RunFragments:\n got %q\nwant %q", got, want)
	}
}

// TestWriterCleanPathDoesNotAllocate pins the property that lets a Writer sit
// on every write: output holding no credential costs no allocation.
func TestWriterCleanPathDoesNotAllocate(t *testing.T) {
	sa, _ := serviceAccountJSON(t)
	r := NewRegistry()
	r.Register(sa, sentinel(t))

	w := r.NewWriter(io.Discard)
	line := []byte(`{"time":"2026-12-05T10:00:00Z","level":"DEBUG","msg":"building request","user":{"email":"jane.doe@example.com"}}` + "\n")

	if allocs := testing.AllocsPerRun(1000, func() { _, _ = w.Write(line) }); allocs != 0 {
		t.Errorf("clean Write allocated %.0f times, want 0", allocs)
	}
}

// TestScrubCleanPathDoesNotAllocate pins the same property for the string
// API, which ScrubError uses on every error.
func TestScrubCleanPathDoesNotAllocate(t *testing.T) {
	r := NewRegistry()
	r.Register(sentinel(t))

	line := string(benchmarkLine)
	err := errors.New("connection refused: dial tcp 10.0.0.1:443")

	if allocs := testing.AllocsPerRun(1000, func() { _ = r.Scrub(line) }); allocs != 0 {
		t.Errorf("clean Scrub allocated %.0f times, want 0", allocs)
	}
	if allocs := testing.AllocsPerRun(1000, func() { _ = r.ScrubError(err) }); allocs != 0 {
		t.Errorf("clean ScrubError allocated %.0f times, want 0", allocs)
	}
}

// TestScrubLeavesItsInputIntact checks that scrubbing reads its input only:
// the string passed in is unchanged after a replacement.
func TestScrubLeavesItsInputIntact(t *testing.T) {
	token := sentinel(t)
	r := NewRegistry()
	r.Register(token)

	in := strings.Clone("a " + token + " b " + token)
	before := strings.Clone(in)

	if got := r.Scrub(in); got != "a "+Redacted+" b "+Redacted {
		t.Errorf("Scrub = %q", got)
	}
	if in != before {
		t.Errorf("Scrub modified its input: %q", in)
	}
	if got := r.Scrub(""); got != "" {
		t.Errorf("Scrub(\"\") = %q", got)
	}
}

// FuzzWriter checks that a registered credential never survives a Writer,
// whatever surrounds it and in every encoding the standard handlers use.
func FuzzWriter(f *testing.F) {
	sa, keyLines := serviceAccountJSON(f)
	token := "SENTINELfuzz0123456789abcdef"
	r := NewRegistry(WithFragmenter(keyFields))
	r.Register(sa, token)

	f.Add("prefix ", " suffix", uint8(0))
	f.Add(`{"a":"`, `"}`, uint8(1))
	f.Add("", "", uint8(5))

	f.Fuzz(func(t *testing.T, prefix, suffix string, encoding uint8) {
		var payload string
		switch encoding % 6 {
		case 0:
			payload = sa
		case 1:
			b, _ := json.Marshal(sa)
			payload = string(b)
		case 2:
			payload = fmt.Sprintf("%q", sa)
		case 3:
			payload = token
		case 4:
			var buf bytes.Buffer
			slog.New(slog.NewTextHandler(&buf, nil)).Info("m", "v", sa)
			payload = buf.String()
		case 5:
			var buf bytes.Buffer
			slog.New(slog.NewJSONHandler(&buf, nil)).Info("m", "v", sa, "t", token)
			payload = buf.String()
		}

		var out bytes.Buffer
		if _, err := r.NewWriter(&out).Write([]byte(prefix + payload + suffix)); err != nil {
			t.Fatalf("Write: %v", err)
		}

		got := out.String()
		for _, needle := range append([]string{token, fixtureKeyID}, keyLines...) {
			if strings.Contains(got, needle) {
				t.Fatalf("a credential fragment survived (encoding %d)", encoding%6)
			}
		}
	})
}

// benchmarkLine is a typical debug log line: no credential in it.
var benchmarkLine = []byte(`time=2026-12-05T10:00:00.000Z level=DEBUG source=/src/app/handler.go:232 msg="building request" user="&{ID:0123456789 Email:jane.doe@example.com Name:Jane Doe Active:true}"` + "\n")

func BenchmarkWriterClean(b *testing.B) {
	sa, _ := serviceAccountJSON(b)
	r := NewRegistry(WithFragmenter(keyFields))
	r.Register(sa, "SENTINELbench0123456789abcdef")

	w := r.NewWriter(io.Discard)
	b.ReportAllocs()
	b.SetBytes(int64(len(benchmarkLine)))

	for b.Loop() {
		_, _ = w.Write(benchmarkLine)
	}
}

func BenchmarkWriterWithCredential(b *testing.B) {
	sa, _ := serviceAccountJSON(b)
	token := "SENTINELbench0123456789abcdef"
	r := NewRegistry(WithFragmenter(keyFields))
	r.Register(sa, token)

	line := append(bytes.Clone(benchmarkLine[:len(benchmarkLine)-1]), []byte(" token="+token+"\n")...)
	w := r.NewWriter(io.Discard)
	b.ReportAllocs()
	b.SetBytes(int64(len(line)))

	for b.Loop() {
		_, _ = w.Write(line)
	}
}
