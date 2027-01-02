// Copyright 2014 Manu Martinez-Almeida. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package gin

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestResponseWriterFlushWithFlusher verifies Flush() calls the underlying Flusher.
func TestResponseWriterFlushWithFlusher(t *testing.T) {
	testWriter := httptest.NewRecorder()
	writer := &responseWriter{ResponseWriter: testWriter}
	writer.Flush()
	assert.True(t, testWriter.Flushed)
}

// TestResponseWriterFlushWithNonFlusher verifies Flush() is a no-op
// when the underlying ResponseWriter does not implement http.Flusher.
// Guards against the panic reported in https://github.com/gin-gonic/gin/issues/4460
func TestResponseWriterFlushWithNonFlusher(t *testing.T) {
	nonFlusher := &nonFlusherWriter{header: http.Header{}}
	writer := &responseWriter{ResponseWriter: nonFlusher}
	require.NotPanics(t, func() {
		writer.Flush()
	})
}

// nonFlusherWriter is a minimal http.ResponseWriter that does NOT implement http.Flusher.
type nonFlusherWriter struct {
	header http.Header
}

func (w *nonFlusherWriter) Header() http.Header         { return w.header }
func (w *nonFlusherWriter) Write(b []byte) (int, error) { return len(b), nil }
func (w *nonFlusherWriter) WriteHeader(code int)        {}

var (
	_ ResponseWriter      = &responseWriter{}
	_ http.ResponseWriter = &responseWriter{}
	_ http.ResponseWriter = ResponseWriter(&responseWriter{})
	_ http.Hijacker       = ResponseWriter(&responseWriter{})
	_ http.Flusher        = ResponseWriter(&responseWriter{})
	_ http.CloseNotifier  = ResponseWriter(&responseWriter{})
)

func init() {
	SetMode(TestMode)
}

func TestResponseWriterUnwrap(t *testing.T) {
	testWriter := httptest.NewRecorder()
	writer := &responseWriter{ResponseWriter: testWriter}
	assert.Same(t, testWriter, writer.Unwrap())
}

func TestResponseWriterReset(t *testing.T) {
	testWriter := httptest.NewRecorder()
	writer := &responseWriter{}
	var w ResponseWriter = writer

	writer.reset(testWriter)
	assert.Equal(t, -1, writer.size)
	assert.Equal(t, http.StatusOK, writer.status)
	assert.Equal(t, testWriter, writer.ResponseWriter)
	assert.Equal(t, -1, w.Size())
	assert.Equal(t, http.StatusOK, w.Status())
	assert.False(t, w.Written())
}

func TestResponseWriterWriteHeader(t *testing.T) {
	testWriter := httptest.NewRecorder()
	writer := &responseWriter{}
	writer.reset(testWriter)
	w := ResponseWriter(writer)

	w.WriteHeader(http.StatusMultipleChoices)
	assert.False(t, w.Written())
	assert.Equal(t, http.StatusMultipleChoices, w.Status())
	assert.NotEqual(t, http.StatusMultipleChoices, testWriter.Code)

	w.WriteHeader(-1)
	assert.Equal(t, http.StatusMultipleChoices, w.Status())
}

func TestResponseWriterWriteHeadersNow(t *testing.T) {
	testWriter := httptest.NewRecorder()
	writer := &responseWriter{}
	writer.reset(testWriter)
	w := ResponseWriter(writer)

	w.WriteHeader(http.StatusMultipleChoices)
	w.WriteHeaderNow()

	assert.True(t, w.Written())
	assert.Equal(t, 0, w.Size())
	assert.Equal(t, http.StatusMultipleChoices, testWriter.Code)

	writer.size = 10
	w.WriteHeaderNow()
	assert.Equal(t, 10, w.Size())
}

func TestResponseWriterWrite(t *testing.T) {
	testWriter := httptest.NewRecorder()
	writer := &responseWriter{}
	writer.reset(testWriter)
	w := ResponseWriter(writer)

	n, err := w.Write([]byte("hola"))
	assert.Equal(t, 4, n)
	assert.Equal(t, 4, w.Size())
	assert.Equal(t, http.StatusOK, w.Status())
	assert.Equal(t, http.StatusOK, testWriter.Code)
	assert.Equal(t, "hola", testWriter.Body.String())
	require.NoError(t, err)

	n, err = w.Write([]byte(" adios"))
	assert.Equal(t, 6, n)
	assert.Equal(t, 10, w.Size())
	assert.Equal(t, "hola adios", testWriter.Body.String())
	require.NoError(t, err)
}

