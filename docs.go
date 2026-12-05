// Package secret keeps credentials — tokens, passwords, private keys — out of
// every output of a program: logs, error messages and command output, at any
// log level.
//
// It works in two independent layers, so that a leak needs both to fail:
//
//   - [String] holds a credential and cannot print it. Every formatting path —
//     fmt verbs, log/slog, encoding/json, encoding.TextMarshaler and YAML —
//     renders it as [Redacted].
//   - [Writer] removes every registered credential, and the forms a log
//     handler may re-encode it in, from the bytes written through it.
//
// Creating a String registers its value, so a credential is known to every
// Writer from the moment it exists, not when some call site remembers to
// register it.
//
// # Installing
//
// The package uses the standard library only:
//
//	go get github.com/slashdevops/secret@latest
//
// Update to the latest release with:
//
//	go get -u github.com/slashdevops/secret@latest
//
// # Getting started
//
// Put a Writer in front of the program's output, before anything is written,
// and hold every credential in a String:
//
//	logger := slog.New(slog.NewJSONHandler(secret.NewWriter(os.Stdout), nil))
//	slog.SetDefault(logger)
//
//	token := secret.New(os.Getenv("API_TOKEN"))
//	slog.Info("config", "token", token) // "token":"[REDACTED]"
//
//	req.Header.Set("Authorization", "Bearer "+token.Reveal())
//
//	// A credential that comes back inside an error is removed too.
//	slog.Error("request failed", "error", err) // "... invalid token [REDACTED]"
//
// # Holding credentials
//
// A String's value is behind a pointer, so reflection-based printing of a
// struct that holds it in an unexported field shows an address, never the
// value. The only way to read it is [String.Reveal]; call it only where the
// value is consumed, such as an HTTP Authorization header.
//
// A String fills itself from configuration and registers the value as it
// does: it implements [encoding.TextUnmarshaler], for decoders such as
// mapstructure's TextUnmarshallerHookFunc, and the github.com/spf13/pflag Value
// interface, so it can back a command-line flag:
//
//	flags.VarP(&cfg.Token, "token", "t", "API token")
//
// # Scrubbing output
//
// A [Writer] matches within one Write call. The log/slog text and JSON
// handlers and the log package write one record per call, so route those, and
// a CLI framework's output, through Writers:
//
//	log.SetOutput(secret.NewWriter(os.Stderr))
//
// For each registered value a [Registry] matches the value, its JSON-escaped
// and Go-quoted forms, and the fragments its [Fragmenter] returns. The
// default, [RunFragments], returns every run of 16 or more base64 or hex
// characters, which covers each line of a PEM private key however it was
// escaped. [JSONFields] narrows that to named fields of a JSON key file, so
// that its project and client IDs stay readable:
//
//	secret.Configure(secret.WithFragmenter(secret.JSONFields("private_key", "private_key_id")))
//
// [Register] adds a credential that is not held in a String, such as the raw
// bytes handed to a library. [ScrubError] scrubs an error that leaves the
// process without passing a Writer, such as one returned to a serverless
// runtime; errors.Is and errors.As keep working on the result.
//
// # Registries
//
// [New], [String.Set], [String.UnmarshalText] and the package-level functions
// use the default registry, [Default]. [NewRegistry] creates an isolated one.
// [Registry.Configure] changes a registry in place: Writers created earlier
// follow the change, and no registered value is lost. Values can be added,
// never removed.
//
// # Performance
//
// A Writer is cheap enough to sit on every write. A Bloom prefilter over
// sampled 8-byte grams lets output that holds no credential through in about
// 17 ns per log line, without allocating, whatever the number of registered
// values — and it cannot miss a match. Output that holds a credential costs a
// full search and one allocation.
//
// # Limits
//
// A credential is protected by the Writer layer only once it is registered,
// and only in output that passes a Writer in whole records. Values shorter
// than 8 bytes and fragments shorter than 16 bytes are not matched on their
// own, so ordinary words are never redacted. A String still keeps such a
// value from being printed.
//
// The repository's docs directory covers the architecture, the
// implementation guide, the matching algorithm, performance and the security
// model.
package secret
