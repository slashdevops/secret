# 🔒 Security Policy

`secret` exists to keep credentials out of program output. A way to make it let
one through is a **vulnerability**, and we treat it as one.

[![CodeQL Advanced](https://github.com/slashdevops/secret/actions/workflows/codeql.yml/badge.svg)](https://github.com/slashdevops/secret/actions/workflows/codeql.yml)

## 📦 Supported versions

Security fixes go to the latest release only. Upgrade with
`go get -u github.com/slashdevops/secret@latest`.

| Version | Supported |
| ------- | --------- |
| 0.0.x (latest) | ✅ |
| older   | ❌ |

## 🎯 What counts as a vulnerability

**Report privately** anything that breaks a guarantee the library documents:

| | Example |
| --- | --- |
| 🚨 | A non-empty `secret.String` renders its value through any formatting path: an `fmt` verb, `log/slog`, JSON, text or YAML marshalling, reflection. |
| 🚨 | A value registered with a `Registry` — or its JSON-escaped or Go-quoted form, or a fragment of 16 bytes or more — passes a `secret.Writer` within one `Write` call. |
| 🚨 | `ScrubError` returns an error whose message holds a registered value. |
| 🚨 | `Configure` loses a registered value, or a `Writer` misses a value registered after it was created. |
| 🚨 | A data race or panic in the library that can expose a value. |

**Not vulnerabilities** — documented limits, which you can raise as ordinary
issues if you want them changed:

| | Limit |
| --- | --- |
| ℹ️ | A credential never held in a `secret.String` nor registered. |
| ℹ️ | Output that does not pass a `Writer`, or a writer that splits one record across several `Write` calls. |
| ℹ️ | Values shorter than 8 bytes, or fragments shorter than 16 bytes, which are not matched on their own. |
| ℹ️ | A credential re-encoded in a way the library does not derive, such as base64 of the whole value. |

The full threat model is in [docs/security-model.md](docs/security-model.md).

## 📣 Reporting a vulnerability

1. **Do not open a public issue, discussion or pull request.**
2. Report it through
   [GitHub private vulnerability reporting](https://github.com/slashdevops/secret/security/advisories/new).
3. Include:
   - the library version and `go version`;
   - a minimal program or test that reproduces it, **with fake values only** —
     never a real credential;
   - what you expected, and what was written instead.

### ⏱️ What happens next

```mermaid
sequenceDiagram
    autonumber
    participant R as 🧑‍💻 Reporter
    participant M as 🛡️ Maintainer
    participant G as 🐙 GitHub advisory
    R->>G: private report
    G->>M: notification
    M->>R: acknowledgement (target: 3 business days)
    M->>M: reproduce and assess severity (target: 10 business days)
    M->>G: fix in a temporary private fork
    M->>G: release a patched version
    M->>G: publish the advisory, CVE requested, reporter credited
    G-->>R: published
```

- We keep you informed at each step and agree the disclosure date with you.
- Reporters are credited in the advisory unless they ask not to be.
- The targets above are what we aim for; a complex issue can take longer, and
  we will tell you if it does.

## 🛡️ How the project protects itself

- **No dependencies** — standard library only, tests included.
- **CodeQL** on every push, pull request and weekly; **Dependabot** for
  GitHub Actions.
- **Race-checked tests**, a **fuzz target** (`FuzzWriter`) for the matcher, and
  a **90% coverage gate** on every pull request.
- A test that proves the prefilter **cannot miss** a registered value at any
  length or alignment.
- **DCO** sign-off on every commit ([DCO.md](DCO.md)).

## ✅ Using the library safely

Follow [docs/implementation.md](docs/implementation.md): install the Writers
before anything is written, hold every credential in a `secret.String` from
the moment it is read, `Reveal` only where the value is consumed, and forbid
the bypasses in lint.