func TestResponseWriterHijack(t *testing.T) {
	testWriter := httptest.NewRecorder()
	writer := &responseWriter{}
	writer.reset(testWriter)
	w := ResponseWriter(writer)

	// httptest.ResponseRecorder doesn't implement http.Hijacker; return
	// http.ErrNotSupported instead of panicking (#4638). On unsupported the
	// writer state stays untouched so the handler can still emit a normal
	// HTTP response as a fallback.
	conn, buf, err := w.Hijack()
	assert.Nil(t, conn)
	assert.Nil(t, buf)
	require.ErrorIs(t, err, http.ErrNotSupported)
	assert.False(t, w.Written())

	// CloseNotify on a non-CloseNotifier returns nil instead of panicking.
	assert.Nil(t, w.CloseNotify())

	w.Flush()
}

type mockHijacker struct {
	*httptest.ResponseRecorder
	hijacked bool
}

// Hijack implements the http.Hijacker interface. It just records that it was called.
func (m *mockHijacker) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	m.hijacked = true
	return nil, nil, nil
}

func TestResponseWriterHijackAfterWrite(t *testing.T) {
	tests := []struct {
		name                      string
		action                    func(w ResponseWriter) error // Action to perform before hijacking
		expectWrittenBeforeHijack bool
		expectHijackSuccess       bool
		expectWrittenAfterHijack  bool
		expectError               error
	}{
		{
			name:                      "hijack before write should succeed",
			action:                    func(w ResponseWriter) error { return nil },
			expectWrittenBeforeHijack: false,
			expectHijackSuccess:       true,
			expectWrittenAfterHijack:  true, // Hijack itself marks the writer as written
			expectError:               nil,
		},
		{
			name: "hijack after write should fail",
			action: func(w ResponseWriter) error {
				_, err := w.Write([]byte("test"))
				return err
			},
			expectWrittenBeforeHijack: true,
			expectHijackSuccess:       false,
			expectWrittenAfterHijack:  true,
			expectError:               errHijackAlreadyWritten,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			hijacker := &mockHijacker{ResponseRecorder: httptest.NewRecorder()}
			writer := &responseWriter{}
			writer.reset(hijacker)
			w := ResponseWriter(writer)

			// Check initial state
			assert.False(t, w.Written(), "should not be written initially")

			// Perform pre-hijack action
			require.NoError(t, tc.action(w), "unexpected error during pre-hijack action")

			// Check state before hijacking
			assert.Equal(
				t,
				tc.expectWrittenBeforeHijack,
				w.Written(),
				"unexpected w.Written() state before hijack",
			)

			// Attempt to hijack
			_, _, hijackErr := w.Hijack()

			// Check results
			require.ErrorIs(t, hijackErr, tc.expectError, "unexpected error from Hijack()")
			assert.Equal(
				t,
				tc.expectHijackSuccess,
				hijacker.hijacked,
				"unexpected hijacker.hijacked state",
			)
			assert.Equal(
				t,
				tc.expectWrittenAfterHijack,
				w.Written(),
				"unexpected w.Written() state after hijack",
			)
		})
	}
}

// TestResponseWriterHijackAfterWriteHeaderNow verifies that hijacking is allowed after
// WriteHeaderNow but blocked after body data is written.
func TestResponseWriterHijackAfterWriteHeaderNow(t *testing.T) {
	tests := []struct {
		name                      string
		action                    func(w ResponseWriter) error
		expectWrittenBeforeHijack bool
		expectHijackSuccess       bool
		expectWrittenAfterHijack  bool
		expectError               error
	}{
		{
			name: "hijack after WriteHeaderNow only should succeed (websocket pattern)",
			action: func(w ResponseWriter) error {
				w.WriteHeaderNow() // Simulate websocket.Accept() behavior
				return nil
			},
			expectWrittenBeforeHijack: true,
			expectHijackSuccess:       true, // NEW BEHAVIOR: allow hijack after just header write
			expectWrittenAfterHijack:  true,
			expectError:               nil,
		},
		{
			name: "hijack after WriteHeaderNow + Write should fail",
			action: func(w ResponseWriter) error {
				w.WriteHeaderNow()
				_, err := w.Write([]byte("test"))
				return err
			},
			expectWrittenBeforeHijack: true,
			expectHijackSuccess:       false,
			expectWrittenAfterHijack:  true,
			expectError:               errHijackAlreadyWritten,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			hijacker := &mockHijacker{ResponseRecorder: httptest.NewRecorder()}
			writer := &responseWriter{}
			writer.reset(hijacker)
			w := ResponseWriter(writer)

			require.NoError(t, tc.action(w), "unexpected error during pre-hijack action")

			assert.Equal(
				t,
				tc.expectWrittenBeforeHijack,
				w.Written(),
				"unexpected w.Written() state before hijack",
			)

			_, _, hijackErr := w.Hijack()

			if tc.expectError == nil {
				require.NoError(t, hijackErr, "expected hijack to succeed")
			} else {
				require.ErrorIs(t, hijackErr, tc.expectError, "unexpected error from Hijack()")
			}
			assert.Equal(
				t,
				tc.expectHijackSuccess,
				hijacker.hijacked,
				"unexpected hijacker.hijacked state",
			)
			assert.Equal(
				t,
				tc.expectWrittenAfterHijack,
				w.Written(),
				"unexpected w.Written() state after hijack",
			)
		})
	}
}

