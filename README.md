# 🔐 secret

[![Go Reference](https://pkg.go.dev/badge/github.com/slashdevops/secret.svg)](https://pkg.go.dev/github.com/slashdevops/secret)
![GitHub go.mod Go version](https://img.shields.io/github/go-mod/go-version/slashdevops/secret?style=plastic)
[![license](https://img.shields.io/github/license/slashdevops/secret.svg)](https://github.com/slashdevops/secret/blob/main/LICENSE)
[![Release](https://github.com/slashdevops/secret/actions/workflows/release.yml/badge.svg)](https://github.com/slashdevops/secret/actions/workflows/release.yml)
[![release](https://img.shields.io/github/release/slashdevops/secret/all.svg)](https://github.com/slashdevops/secret/releases)
[![CodeQL Advanced](https://github.com/slashdevops/secret/actions/workflows/codeql.yml/badge.svg)](https://github.com/slashdevops/secret/actions/workflows/codeql.yml)

**Keep credentials — tokens, passwords, private keys — out of every output of
a Go program: logs, error messages and command output, at any log level.**

A debug log that dumps the configuration, an error that quotes the request,
an upstream API that echoes the token back: each is a way for a credential to
end up in a log store. `secret` closes them with two independent layers, so a
leak needs both to fail.

| | Layer | What it does |
| --- | --- | --- |
| 🏷️ | **`secret.String`** | A type that cannot print its value. Every `fmt` verb, `log/slog`, JSON, text and YAML render `[REDACTED]` — even inside an unexported struct field. |
| 🧹 | **`secret.Writer`** | An `io.Writer` that removes every registered credential — and its escaped, quoted and private-key-line forms — from anything written through it. |

✅ Standard library only · ✅ Safe for concurrent use · ✅ ~17 ns and zero allocations per clean log line

---

## 📖 Table of contents

- [📦 Install and update](#-install-and-update)
- [🚀 Quick start](#-quick-start)
- [🧭 How it works](#-how-it-works)
- [✨ Features](#-features)
- [⚡ Performance](#-performance)
- [⚠️ Limits](#️-limits)
- [📚 Documentation](#-documentation)
- [🤝 Contributing and security](#-contributing-and-security)

## 📦 Install and update

Requires Go 1.26 or newer.

```bash
# install
go get github.com/slashdevops/secret@latest

# update to the latest release
go get -u github.com/slashdevops/secret@latest

# pin a specific version
go get github.com/slashdevops/secret@v0.0.1
```

Then `import "github.com/slashdevops/secret"`.

## 🚀 Quick start

```go
package main

import (
    "fmt"
    "log/slog"
    "net/http"
    "os"

    "github.com/slashdevops/secret"
)

func main() {
    // 1️⃣ Everything the logger writes passes through a Writer.
    slog.SetDefault(slog.New(slog.NewJSONHandler(secret.NewWriter(os.Stdout), nil)))

    // 2️⃣ Hold the credential as a secret.String from the moment it is read.
    token := secret.New(os.Getenv("API_TOKEN"))
    slog.Info("config", "token", token)
    // {"level":"INFO","msg":"config","token":"[REDACTED]"}

    // 3️⃣ Reveal it only where it is consumed.
    req, _ := http.NewRequest(http.MethodGet, "https://api.example.com/", nil)
    req.Header.Set("Authorization", "Bearer "+token.Reveal())

    // 4️⃣ Even a credential that comes back inside an error is removed.
    err := fmt.Errorf("401: invalid token %s", token.Reveal())
    slog.Error("request failed", "error", err)
    // {"level":"ERROR","msg":"request failed","error":"401: invalid token [REDACTED]"}
}
```

More runnable examples are on
[pkg.go.dev](https://pkg.go.dev/github.com/slashdevops/secret#pkg-examples)
and in [example_test.go](example_test.go).

## 🧭 How it works

```mermaid
flowchart LR
    subgraph sources["🔑 Where credentials enter"]
        FLAG["🚩 flags<br/>(pflag.Value)"]
        CONF["⚙️ config decoders<br/>(TextUnmarshaler)"]
        CODE["🧑‍💻 secret.New(...)"]
    end

    STR["🏷️ secret.String<br/>never renders its value"]
    REG[("🗂️ Registry<br/>value · escaped and quoted forms · fragments")]

    sources --> STR
    STR -- "registers on creation" --> REG
    STR -- "🔓 Reveal()" --> USE["🌐 HTTP header,<br/>client library"]

    subgraph out["📤 Output"]
        LOG["📝 slog / log records"]
        CLI["💻 CLI output"]
    end
    out --> W["🧹 secret.Writer"] --> STD["stdout / stderr"]
    REG -. matches .-> W

    ERR["❗ returned error"] --> SE["🧽 secret.ScrubError"] --> RT["☁️ runtime"]
    REG -. matches .-> SE
```

Every write takes the fast path unless it might hold a credential:

```mermaid
flowchart TD
    A["📝 Write(p)"] --> B{"🔎 Bloom prefilter<br/>sampled 8-byte grams"}
    B -- "no candidate<br/>(almost every write)" --> C["⚡ write p unchanged<br/>~17 ns, 0 allocations"]
    B -- "maybe" --> D{"🔍 full search"}
    D -- "false alarm" --> C
    D -- "match" --> E["🧹 replace with [REDACTED]<br/>longest pattern first"] --> F["✍️ write once"]
```

The prefilter **cannot miss** a match — see
[docs/how-it-works.md](docs/how-it-works.md) for the proof.

## ✨ Features

- 🏷️ **`secret.String`** — renders `[REDACTED]` (or `""` when empty) through
  `fmt` (every verb, including `%x`, `%q` and `%#v`), `slog.LogValuer`,
  `json.Marshaler`, `encoding.TextMarshaler` and the YAML marshaler. Its value
  sits behind a pointer, so reflection prints an address. Read it only with
  `Reveal()`.
- ⚙️ **Fills itself from configuration** — implements
  `encoding.TextUnmarshaler` (for decoders such as mapstructure's
  `TextUnmarshallerHookFunc`) and the `github.com/spf13/pflag` `Value`
  interface (`flags.VarP(&cfg.Token, "token", "t", "API token")`). Both
  register the value.
- 🧹 **`secret.Writer`** — removes every registered value, its JSON-escaped
  and Go-quoted forms and its fragments, then writes once. JSON log lines stay
  valid: `[REDACTED]` needs no escaping.
- 🧩 **Fragments** — by default every run of 16+ base64 or hex characters is
  matched on its own, so each line of a PEM private key is caught however it
  was escaped. `secret.JSONFields("private_key", "private_key_id")` narrows it
  to the secret fields of a key file, so its project and client IDs stay
  readable.
- 🧽 **`secret.ScrubError`** — for an error that leaves the process without
  passing a Writer; `errors.Is` and `errors.As` keep working.
- 🗂️ **`secret.Registry`** — `secret.New` uses the default; `NewRegistry`
  gives an isolated one. `Configure` works in place: existing Writers follow,
  and no registered value is lost.

## ⚡ Performance

Apple M5 Pro, Go 1.27, a service-account key and a token registered
(`go test -run '^$' -bench . -benchmem`):

| Benchmark | Time | Throughput | Allocations |
| --- | ---: | ---: | ---: |
| 🟢 Writer, clean log line | 16.8 ns | 10.3 GB/s | 0 |
| 🟢 Writer, clean, 1 000 values registered | 16.8 ns | 10.3 GB/s | 0 |
| 🟢 Writer, clean, 256 KiB payload | 23.4 µs | 11.2 GB/s | 0 |
| 🟢 `slog` JSON handler, direct → through a Writer | 334 → 345 ns | | 0 → 0 |
| 🟢 `Scrub` / `ScrubError`, clean | 17.5 / 6.7 ns | | 0 / 0 |
| 🟠 Writer, line holding a credential | 0.8–1.1 µs | | 1 |
| 🔵 `Register` a key file (once per credential) | 45 µs | | |

Details and methodology: [docs/performance.md](docs/performance.md).

## ⚠️ Limits

- 🧱 A Writer matches **within one `Write` call**. The `log/slog` text and JSON
  handlers and the `log` package write one record per call; route only such
  writers through it.
- 🗂️ A credential is protected by the Writer **once it is registered**: hold
  it in a `secret.String`, or `secret.Register` the raw copy you hand a library.
- 📏 Values under 8 bytes, and fragments under 16 bytes, are not matched on
  their own, so ordinary words are never redacted.
- 🔁 A credential re-encoded in a new way (say, base64 of the whole value) is
  not matched by the Writer; `secret.String` still keeps it from being printed.

The full threat model: [docs/security-model.md](docs/security-model.md).

## 📚 Documentation

| | Document | What's in it |
| --- | --- | --- |
| 🗺️ | [docs/README.md](docs/README.md) | Index and reading order |
| 🏗️ | [docs/architecture.md](docs/architecture.md) | Components, types and data flow |
| 🧑‍💻 | [docs/implementation.md](docs/implementation.md) | Wiring a program end to end: loggers, CLIs, config, HTTP, serverless, lint, tests |
| ⚙️ | [docs/how-it-works.md](docs/how-it-works.md) | What is matched, fragmenters, the prefilter and its proof |
| ⚡ | [docs/performance.md](docs/performance.md) | Benchmarks and how to read them |
| 🛡️ | [docs/security-model.md](docs/security-model.md) | Guarantees, threat model and limits |
| 📘 | [pkg.go.dev](https://pkg.go.dev/github.com/slashdevops/secret) | API reference and runnable examples |

## 🤝 Contributing and security

- 🛠️ Contributions are welcome — read [CONTRIBUTING.md](CONTRIBUTING.md). Every
  commit is signed off under the [DCO](DCO.md) (`git commit -s`).
- 🔒 Found a way to make the library let a credential through? **Report it
  privately** — see [SECURITY.md](SECURITY.md).
- 🤝 [Code of Conduct](CODE_OF_CONDUCT.md).

## 📄 License

[Apache License 2.0](LICENSE)
