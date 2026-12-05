# ⚡ Performance

A Writer sits in front of every log line a program writes, so its cost on
**clean output** — almost all output — is what matters. The design goal:
nearly free, with no allocation, whatever is registered.

## 📊 Results

Apple M5 Pro, Go 1.27, macOS. Registered: a 2048-bit RSA service-account key
file and a token. `go test -run '^$' -bench . -benchmem`:

| Benchmark | ns/op | Throughput | B/op | allocs/op |
| --- | ---: | ---: | ---: | ---: |
| 🟢 `WriterClean` — a typical debug line | 16.8 | 10.3 GB/s | 0 | 0 |
| 🟢 `WriterCleanBySize/64B` | 7.5 | 8.5 GB/s | 0 | 0 |
| 🟢 `WriterCleanBySize/1024B` | 93.9 | 10.9 GB/s | 0 | 0 |
| 🟢 `WriterCleanBySize/262144B` | 23 436 | 11.2 GB/s | 0 | 0 |
| 🟢 `WriterCleanByRegisteredValues/1` | 16.8 | 10.3 GB/s | 0 | 0 |
| 🟢 `WriterCleanByRegisteredValues/1000` | 16.8 | 10.3 GB/s | 0 | 0 |
| 🟢 `WriterParallel` (15 goroutines) | 1.7 | 99.6 GB/s | 0 | 0 |
| 🟢 `SlogThroughWriter/direct` | 333.8 | | 0 | 0 |
| 🟢 `SlogThroughWriter/secretWriter` | 345.1 | | 0 | 0 |
| 🟢 `Scrub/clean` | 17.5 | | 0 | 0 |
| 🟢 `ScrubError` (clean error) | 6.7 | | 0 | 0 |
| 🟠 `WriterWithCredential` | 797–1 055 | | 192 | 1 |
| 🟠 `Scrub/dirty` | 46.5 | | 96 | 2 |
| 🔵 `Register/token` (once per credential) | 3 006 | | 34 549 | 36 |
| 🔵 `Register/key-file` (once per credential) | 44 702 | | 109 157 | 480 |
| 🔵 `Register/already-registered` | 7.2 | | 0 | 0 |
| 🔵 `StringFormat` (`%v` of a String) | 31.2 | | 16 | 1 |

🟢 every write · 🟠 only when a credential is present · 🔵 once per value

## 🔍 Reading the numbers

```mermaid
xychart-beta
    title "Clean write cost vs registered values (ns/op)"
    x-axis ["1", "10", "100", "1000"]
    y-axis "ns/op" 0 --> 40
    bar [16.83, 16.81, 16.90, 16.79]
```

- **Flat in the number of values.** The prefilter's cost depends on the line's
  length, not on what is registered.
- **Linear in line length**, at ~11 GB/s: one 8-byte load and two hash bits per
  9 bytes of output.
- **~3% on top of slog.** Formatting a record costs far more than scrubbing it.
- **No contention.** Writers take no lock; parallel writes scale with cores.
- **A credential costs ~1 µs** and one allocation — the full search and the
  replacement. That is the rare path.
- **A false alarm costs ~0.4 µs**: a clean line that shares an 8-byte sequence
  with a registered value takes the full search, then passes unchanged.
- **Registering** builds the matcher once per credential, in microseconds.
  Registering the same value again is a map lookup.

## 🧪 Running them

```bash
go test -run '^$' -bench . -benchmem                 # all
go test -run '^$' -bench WriterClean -count 10 > new.txt
go run golang.org/x/perf/cmd/benchstat@latest old.txt new.txt
```

A change to the matcher must not regress `WriterClean`, and must keep
`TestWriterCleanPathDoesNotAllocate` and `TestScrubCleanPathDoesNotAllocate`
green.
