# 📚 secret — documentation

Reference documentation for `github.com/slashdevops/secret`, a Go library that
keeps credentials out of every output of a program. The API reference and
runnable examples are on
[pkg.go.dev](https://pkg.go.dev/github.com/slashdevops/secret).

## 📦 Install and update

```bash
go get github.com/slashdevops/secret@latest      # install
go get -u github.com/slashdevops/secret@latest   # update to the latest release
```

## 🗺️ Reading order

```mermaid
flowchart LR
    A["🏗️ architecture.md<br/>what the pieces are"] --> B["🧑‍💻 implementation.md<br/>wire it into a program"]
    B --> C["⚙️ how-it-works.md<br/>what is matched, and why it can't miss"]
    C --> D["⚡ performance.md<br/>what it costs"]
    C --> E["🛡️ security-model.md<br/>what it guarantees, and what not"]
```

| | Document | Read it to… |
| --- | --- | --- |
| 🏗️ | [architecture.md](architecture.md) | understand the two layers, the types and how data flows between them |
| 🧑‍💻 | [implementation.md](implementation.md) | protect a real program: loggers, CLI frameworks, configuration, HTTP clients, serverless handlers, lint rules and an end-to-end test |
| ⚙️ | [how-it-works.md](how-it-works.md) | know exactly what a Writer removes, choose a fragmenter, and see why the prefilter cannot miss a match |
| ⚡ | [performance.md](performance.md) | see the benchmarks and what each one means for your program |
| 🛡️ | [security-model.md](security-model.md) | know what is guaranteed, the threats it covers, and its limits |

## 🧠 The idea in one picture

```mermaid
flowchart TB
    subgraph L1["🏷️ Layer 1 — the type"]
        S["secret.String<br/>prints [REDACTED]"]
    end
    subgraph L2["🧹 Layer 2 — the output"]
        W["secret.Writer<br/>removes registered values"]
    end
    C["🔑 credential"] --> S
    S -- "registers" --> W
    S -- "🔓 Reveal() at the point of use" --> U["🌐 consumer"]
    U -. "echoed back in an error" .-> W
    W --> O["📤 logs · stderr · CLI output"]
```

A leak needs **both** layers to fail: a credential that is neither held in a
`String` nor registered, written by a path that bypasses the Writer.
