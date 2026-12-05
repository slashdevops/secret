# 🧑‍💻 Implementation guide

How to protect a real program, step by step. Each step closes one path a
credential can take to the output.

```mermaid
flowchart TD
    S1["1️⃣ Install the Writers<br/>before anything is written"] --> S2["2️⃣ Configure the default registry<br/>(only if you need JSONFields)"]
    S2 --> S3["3️⃣ Hold every credential<br/>in a secret.String"]
    S3 --> S4["4️⃣ Reveal only<br/>at the point of use"]
    S4 --> S5["5️⃣ Register raw copies<br/>handed to libraries"]
    S5 --> S6["6️⃣ Scrub errors that<br/>bypass the Writers"]
    S6 --> S7["7️⃣ Forbid the bypasses<br/>in lint"]
    S7 --> S8["8️⃣ Prove it with<br/>an end-to-end test"]
```

## 📦 Install

```bash
go get github.com/slashdevops/secret@latest
```

Update later with `go get -u github.com/slashdevops/secret@latest`.

## 1️⃣ Install the Writers first

Create one Writer per stream, and route **every** output path through them
before the program writes anything — including the error it prints when the
configuration fails to load.

```go
var (
    stdout = secret.NewWriter(os.Stdout)
    stderr = secret.NewWriter(os.Stderr)
)

func main() {
    log.SetOutput(stderr)                                     // the log package
    slog.SetDefault(slog.New(slog.NewTextHandler(stderr, nil))) // until config is read
    // ...read configuration, then install the configured logger:
    slog.SetDefault(slog.New(slog.NewJSONHandler(stdout, &slog.HandlerOptions{Level: level})))
}
```

### 💻 CLI frameworks (cobra)

```go
rootCmd.SetOut(stdout) // help, version, cmd.OutOrStdout()
rootCmd.SetErr(stderr) // cmd.ErrOrStderr()

// cobra prints errors and usage itself; take that over so it goes through
// the Writers in the format you choose.
rootCmd.SilenceErrors = true
rootCmd.SilenceUsage = true

if cmd, err := rootCmd.ExecuteC(); err != nil {
    slog.Error("command failed", "error", err)
    io.WriteString(stderr, cmd.UsageString())
    os.Exit(1)
}
```

> [!TIP]
> Print command output with `fmt.Fprintln(cmd.OutOrStdout(), ...)`, never
> `fmt.Println`: the first goes through the Writer.

## 2️⃣ Configure the default registry (optional)

The default fragmenter, `RunFragments`, errs towards redacting too much. If you
register a JSON key file whose other fields — project ID, client ID, URLs —
appear in ordinary output, narrow it:

```go
secret.Configure(secret.WithFragmenter(
    secret.JSONFields("private_key", "private_key_id"),
))
```

`Configure` works in place: call it at any point; values already registered
are kept and existing Writers follow.

## 3️⃣ Hold every credential in a `secret.String`

From the moment it is read — every source registers the value.

| Source | How |
| --- | --- |
| 🧑‍💻 code | `token := secret.New(value)` |
| 🚩 flag (pflag/cobra) | `flags.VarP(&cfg.Token, "token", "t", "API token")` |
| ⚙️ config decoder (mapstructure) | a `secret.String` field, decoded with `mapstructure.TextUnmarshallerHookFunc()` in the hook chain |
| 🌍 environment | `secret.New(os.Getenv("API_TOKEN"))` |
| 📄 file | `b, err := os.ReadFile(path); key := secret.New(string(b))` |
| ☁️ secret manager | `secret.New(value)` on the value it returns |

```go
type Config struct {
    Endpoint string        `mapstructure:"endpoint"`
    Token    secret.String `mapstructure:"token"`
}

decodeHook := mapstructure.ComposeDecodeHookFunc(
    mapstructure.StringToTimeDurationHookFunc(),
    mapstructure.TextUnmarshallerHookFunc(), // fills secret.String
)
```

> [!IMPORTANT]
> Logging the whole configuration is then safe for the credential fields, but
> prefer a `slog.LogValuer` that lists the fields to log: a field added later
> is then not logged until someone adds it on purpose.

```go
func (c Config) LogValue() slog.Value {
    return slog.GroupValue(
        slog.String("endpoint", c.Endpoint),
        slog.Bool("token_set", !c.Token.IsZero()),
    )
}
```

## 4️⃣ Reveal only at the point of use

```go
req.Header.Set("Authorization", "Bearer "+cfg.Token.Reveal())
```

Never use `Reveal()` to build a log message or an error. Keep the list of
places that call it short, and pin it with a test that parses your module with
`go/parser` and fails on a new call site, so each one is seen in review.

## 5️⃣ Register raw copies

When a library needs the credential as bytes, or you build a derived value,
register what you hand over:

```go
keyBytes := []byte(key.Reveal())
secret.Register(string(keyBytes))
client := sdk.New(sdk.WithCredentialsJSON(keyBytes))
```

## 6️⃣ Scrub errors that bypass the Writers

An error returned to a runtime — a serverless handler, an RPC framework that
serialises it — leaves the process without passing a Writer:

```go
func handler(ctx context.Context) error {
    return secret.ScrubError(run(ctx))
}
```

`errors.Is` and `errors.As` keep working on the result.

## 7️⃣ Forbid the bypasses in lint

With [golangci-lint](https://golangci-lint.run/)'s `forbidigo`, type-aware so
aliases and instances are caught:

```yaml
linters:
  enable: [forbidigo]
  settings:
    forbidigo:
      analyze-types: true
      forbid:
        - pattern: ^print(ln)?$
        - pattern: ^fmt\.Print(f|ln)?$
          msg: write to cmd.OutOrStdout() or log with slog
        - pattern: ^os\.(Stdout|Stderr)$
          msg: use the secret.Writers
        - pattern: ^log\.(Print|Fatal|Panic)(f|ln)?$
        # Add your own libraries' calls that print directly, dump the whole
        # configuration, or turn on HTTP or SDK wire logging.
```

The two places that create the Writers take a
`//nolint:forbidigo // wrapped in a secret.Writer`.

## 8️⃣ Prove it with an end-to-end test

Unit tests check the parts; only running the built program shows that every
path is covered. The pattern:

```mermaid
flowchart LR
    T["🧪 test"] -- "go build" --> B["📦 binary"]
    T -- "fake credentials<br/>(unique sentinels)" --> B
    B -- "requests" --> F["🎭 httptest fakes<br/>(token endpoint, API)"]
    B -- "stdout · stderr" --> T
    F -- "what they received" --> T
    T --> A{"✅ no sentinel in the output<br/>✅ the fakes did receive it"}
```

- Run every credential source (flag, env, file, secret manager) × every log
  level × every format.
- Make the fakes fail (401, rejected token), so error paths run.
- Assert the sentinel **and its fragments** never appear in the output.
- Assert the fakes **did** receive the credential, so the test cannot pass by
  never using it.

## ✅ Checklist

- [ ] Writers installed before the first write, for every stream
- [ ] Every credential is a `secret.String` from the moment it is read
- [ ] Configuration is logged through an allow-listed `LogValue`
- [ ] `Reveal()` only at the point of use, and its call sites are pinned
- [ ] Raw copies handed to libraries are registered
- [ ] Errors leaving through a runtime are scrubbed
- [ ] Lint forbids the bypasses
- [ ] An end-to-end test proves no credential reaches any output
