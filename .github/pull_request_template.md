## 📝 What and why

<!-- What this changes, and the problem it solves. Link the issue. -->

## 🧪 Tests

<!-- The test that failed before this change, and the output. -->

## ✅ Checklist

- [ ] Every commit is signed off (`git commit -s`, see [DCO.md](../DCO.md))
- [ ] `go test -race ./...` passes, and coverage stays at or above 90%
- [ ] `golangci-lint run ./...` reports no issues
- [ ] For a change to matching: `FuzzWriter` ran, and the benchmarks did not regress (numbers below)
- [ ] Docs and examples are updated
- [ ] No real credential appears anywhere in this pull request
