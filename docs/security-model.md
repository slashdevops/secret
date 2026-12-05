# 🛡️ Security model

What `secret` guarantees, against what, and where its protection ends. Report
anything that breaks a guarantee privately — see [SECURITY.md](../SECURITY.md).

## ✅ Guarantees

| | Guarantee | Enforced by |
| --- | --- | --- |
| 🏷️ | A non-empty `String` never renders its value through `fmt` (any verb), `log/slog`, `encoding/json`, `encoding.TextMarshaler`, YAML, or reflection on a struct holding it in any field | `TestStringNeverRendersItsValue` |
| 🧹 | A `Writer` never writes, within one `Write` call, a registered value, its JSON-escaped or Go-quoted form, or a fragment of 16+ bytes in any of those forms | `TestWriterRemovesEveryEncoding`, `FuzzWriter` |
| 🔎 | The prefilter never skips a write that holds a pattern | `TestPrefilterNeverMissesAMatch`, [the proof](how-it-works.md#-why-it-cannot-miss-a-match) |
| 🔁 | A `Writer` applies values registered and configuration applied after it was created; `Configure` never loses a value | `TestWriterSeesLaterRegistrationAndConfiguration` |
| 🧽 | `ScrubError` returns an error whose message holds no registered value, and that unwraps to the original | `TestScrubErrorKeepsTheErrorChain` |
| 🧵 | All of the above hold under concurrent writes, registrations and configuration | `TestWriterIsSafeForConcurrentUse` under `-race` |

## 🎭 Threats

```mermaid
flowchart LR
    subgraph threats["⚠️ How credentials reach output"]
        T1["📋 config dumped<br/>at debug level"]
        T2["🧾 error that quotes<br/>the input"]
        T3["🔁 upstream API<br/>echoes the token"]
        T4["🐞 value revealed,<br/>then logged"]
        T5["📄 key passed where<br/>a path belongs"]
    end
    T1 -- "🏷️ String prints [REDACTED]" --> X["🛑 blocked"]
    T2 -- "🧹 Writer removes it" --> X
    T3 -- "🧹 Writer removes it" --> X
    T4 -- "🧹 Writer removes it" --> X
    T5 -- "🧹 Writer removes it,<br/>once registered" --> X
```

| Threat | Layer that stops it |
| --- | --- |
| A struct or config holding a credential is logged | 🏷️ `String` |
| A credential is formatted into an error, then logged | 🧹 `Writer` (`String` too, unless revealed) |
| A remote service echoes the credential in a response that is logged | 🧹 `Writer` |
| A developer logs `Reveal()` by mistake | 🧹 `Writer` |
| A credential is returned in an error to a runtime | 🧽 `ScrubError` |
| A JSON key is logged with escaped newlines, or one line of it appears | 🧹 `Writer` (encoded forms, fragments) |

## 🚧 Limits

| | Limit | What to do |
| --- | --- | --- |
| 🗂️ | A credential is protected by the Writer only **once registered** | Hold it in a `String` from the moment it is read; `Register` raw copies |
| 🧱 | A Writer matches **within one `Write` call** | Route only writers that emit whole records (slog, log); buffer others |
| 🚪 | Output that **bypasses** the Writers is not scrubbed | Install Writers first; forbid `fmt.Print*`, `os.Stdout`/`os.Stderr` in lint |
| 📚 | Third-party code writing to `os.Stderr` itself | Do not enable library wire or debug logging |
| 📏 | Values under 8 bytes, fragments under 16 bytes | A `String` still never prints them |
| 🔁 | New encodings (base64 of the whole value, URL-encoding of special characters) | Register the encoded form too, or keep the value in a `String` |
| 💥 | Go runtime fatal errors write to file descriptor 2 directly | Their tracebacks print stack frames, not string contents |
| 🧠 | Memory: values stay in the process for its lifetime | Out of scope: this library protects output, not memory |

## 🙅 Out of scope

- Protecting credentials **in memory** (swapping, core dumps, debuggers).
- Protecting credentials **in transit** or **at rest**.
- Detecting credentials that were **never registered** — this is not a secret
  scanner.