func TestResponseWriterFlush(t *testing.T) {
	testServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writer := &responseWriter{}
		writer.reset(w)

		writer.WriteHeader(http.StatusInternalServerError)
		writer.Flush()
	}))
	defer testServer.Close()

	// should return 500
	resp, err := http.Get(testServer.URL)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
}

func TestResponseWriterStatusCode(t *testing.T) {
	testWriter := httptest.NewRecorder()
	writer := &responseWriter{}
	writer.reset(testWriter)
	w := ResponseWriter(writer)

	w.WriteHeader(http.StatusOK)
	w.WriteHeaderNow()

	assert.Equal(t, http.StatusOK, w.Status())
	assert.True(t, w.Written())

	w.WriteHeader(http.StatusUnauthorized)

	// status must be 200 although we tried to change it
	assert.Equal(t, http.StatusOK, w.Status())
}

// mockPusherResponseWriter is an http.ResponseWriter that implements http.Pusher.
type mockPusherResponseWriter struct {
	http.ResponseWriter
}

func (m *mockPusherResponseWriter) Push(target string, opts *http.PushOptions) error {
	return nil
}

// nonPusherResponseWriter is an http.ResponseWriter that does not implement http.Pusher.
type nonPusherResponseWriter struct {
	http.ResponseWriter
}

func TestPusherWithPusher(t *testing.T) {
	rw := &mockPusherResponseWriter{}
	w := &responseWriter{ResponseWriter: rw}

	pusher := w.Pusher()
	assert.NotNil(t, pusher, "Expected pusher to be non-nil")
}

func TestPusherWithoutPusher(t *testing.T) {
	rw := &nonPusherResponseWriter{}
	w := &responseWriter{ResponseWriter: rw}

	pusher := w.Pusher()
	assert.Nil(t, pusher, "Expected pusher to be nil")
}

// readFromRecorder records which method the response body arrives through.
type readFromRecorder struct {
	*httptest.ResponseRecorder
	readFrom int64
	hasFD    bool
}

func (w *readFromRecorder) ReadFrom(r io.Reader) (int64, error) {
	// the net package needs the file descriptor for sendfile
	if lr, ok := r.(*io.LimitedReader); ok {
		if sc, ok := lr.R.(syscall.Conn); ok {
			_, err := sc.SyscallConn()
			w.hasFD = err == nil
		}
	}
	n, err := io.Copy(w.ResponseRecorder, r)
	w.readFrom += n
	return n, err
}

