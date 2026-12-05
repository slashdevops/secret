# Development Guidelines

This document contains the critical information about working with the project codebase.
Follows these guidelines precisely to ensure consistency and maintainability of the code.

## Stack

- Language: Go (Go 1.26+)
- Framework: Go standard library only; this module has no dependencies, and tests use none either
- Testing: Go's built-in testing package
- Lint: golangci-lint, with the linters `.golangci.yaml` enables, in the pull request workflow
- Dependency Management: Go modules
- Version Control: Git
- Documentation: go doc
- Code Review: Pull requests on GitHub
- CI/CD: GitHub Actions

## Project Structure

Since this is a library build in native go, the files are mostly organized following the standard Go project layout with some additional folders for specific functionalities.

- Library files are located in the root directory.
- example_test.go contains runnable examples, shown on pkg.go.dev.
- docs/ contains additional documentation.
- .github/ contains GitHub-specific files such as workflows for CI/CD.
- .gitignore specifies files and directories to be ignored by Git.
- .vscode/ contains Visual Studio Code configuration files.
- LICENSE is the license file for the project.
- README.md provides an overview of the project, installation instructions, usage examples, and other relevant information.
- go.mod and go.sum manage the project's dependencies.
- \*.go files contain the main source code of the library.
- \*\_test.go files contain the test cases for the library.

## Code Style

- Follow Go's idiomatic style defined in
  - #fetch https://google.github.io/styleguide/go/guide
  - #fetch https://google.github.io/styleguide/go/decisions
  - #fetch https://google.github.io/styleguide/go/best-practices
  - #fetch https://golang.org/doc/effective_go.html
- Use meaningful names for variables, functions, and packages.
- Keep functions small and focused on a single task.
- Use comments to explain complex logic or decisions.
- Use dependency injection for services and repositories to facilitate testing and maintainability.
- don't use `interface{}` instead use `any` for better readability.

## Invariants

This library protects credentials, so a mistake leaks one. Keep these true:

- Every formatting method of `String` renders `Redacted` (or `""` when empty), never the value.
- A `Writer` never writes a registered value or any of its derived forms; when unsure, redact.
- A `Fragmenter` that does not recognise a value falls back to `RunFragments`.
- The prefilter never misses a match: `TestPrefilterNeverMissesAMatch` must stay green.
- `Configure` never loses a registered value, and existing Writers follow it.
- Writing output that holds no credential does not allocate: `TestWriterCleanPathDoesNotAllocate`.

## Testing

- Table-driven tests; `-race` always: `go test -race ./...`.
- Run the fuzz target after changing matching: `go test -run '^$' -fuzz FuzzWriter -fuzztime 30s`.
- Measure before and after a change to the matcher: `go test -run '^$' -bench .`.
- Coverage is gated at 90% (`.testcoverage.yml`).
