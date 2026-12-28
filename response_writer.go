// Copyright 2014 Manu Martinez-Almeida. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package gin

import (
	"bufio"
	"errors"
	"io"
	"net"
	"net/http"
)

const (
	noWritten     = -1
	defaultStatus = http.StatusOK
)

var errHijackAlreadyWritten = errors.New("gin: response body already written")

// ResponseWriter ...
type ResponseWriter interface {
	http.ResponseWriter
	http.Hijacker
	http.Flusher
	http.CloseNotifier //nolint:staticcheck // public API: ResponseWriter keeps CloseNotifier for compatibility

	// Status returns the HTTP response status code of the current request.
	Status() int

	// Size returns the number of bytes already written into the response http body.
	// It returns -1 until headers are written (see WriteHeaderNow and Written).
	Size() int

	// WriteString writes the string into the response body.
	WriteString(string) (int, error)

	// Written returns true if the response headers or body have already been written.
	// Calling WriteHeader (or Context.Status) alone only buffers the status code and
	// leaves Written() false until WriteHeaderNow, Write, WriteString, Flush, or
	// Hijack (when supported) is called.
	Written() bool

	// WriteHeaderNow immediately writes the buffered status code and headers to the
	// underlying http.ResponseWriter and marks the writer as written (Size() becomes
	// 0, Written() becomes true). Subsequent calls are no-ops.
	//
	// Unlike net/http's http.ResponseWriter.WriteHeader, Gin's WriteHeader only
	// buffers the status code so middleware and handlers can override it before the
	// response is committed. Normal Gin handlers do not need to call WriteHeaderNow
	// because Gin calls it automatically when writing a body (Write/WriteString),
	// flushing, calling AbortWithStatus, rendering a no-body status, redirecting, or
	// after the handler chain finishes in Engine.ServeHTTP.
	//
	// Call WriteHeaderNow explicitly when headers must be sent immediately before the
	// handler returns, such as for empty responses in middleware, libraries that
	// interact directly with the underlying http.ResponseWriter (e.g. WebSocket
	// upgrades), or unit tests using CreateTestContext (see its doc comment).
	WriteHeaderNow()

	// Pusher get the http.Pusher for server push
	Pusher() http.Pusher
}

type responseWriter struct {
	http.ResponseWriter
	size   int
	status int
}

var _ ResponseWriter = (*responseWriter)(nil)

func (w *responseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *responseWriter) reset(writer http.ResponseWriter) {
	w.ResponseWriter = writer
	w.size = noWritten
	w.status = defaultStatus
}

// WriteHeader buffers the HTTP status code without immediately writing headers to
// the underlying http.ResponseWriter or setting size to 0 (so Written stays false).
// This deviates from net/http so middleware, handlers, and error paths can override
// the status before headers are committed. Non-positive codes are ignored, and
// attempts to change the status after Written() is true only log a warning. See
// WriteHeaderNow to flush headers.
func (w *responseWriter) WriteHeader(code int) {
	if code > 0 && w.status != code {
		if w.Written() {
			debugPrint(
				"[WARNING] Headers were already written. Wanted to override status code %d with %d",
				w.status,
				code,
			)
			return
		}
		w.status = code
	}
}

// WriteHeaderNow commits the buffered status code and headers to the underlying
// http.ResponseWriter if not already written, setting size to 0 so Written() returns
// true. See ResponseWriter.WriteHeaderNow for when callers should invoke it directly.
func (w *responseWriter) WriteHeaderNow() {
	if !w.Written() {
		w.size = 0
		w.ResponseWriter.WriteHeader(w.status)
	}
}

func (w *responseWriter) Write(data []byte) (n int, err error) {
	w.WriteHeaderNow()
	n, err = w.ResponseWriter.Write(data)
	w.size += n
	return n, err
}

func (w *responseWriter) WriteString(s string) (n int, err error) {
	w.WriteHeaderNow()
	n, err = io.WriteString(w.ResponseWriter, s)
	w.size += n
	return n, err
}

func (w *responseWriter) Status() int {
	return w.status
}

func (w *responseWriter) Size() int {
	return w.size
}

func (w *responseWriter) Written() bool {
	return w.size != noWritten
}

// Hijack implements the http.Hijacker interface.
func (w *responseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	// Allow hijacking before any data is written (size == -1) or after headers are written (size == 0),
	// but not after body data is written (size > 0). For compatibility with websocket libraries (e.g., github.com/coder/websocket)
	if w.size > 0 {
		return nil, nil, errHijackAlreadyWritten
	}
	hijacker, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, http.ErrNotSupported
	}
	if w.size < 0 {
		w.size = 0
	}
	return hijacker.Hijack()
}

// CloseNotify implements the http.CloseNotifier interface.
func (w *responseWriter) CloseNotify() <-chan bool {
	if cn, ok := w.ResponseWriter.(http.CloseNotifier); ok { //nolint:staticcheck // public API: ResponseWriter keeps CloseNotifier for compatibility
		return cn.CloseNotify()
	}
	return nil
}

// Flush implements the http.Flusher interface.
func (w *responseWriter) Flush() {
	w.WriteHeaderNow()
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *responseWriter) Pusher() (pusher http.Pusher) {
	if pusher, ok := w.ResponseWriter.(http.Pusher); ok {
		return pusher
	}
	return nil
}
