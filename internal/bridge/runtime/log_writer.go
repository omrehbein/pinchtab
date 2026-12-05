package runtime

import (
	"bytes"
	"fmt"
	"io"
	"sync/atomic"
)

type prefixedLogWriter struct {
	dst      io.Writer
	prefix   string
	buf      []byte
	endpoint atomic.Pointer[string]
}

func newPrefixedLogWriter(dst io.Writer, prefix string) *prefixedLogWriter {
	return &prefixedLogWriter{dst: dst, prefix: prefix, buf: make([]byte, 0, 1024)}
}

func (w *prefixedLogWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		idx := bytes.IndexByte(w.buf, '\n')
		if idx < 0 {
			break
		}
		line := w.buf[:idx]
		if value, ok := bytes.CutPrefix(line, []byte("DevTools listening on")); ok {
			endpoint := string(bytes.TrimSpace(value))
			w.endpoint.CompareAndSwap(nil, &endpoint)
		}
		w.buf = w.buf[idx+1:]
		if len(line) > 0 {
			if _, err := fmt.Fprintf(w.dst, "%s: %s\n", w.prefix, string(line)); err != nil {
				return 0, err
			}
		}
	}
	return len(p), nil
}
