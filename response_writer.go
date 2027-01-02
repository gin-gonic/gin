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
	"sync"
)

const (
	noWritten     = -1
	defaultStatus = http.StatusOK

	// minReadFromSize is the size of net/http's write buffer. Write sends a
	// smaller file together with the header in one system call.
	minReadFromSize = 4 << 10

	// readFromPrefix is how much of a file ReadFrom sends through Write first.
	readFromPrefix = 512
)

// copyBufPool holds the buffers of copyThroughWrite. io.CopyBuffer ignores the
// buffer of its caller when the writer has a ReadFrom method.
var copyBufPool = sync.Pool{
	New: func() any {
		buf := make([]byte, 32<<10)
		return &buf
	},
}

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
	// See Written()
	Size() int

	// WriteString writes the string into the response body.
	WriteString(string) (int, error)

	// Written returns true if the response body was already written.
	Written() bool

	// WriteHeaderNow forces to write the http header (status code + headers).
	WriteHeaderNow()

	// Pusher get the http.Pusher for server push
	Pusher() http.Pusher
}

type responseWriter struct {
	http.ResponseWriter
	size   int
	status int
}

var (
	_ ResponseWriter = (*responseWriter)(nil)
	_ io.ReaderFrom  = (*responseWriter)(nil)
)

func (w *responseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *responseWriter) reset(writer http.ResponseWriter) {
	w.ResponseWriter = writer
	w.size = noWritten
	w.status = defaultStatus
}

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

// ReadFrom implements the io.ReaderFrom interface, which http.ServeContent uses
// through io.CopyN. A file on disk is passed on to the underlying writer, so that
// net/http can send it with sendfile(2) where the system supports it. Any other
// reader is copied through Write.
//
// It is deliberately kept out of ResponseWriter: a writer that embeds
// ResponseWriter to change or record the body, such as a gzip middleware, would
// inherit it, and io.Copy would then bypass the Write method of that writer.
func (w *responseWriter) ReadFrom(r io.Reader) (n int64, err error) {
	if lr, ok := r.(*io.LimitedReader); !ok || lr.N < minReadFromSize || !isOSFile(lr.R) {
		return w.copyThroughWrite(r)
	}
	// Start with Write, so that the header is only sent once the file could be
	// read: until then the handler may still answer with an error. Write also
	// returns an error on a hijacked connection, where net/http's ReadFrom panics.
	n, err = w.copyThroughWrite(io.LimitReader(r, readFromPrefix))
	if err != nil || n < readFromPrefix {
		return n, err
	}
	rest, err := io.Copy(w.ResponseWriter, r)
	w.size += int(rest)
	return n + rest, err
}

// copyThroughWrite copies r to w with Write only.
func (w *responseWriter) copyThroughWrite(r io.Reader) (int64, error) {
	buf := copyBufPool.Get().(*[]byte)
	defer copyBufPool.Put(buf)
	return io.CopyBuffer(struct{ io.Writer }{w}, r, *buf)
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
