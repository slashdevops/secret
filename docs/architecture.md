# 🏗️ Architecture

`secret` is one package with three parts: a type that holds a credential, a
registry that knows every credential, and a writer that removes them from
output.

## 🧱 Components

```mermaid
flowchart LR
    subgraph api["📦 package secret"]
        STR["🏷️ String<br/>holds one credential"]
        REG["🗂️ Registry<br/>values + options"]
        M["🔍 matcher<br/>(immutable, internal)"]
        W["🧹 Writer<br/>io.Writer"]
        F["🧩 Fragmenter<br/>RunFragments · JSONFields"]
        SE["🧽 ScrubError / Scrub"]
    end

    STR -- "New · Set · UnmarshalText<br/>register in the default" --> REG
    F -- "configures" --> REG
    REG -- "builds and publishes<br/>(atomic pointer)" --> M
    W -- "loads on every Write" --> M
    SE -- "loads" --> M
```

| Component | Role | Notes |
| --- | --- | --- |
| 🏷️ `String` | Holds a credential; renders `[REDACTED]` everywhere | Value behind a pointer; `Reveal()` is the only way out |
| 🗂️ `Registry` | The set of credential values, and how to derive patterns from them | `Default()` backs `New`; `NewRegistry` for isolation |
| 🧩 `Fragmenter` | Returns the parts of a value that are secret on their own | `RunFragments` (default), `JSONFields(...)` |
| 🔍 matcher | The compiled patterns plus a Bloom prefilter | Rebuilt on `Register`/`Configure`, swapped atomically |
| 🧹 `Writer` | Scrubs each `Write`, then writes once | Holds a `*Registry`, so it follows later changes |
| 🧽 `ScrubError` / `Scrub` | The same for an error or a string | Keep `errors.Is`/`errors.As` working |

## 🧬 Types

```mermaid
classDiagram
    class String {
        -value *string
        +Reveal() string
        +IsZero() bool
        +String() string
        +GoString() string
        +Format(fmt.State, rune)
        +LogValue() slog.Value
        +MarshalJSON() []byte, error
        +MarshalText() []byte, error
        +MarshalYAML() any, error
        +UnmarshalText([]byte) error
        +Set(string) error
        +Type() string
    }
    class Registry {
        -matcher atomic.Pointer~matcher~
        -values map~string~struct
        -fragmenter Fragmenter
        +Register(values ...string)
        +Configure(opts ...Option)
        +NewWriter(io.Writer) *Writer
        +Scrub(string) string
        +ScrubError(error) error
    }
    class Writer {
        -w io.Writer
        -r *Registry
        +Write([]byte) int, error
    }
    class matcher {
        -patterns [][]byte
        -short [][]byte
        -bloom []uint64
    }
    String ..> Registry : registers in Default()
    Registry --> matcher : publishes
    Writer --> Registry : reads on every write
```

## 🔄 Data flow

### Registering a credential

```mermaid
sequenceDiagram
    autonumber
    participant App as 🧑‍💻 program
    participant S as 🏷️ String
    participant R as 🗂️ Registry
    participant M as 🔍 matcher
    App->>S: secret.New(token) / flag Set / config decode
    S->>R: Register(token)
    R->>R: lock · add to values
    R->>M: build: value + escaped + quoted + fragments,<br/>sorted longest first · Bloom filter
    R-->>M: atomic swap (old Writers see it at their next Write)
    S-->>App: String (prints [REDACTED])
```

### Writing output

```mermaid
sequenceDiagram
    autonumber
    participant L as 📝 slog handler
    participant W as 🧹 Writer
    participant M as 🔍 matcher
    participant O as 📤 stdout
    L->>W: Write(record)
    W->>M: load (atomic, no lock)
    alt no candidate in the prefilter
        W->>O: Write(record) unchanged
    else candidate confirmed
        W->>W: replace every pattern with [REDACTED]
        W->>O: Write(scrubbed) — one call
    end
    W-->>L: len(record), nil
```

## 🧵 Concurrency

- A **matcher is immutable**. `Register` and `Configure` build a new one under
  the registry's mutex and publish it with an atomic store.
- **Writers take no lock.** Each `Write` loads the current matcher once, so a
  write sees either the old or the new set of patterns, never a mix.
- **Values are only added.** A credential that was live may still be in a
  buffer or an error about to be written, so removing it would be unsafe.
- A Writer holds its `*Registry`, not a matcher: one created before a value is
  registered, or before `Configure`, still applies both.

## 📐 Design decisions

| Decision | Why |
| --- | --- |
| A **default registry** that `New` registers in | The guarantee must not depend on each call site remembering to register a value. |
| **`Configure` in place**, no `SetDefault` | Writers are often created in package-level variables, before configuration. Replacing the registry would strand them, or drop values registered earlier. |
| Value **behind a pointer** | `fmt` cannot call methods on unexported fields; reflection would print the raw string. A pointer prints an address. |
| **Fragmenter falls back** to `RunFragments` | A mistake over-redacts instead of leaking. |
| `[REDACTED]` as the **replacement** | Nothing in it needs JSON or Go escaping, so a redacted JSON log line stays valid. |
| **No dependencies** | A security library should be easy to audit. pflag and YAML support are plain method sets. |