func TestResponseWriterReadFrom(t *testing.T) {
	dir := t.TempDir()
	large := bytes.Repeat([]byte("0123456789"), 1000)
	small := large[:minReadFromSize-1]
	require.NoError(t, os.WriteFile(filepath.Join(dir, "large.txt"), large, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "small.txt"), small, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "empty.txt"), nil, 0o600))

	size := -2
	router := New()
	router.Use(func(c *Context) {
		c.Next()
		size = c.Writer.Size()
	})
	router.Static("/static", dir)
	router.StaticFS("/listing", Dir(dir, true))
	router.StaticFS("/custom", &OnlyFilesFS{FileSystem: &mockFileSystem{
		open: func(name string) (http.File, error) {
			f, err := http.Dir(dir).Open(name)
			return struct{ http.File }{f}, err
		},
	}})
	router.GET("/file/:name", func(c *Context) { c.File(filepath.Join(dir, c.Param("name"))) })
	router.GET("/reader", func(c *Context) {
		c.DataFromReader(http.StatusOK, int64(len(large)), MIMEPlain, bytes.NewReader(large), nil)
	})

	tests := []struct {
		path     string
		byteSpan string
		status   int
		body     []byte
		size     int
		readFrom bool
	}{
		{
			path:     "/static/large.txt",
			status:   http.StatusOK,
			body:     large,
			size:     len(large),
			readFrom: true,
		},
		{
			path:     "/listing/large.txt",
			status:   http.StatusOK,
			body:     large,
			size:     len(large),
			readFrom: true,
		},
		{
			path:     "/file/large.txt",
			status:   http.StatusOK,
			body:     large,
			size:     len(large),
			readFrom: true,
		},
		{
			path:     "/static/large.txt",
			byteSpan: "bytes=3-8002",
			status:   http.StatusPartialContent,
			body:     large[3:8003],
			size:     8000,
			readFrom: true,
		},
		{
			path:     "/static/large.txt",
			byteSpan: "bytes=3-7",
			status:   http.StatusPartialContent,
			body:     large[3:8],
			size:     5,
		},
		{path: "/static/small.txt", status: http.StatusOK, body: small, size: len(small)},
		{path: "/static/empty.txt", status: http.StatusOK, size: noWritten},
		{path: "/custom/large.txt", status: http.StatusOK, body: large, size: len(large)},
		{path: "/reader", status: http.StatusOK, body: large, size: len(large)},
	}
	for _, tt := range tests {
		t.Run(tt.path+tt.byteSpan, func(t *testing.T) {
			w := &readFromRecorder{ResponseRecorder: httptest.NewRecorder()}
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			if tt.byteSpan != "" {
				req.Header.Set("Range", tt.byteSpan)
			}
			router.ServeHTTP(w, req)

			assert.Equal(t, tt.status, w.Code)
			assert.Equal(t, string(tt.body), w.Body.String())
			assert.Equal(t, tt.size, size)
			if tt.readFrom {
				assert.Equal(t, int64(len(tt.body)-readFromPrefix), w.readFrom)
				assert.True(t, w.hasFD)
			} else {
				assert.Zero(t, w.readFrom)
			}
		})
	}
}

// upperWriter changes the body in Write, like a compression middleware does.
type upperWriter struct {
	ResponseWriter
}

func (w *upperWriter) Write(data []byte) (int, error) {
	return w.ResponseWriter.Write(bytes.ToUpper(data))
}

func TestResponseWriterReadFromKeepsWrappedWrite(t *testing.T) {
	dir := t.TempDir()
	data := bytes.Repeat([]byte("abcdefghij"), 1000)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.txt"), data, 0o600))

	router := New()
	router.Use(func(c *Context) {
		c.Writer = &upperWriter{c.Writer}
	})
	router.Static("/", dir)

	w := PerformRequest(router, http.MethodGet, "/a.txt")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, string(bytes.ToUpper(data)), w.Body.String())
}

func TestResponseWriterReadFromKeepsErrorStatus(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty.txt")
	require.NoError(t, os.WriteFile(empty, nil, 0o600))

	for _, name := range []string{empty, dir} { // a directory can be opened, but not read
		f, err := os.Open(name)
		require.NoError(t, err)
		defer f.Close()

		router := New()
		router.GET("/", func(c *Context) {
			if _, err := io.CopyN(c.Writer, f, minReadFromSize); err != nil {
				c.String(http.StatusInternalServerError, "failed")
			}
		})
		w := PerformRequest(router, http.MethodGet, "/")
		assert.Equal(t, http.StatusInternalServerError, w.Code)
		assert.Equal(t, "failed", w.Body.String())
	}
}

// io.CopyBuffer ignores the given buffer when the writer has ReadFrom, so
// ReadFrom must not allocate one for every call.
func TestResponseWriterReadFromReusesBuffer(t *testing.T) {
	const runs = 200
	w := &responseWriter{}
	w.reset(httptest.NewRecorder())
	buf := make([]byte, 32<<10)

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for range runs {
		_, err := io.CopyBuffer(w, io.LimitReader(http.NoBody, 1<<20), buf)
		require.NoError(t, err)
	}
	runtime.ReadMemStats(&after)
	assert.Less(t, (after.TotalAlloc-before.TotalAlloc)/runs, uint64(len(buf)/2))
}

func TestNeutralizedReaddirFileSyscallConn(t *testing.T) {
	f, err := Dir("testdata", false).Open("test_file.txt")
	require.NoError(t, err)
	defer f.Close()

	conn, err := f.(neutralizedReaddirFile).SyscallConn()
	require.NoError(t, err)
	assert.NotNil(t, conn)

	_, err = neutralizedReaddirFile{struct{ http.File }{f}}.SyscallConn()
	require.ErrorIs(t, err, errors.ErrUnsupported)
}
