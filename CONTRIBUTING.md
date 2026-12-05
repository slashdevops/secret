# 🛠️ Contributing

`secret` is [Apache 2.0 licensed](LICENSE) and accepts contributions through
GitHub pull requests. Improvements to documentation and issues are as welcome
as code.

> [!IMPORTANT]
> This library keeps credentials out of program output, so a bug can leak one.
> **Found a way to make it let a credential through?** That is a vulnerability:
> report it privately, as [SECURITY.md](SECURITY.md) explains, not in an issue
> or a pull request.

## 🔄 How a change gets in

```mermaid
flowchart LR
    I["💬 issue or discussion"] --> B["🌿 branch from main"]
    B --> T["🧪 test first<br/>(red, then green)"]
    T --> C["✍️ commit -s<br/>(DCO)"]
    C --> P["📬 pull request"]
    P --> CI{"⚙️ checks<br/>lint · race tests · coverage ≥ 90% · CodeQL · DCO"}
    CI -- pass --> R["👀 review"] --> M["✅ merge"]
    CI -- fail --> T
```

## ✍️ Developer Certificate of Origin

Every commit must be signed off under the [DCO](DCO.md): `git commit -s`. The
sign-off uses your real name; the maintainer checks it against your GitHub
profile before merging.

## 🧪 Running the checks locally

Prerequisites: [Go](https://go.dev/dl/) 1.26 or newer, and
[golangci-lint](https://golangci-lint.run/) v2.

```bash
go vet ./...
golangci-lint run ./...
go test -race -coverprofile=coverage.txt -covermode=atomic ./...

# after changing how values are matched
go test -run '^$' -fuzz FuzzWriter -fuzztime 30s
go test -run '^$' -bench . -benchmem     # compare before and after
```

## ✅ What makes a pull request easy to accept

- A described problem, and a test that fails without the change.
- Tests for the new code, table-driven where it fits, passing under `-race`.
- No new dependency: the module uses the standard library only, tests included.
- No regression in the benchmarks for a change to the matcher. Clean output
  must keep costing no allocation.
- The [invariants](DEVELOPMENT_GUIDELINES.md#invariants) still hold.
- Exported identifiers documented; docs and examples updated with behaviour.
- [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments) and the
  [Google Go Style Guide](https://google.github.io/styleguide/go/guide).

### 📝 Commit messages

Follow [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/):
`feat:`, `fix:`, `docs:`, `perf:`, `test:`, `chore:`. Explain *why* in the
body.

## 📚 Understanding the code

Start with [docs/architecture.md](docs/architecture.md), then
[docs/how-it-works.md](docs/how-it-works.md).

## 🤝 Code of Conduct

This project follows the [Code of Conduct](CODE_OF_CONDUCT.md).
