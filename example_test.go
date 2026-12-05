package secret_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/slashdevops/secret"
)

// withoutTime drops the time attribute, so the examples' output is stable.
func withoutTime(groups []string, a slog.Attr) slog.Attr {
	if len(groups) == 0 && a.Key == slog.TimeKey {
		return slog.Attr{}
	}

	return a
}

func ExampleNew() {
	token := secret.New("example-access-token-0123456789")

	fmt.Println(token)
	fmt.Printf("%#v %q %x\n", token, token, token)

	config, _ := json.Marshal(struct {
		Token secret.String `json:"token"`
	}{token})
	fmt.Println(string(config))

	// Reveal only where the value is consumed, such as a request header.
	fmt.Println(len(token.Reveal()))

	// Output:
	// [REDACTED]
	// [REDACTED] [REDACTED] [REDACTED]
	// {"token":"[REDACTED]"}
	// 31
}

func ExampleNewWriter() {
	token := secret.New("example-access-token-0123456789")

	// Route a logger through a Writer: anything it writes is scrubbed, even
	// a credential that reached it inside an error from another system.
	logger := slog.New(slog.NewTextHandler(secret.NewWriter(os.Stdout),
		&slog.HandlerOptions{ReplaceAttr: withoutTime}))

	err := fmt.Errorf("401 Unauthorized: invalid token %q", token.Reveal())
	logger.Error("request failed", "error", err)

	// Output:
	// level=ERROR msg="request failed" error="401 Unauthorized: invalid token \"[REDACTED]\""
}

func ExampleRegistry() {
	// A Registry of its own, for a component that must not share the
	// process-wide default.
	r := secret.NewRegistry()
	r.Register("example-api-key-0123456789")

	fmt.Println(r.Scrub("calling https://api.example.com/?key=example-api-key-0123456789"))

	// Output:
	// calling https://api.example.com/?key=[REDACTED]
}

func ExampleJSONFields() {
	// A key file holds secret fields among identifiers that must stay
	// readable in logs.
	keyFile := `{"type":"service_account","project_id":"example-project-prod-4711",` +
		`"private_key_id":"0123456789abcdef0123456789abcdef01234567"}`

	r := secret.NewRegistry(secret.WithFragmenter(secret.JSONFields("private_key", "private_key_id")))
	r.Register(keyFile)

	fmt.Println(r.Scrub("project example-project-prod-4711, key 0123456789abcdef0123456789abcdef01234567"))

	// Output:
	// project example-project-prod-4711, key [REDACTED]
}

func ExampleConfigure() {
	// Configure the default registry once, early. Values registered before
	// or after are matched the same way, and existing Writers follow.
	secret.Configure(secret.WithFragmenter(secret.JSONFields("private_key", "private_key_id")))
	defer secret.Configure(secret.WithFragmenter(nil))

	key := secret.New(`{"private_key_id":"fedcba9876543210fedcba9876543210fedcba98"}`)
	_ = key

	fmt.Println(secret.Scrub("key id fedcba9876543210fedcba9876543210fedcba98"))

	// Output:
	// key id [REDACTED]
}

func ExampleScrubError() {
	secret.Register("example-access-token-0123456789")

	base := errors.New("unauthorized")
	err := fmt.Errorf("token example-access-token-0123456789 rejected: %w", base)

	// For an error that leaves the process without passing a Writer.
	scrubbed := secret.ScrubError(err)
	fmt.Println(scrubbed)
	fmt.Println(errors.Is(scrubbed, base))

	// Output:
	// token [REDACTED] rejected: unauthorized
	// true
}

func ExampleString_Reveal() {
	password := secret.New("correct-horse-battery-staple")

	// The only way to read the value.
	fmt.Println(password.Reveal())
	fmt.Println(password.IsZero(), secret.String{}.IsZero())

	// Output:
	// correct-horse-battery-staple
	// false true
}

func ExampleString_Set() {
	// String implements the pflag Value interface, so a flag can fill it:
	//
	//	flags.VarP(&cfg.Token, "token", "t", "API token")
	//
	// Set is what the flag package calls; it registers the value.
	var token secret.String
	_ = token.Set("token-from-the-command-line-42")

	fmt.Println(token, token.Type())
	fmt.Println(secret.Scrub("echo token-from-the-command-line-42"))

	// Output:
	// [REDACTED] string
	// echo [REDACTED]
}

func ExampleString_UnmarshalText() {
	// Configuration decoders that honour encoding.TextUnmarshaler fill a
	// String directly from a file or an environment variable.
	var cfg struct {
		Token secret.String
	}
	_ = cfg.Token.UnmarshalText([]byte("token-from-the-config-file-42"))

	fmt.Printf("%+v\n", cfg)

	// Output:
	// {Token:[REDACTED]}
}

func ExampleRegistry_NewWriter() {
	r := secret.NewRegistry()
	w := r.NewWriter(os.Stdout)

	// Values registered after the Writer was created are removed too.
	r.Register("registered-later-0123456789")

	_, _ = fmt.Fprintln(w, "value: registered-later-0123456789")

	// Output:
	// value: [REDACTED]
}

func ExampleRunFragments() {
	// Each line of a PEM key is a fragment, so a key is caught even when
	// only some of its lines reach the output.
	key := "-----BEGIN PRIVATE KEY-----\nMIIEvQIBADANBgkqhkiG9w0BAQEFAASC\nBKcwggSjAgEAAoIBAQC7\n-----END PRIVATE KEY-----\n"

	for _, fragment := range secret.RunFragments(key) {
		fmt.Println(fragment)
	}

	// Output:
	// MIIEvQIBADANBgkqhkiG9w0BAQEFAASC
	// BKcwggSjAgEAAoIBAQC7
}
