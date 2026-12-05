package secret

import (
	"io"
)

// Writer removes every credential registered with its [Registry] from the
// bytes written through it, then writes them to the underlying writer in a
// single call.
//
// It is safe for concurrent use if the underlying writer is. It holds no
// state between calls, so a credential split across two Write calls is not
// matched. The log/slog text and JSON handlers and the log package write one
// whole record per call; route through a Writer only writers that do the
// same.
//
// A Writer sees every value registered with its Registry, including values
// registered after the Writer was created, and every change made by
// [Registry.Configure].
type Writer struct {
	w io.Writer
	r *Registry
}

// NewWriter returns a Writer that writes to w and removes the credentials
// registered with the default registry.
func NewWriter(w io.Writer) *Writer {
	return defaultRegistry.NewWriter(w)
}

// NewWriter returns a Writer that writes to w and removes the credentials
// registered with r.
func (r *Registry) NewWriter(w io.Writer) *Writer {
	return &Writer{w: w, r: r}
}

// Write implements io.Writer. It reports len(p) on success even when the
// redacted output written to the underlying writer has a different length.
func (w *Writer) Write(p []byte) (int, error) {
	m := w.r.matcher.Load()
	if m == nil || !m.containsAny(p) {
		return w.w.Write(p)
	}

	if _, err := w.w.Write(m.scrub(p)); err != nil {
		return 0, err
	}

	return len(p), nil
}
