// Copyright 2019 Gin Core Team. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package render

import (
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReaderRenderNoHeaders(t *testing.T) {
	content := "test"
	r := Reader{
		ContentLength: int64(len(content)),
		Reader:        strings.NewReader(content),
	}
	err := r.Render(httptest.NewRecorder())
	require.NoError(t, err)
}

func TestReaderRenderContentLengthPrecedence(t *testing.T) {
	for _, tc := range []struct {
		name   string
		length int64
		preset string
		want   string
	}{
		{"explicit length", 5, "", "5"},
		{"unknown length", -1, "", "3"},
		{"writer header", 5, "7", "7"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			if tc.preset != "" {
				w.Header().Set("Content-Length", tc.preset)
			}
			r := Reader{
				ContentLength: tc.length,
				Reader:        strings.NewReader("hello"),
				Headers:       map[string]string{"content-length": "3"},
			}
			require.NoError(t, r.Render(w))
			require.Equal(t, tc.want, w.Header().Get("Content-Length"))
		})
	}
}

func TestReaderRenderDoesNotMutateHeaders(t *testing.T) {
	headers := map[string]string{"Cache-Control": "public"}
	r := Reader{
		ContentType:   "text/plain",
		ContentLength: 5,
		Reader:        strings.NewReader("hello"),
		Headers:       headers,
	}
	w := httptest.NewRecorder()
	require.NoError(t, r.Render(w))
	require.Equal(t, "5", w.Header().Get("Content-Length"))
	require.NotContains(t, headers, "Content-Length", "caller's headers map must stay read-only")
}

func TestReaderRenderNoStaleContentLengthOnMapReuse(t *testing.T) {
	headers := map[string]string{"Cache-Control": "public"}
	r1 := Reader{
		ContentType:   "text/plain",
		ContentLength: 5,
		Reader:        strings.NewReader("hello"),
		Headers:       headers,
	}
	require.NoError(t, r1.Render(httptest.NewRecorder()))

	r2 := Reader{
		ContentType:   "text/plain",
		ContentLength: -1,
		Reader:        strings.NewReader("hello, world!"),
		Headers:       headers,
	}
	w2 := httptest.NewRecorder()
	require.NoError(t, r2.Render(w2))
	require.Empty(
		t,
		w2.Header().Get("Content-Length"),
		"stale Content-Length must not leak into later responses",
	)
}

func TestReaderRenderConcurrentSharedHeaders(t *testing.T) {
	headers := map[string]string{"Cache-Control": "public"}
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			r := Reader{
				ContentType:   "text/plain",
				ContentLength: 5,
				Reader:        strings.NewReader("hello"),
				Headers:       headers,
			}
			_ = r.Render(httptest.NewRecorder())
		})
	}
	wg.Wait()
	require.NotContains(t, headers, "Content-Length")
}

// A lowercase content-length in a shared headers map must neither override the
// explicit length (#5060) nor cause the map to be modified (#4899).
func TestReaderRenderSharedLowercaseContentLength(t *testing.T) {
	newHeaders := func() map[string]string {
		return map[string]string{"content-length": "3", "Cache-Control": "public"}
	}
	render := func(headers map[string]string, length int) (string, error) {
		w := httptest.NewRecorder()
		err := Reader{
			ContentLength: int64(length),
			Reader:        strings.NewReader(strings.Repeat("a", length)),
			Headers:       headers,
		}.Render(w)
		return w.Header().Get("Content-Length"), err
	}

	t.Run("sequential reuse", func(t *testing.T) {
		headers := newHeaders()
		for length := 10; length < 110; length++ {
			got, err := render(headers, length)
			require.NoError(t, err)
			require.Equal(t, strconv.Itoa(length), got)
			require.Equal(t, newHeaders(), headers)
		}
	})

	t.Run("concurrent reuse", func(t *testing.T) {
		headers := newHeaders()
		var wg sync.WaitGroup
		for length := 10; length < 110; length++ {
			wg.Go(func() {
				got, err := render(headers, length)
				if err != nil {
					t.Error(err)
				}
				assert.Equal(t, strconv.Itoa(length), got)
			})
		}
		wg.Wait()
		assert.Equal(t, newHeaders(), headers)
	})
}
