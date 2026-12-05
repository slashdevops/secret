package secret

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
)

// The benchmarks below complement BenchmarkWriterClean and
// BenchmarkWriterWithCredential in writer_test.go. Run them all with:
//
//	go test -run '^$' -bench . -benchmem

// BenchmarkWriterCleanBySize measures the clean path, the one almost every
// write takes, across line sizes from a short log line to a large payload.
func BenchmarkWriterCleanBySize(b *testing.B) {
	r := NewRegistry(WithFragmenter(keyFields))
	sa, _ := serviceAccountJSON(b)
	r.Register(sa, "SENTINELbench0123456789abcdef")
	w := r.NewWriter(io.Discard)

	for _, size := range []int{64, 256, 1024, 16 * 1024, 256 * 1024} {
		line := bytes.Repeat([]byte("level=INFO msg=\"request served\" status=200 path=/v1/users "), size/56+1)[:size]

		b.Run(fmt.Sprintf("%dB", size), func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(size))

			for b.Loop() {
				_, _ = w.Write(line)
			}
		})
	}
}

// BenchmarkWriterCleanByRegisteredValues shows that the clean path does not
// grow with the number of registered values: the prefilter's cost is fixed.
func BenchmarkWriterCleanByRegisteredValues(b *testing.B) {
	for _, n := range []int{1, 10, 100, 1000} {
		r := NewRegistry()
		for i := range n {
			r.Register(fmt.Sprintf("SENTINEL%04d-0123456789abcdef", i))
		}
		w := r.NewWriter(io.Discard)

		b.Run(fmt.Sprintf("%d-values", n), func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(benchmarkLine)))

			for b.Loop() {
				_, _ = w.Write(benchmarkLine)
			}
		})
	}
}

// BenchmarkWriterParallel measures the clean path under concurrent writers,
// as when many goroutines log at once: Writers take no lock.
func BenchmarkWriterParallel(b *testing.B) {
	r := NewRegistry(WithFragmenter(keyFields))
	sa, _ := serviceAccountJSON(b)
	r.Register(sa, "SENTINELbench0123456789abcdef")
	w := r.NewWriter(io.Discard)

	b.ReportAllocs()
	b.SetBytes(int64(len(benchmarkLine)))
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			_, _ = w.Write(benchmarkLine)
		}
	})
}

// BenchmarkSlogThroughWriter measures what a Writer adds to a real slog JSON
// handler, against the same handler writing directly.
func BenchmarkSlogThroughWriter(b *testing.B) {
	r := NewRegistry(WithFragmenter(keyFields))
	sa, _ := serviceAccountJSON(b)
	r.Register(sa, "SENTINELbench0123456789abcdef")

	for name, out := range map[string]io.Writer{
		"direct":       io.Discard,
		"secretWriter": r.NewWriter(io.Discard),
	} {
		logger := slog.New(slog.NewJSONHandler(out, nil))

		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				logger.Info("request served", "status", 200, "path", "/v1/users", "user", "jane.doe@example.com")
			}
		})
	}
}

// BenchmarkScrub measures the string API on clean and dirty input.
func BenchmarkScrub(b *testing.B) {
	token := "SENTINELbench0123456789abcdef"
	r := NewRegistry()
	r.Register(token)

	for name, s := range map[string]string{
		"clean": string(benchmarkLine),
		"dirty": "request with token " + token + " failed",
	} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				_ = r.Scrub(s)
			}
		})
	}
}

// BenchmarkScrubError measures ScrubError on an error that holds no
// credential, the common case: it must return the error itself.
func BenchmarkScrubError(b *testing.B) {
	r := NewRegistry()
	r.Register("SENTINELbench0123456789abcdef")
	err := errors.New("connection refused: dial tcp 10.0.0.1:443")

	b.ReportAllocs()

	for b.Loop() {
		_ = r.ScrubError(err)
	}
}

// BenchmarkRegister measures registering a new value, which rebuilds the
// matcher. It happens once per credential, not per write.
func BenchmarkRegister(b *testing.B) {
	sa, _ := serviceAccountJSON(b)

	b.Run("token", func(b *testing.B) {
		b.ReportAllocs()

		i := 0
		for b.Loop() {
			r := NewRegistry()
			r.Register(fmt.Sprintf("SENTINEL%08d-0123456789abcdef", i))
			i++
		}
	})

	b.Run("key-file", func(b *testing.B) {
		b.ReportAllocs()

		for b.Loop() {
			r := NewRegistry(WithFragmenter(keyFields))
			r.Register(sa)
		}
	})

	b.Run("already-registered", func(b *testing.B) {
		r := NewRegistry()
		r.Register(sa)
		b.ReportAllocs()

		for b.Loop() {
			r.Register(sa)
		}
	})
}

// BenchmarkStringFormat measures printing a String, which never touches the
// registry.
func BenchmarkStringFormat(b *testing.B) {
	s := String{value: new(strings.Repeat("x", 32))}

	b.ReportAllocs()

	for b.Loop() {
		_ = fmt.Sprintf("%v", s)
	}
}
