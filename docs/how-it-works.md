# ⚙️ How it works

What a Writer removes, how it finds it fast, and why it cannot miss it.

## 🎯 What a registry matches

For each registered value, a registry builds these patterns:

```mermaid
flowchart LR
    V["🔑 value"] --> P1["the value"]
    V --> P2["JSON-escaped<br/>(HTML escaping on and off)"]
    V --> P3["Go-quoted<br/>(%q, slog text handler)"]
    V --> FR["🧩 Fragmenter"] --> FG["fragments ≥ 16 bytes"]
    FG --> P4["each fragment, raw,<br/>JSON-escaped and Go-quoted"]
    P1 & P2 & P3 & P4 --> SORT["📏 sorted longest first"] --> MATCH["🔍 matcher"]
```

- The **encoded forms** are what a log handler turns a value into: a JSON
  handler escapes `"` and newlines; the text handler and `%q` quote.
- **Fragments** catch part of a value reaching the output on its own — the
  lines of a private key in a "cannot parse key" error, for instance.
- Patterns are replaced **longest first**, so a value is removed whole before
  any of its fragments, and the result does not depend on map order.
- `[REDACTED]` needs no escaping, so a redacted JSON line stays valid JSON.

| Rule | Value | Why |
| --- | --- | --- |
| Shortest value registered | 8 bytes | Shorter values would redact ordinary words. A `String` still never prints them. |
| Shortest fragment matched | 16 bytes | Keeps JSON keys such as `"service_account"` (15) out, every PEM line (64) in. |

## 🧩 Fragmenters

| Fragmenter | Returns | Use for | Trade-off |
| --- | --- | --- | --- |
| `RunFragments` *(default)* | Every run of 16+ characters from `A–Z a–z 0–9 + / = _ -`. A backslash escape (`\n`, `\"`, `A`) ends a run. | Tokens, passwords, PEM keys | Over-redacts: a long identifier inside the value is redacted everywhere |
| `JSONFields(names...)` | The named string fields of a JSON object, decoded, and their runs | Key files with non-secret fields | Anything else falls back to `RunFragments` |

```mermaid
flowchart TD
    V["🔑 registered value"] --> J{"JSON object holding a<br/>named non-empty string field?"}
    J -- yes --> F["those fields, decoded,<br/>+ their RunFragments"]
    J -- no --> R["RunFragments(value)<br/>🛟 safe fallback"]
```

A custom `Fragmenter` must keep that property: **when it does not recognise a
value, fall back to `RunFragments`**, so a mistake over-redacts instead of
leaking.

## ⚡ The prefilter

Almost every write holds no credential, so "nothing here" must be cheap. A
plain search costs one substring search per pattern, and a private key alone
yields about 40 patterns — around 0.6 µs per log line, growing with every
value registered. The prefilter makes the clean case cost the same whatever is
registered.

### Building it

For every pattern of 16 bytes or more, the 8-byte **grams** at offsets 0
to 8 go into a 2¹⁸-bit (32 KiB) Bloom filter with two hash functions. Shorter
patterns (from values of 8–15 bytes) are kept in a separate list.

### Using it

```mermaid
flowchart TD
    A["📝 Write(p)"] --> S{"any short pattern<br/>in p?"}
    S -- yes --> FULL
    S -- no --> G["sample the 8-byte gram at<br/>offsets 0, 9, 18, 27, …"]
    G --> H{"gram in the<br/>Bloom filter?"}
    H -- "none is" --> CLEAN["⚡ clean: write p as is"]
    H -- "one is" --> FULL{"🔍 full search:<br/>any pattern in p?"}
    FULL -- no --> CLEAN
    FULL -- yes --> SCRUB["🧹 replace, write once"]
```

### 🧮 Why it cannot miss a match

Let a pattern of length *L* ≥ 16 start at byte *s* of the output. The samples
sit at multiples of 9, so some sample *k* lies in *[s, s + 8]* — nine
consecutive positions always contain a multiple of 9. Its gram covers bytes
*k … k + 7*, and *k + 7 ≤ s + 15 ≤ s + L − 1*, so the gram lies entirely inside
the pattern, at offset *k − s* ∈ *[0, 8]*. Every such gram was put in the
filter, and a Bloom filter has **no false negatives**. So the full search
runs, and it finds the pattern.

A filter hit only means "maybe": false hits cost time — about 0.4 µs for the
full search — never correctness.

`TestPrefilterNeverMissesAMatch` checks this at every value length from 8 to
80 bytes and every alignment, against a plain search.

## 🔁 Writing

- The Writer loads the registry's current matcher once per `Write`, without a
  lock.
- Clean: `p` is written unchanged — no copy, no allocation.
- Dirty: every pattern found is replaced, longest first, and the result is
  written in **one** call. `Write` returns `len(p)`, as `io.Writer` requires.
- A credential split across two `Write` calls is not matched. The standard
  `slog` handlers and the `log` package write one record per call;
  `TestHandlersWriteOneRecordPerCall` pins that.

## 🧽 Scrub and ScrubError

`Scrub(s)` reads `s` through a read-only view, so a clean string costs no
allocation; a dirty one returns a new string. `ScrubError(err)` returns `err`
itself when its message is clean, or a wrapper whose `Error()` is scrubbed and
whose `Unwrap()` returns `err`.
