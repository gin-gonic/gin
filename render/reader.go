// Copyright 2018 Gin Core Team. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package render

import (
	"io"
	"maps"
	"net/http"
	"strconv"
)

// Reader contains the IO reader and its length, and custom ContentType and other headers.
type Reader struct {
	ContentType   string
	ContentLength int64
	Reader        io.Reader
	Headers       map[string]string
}

// Render (Reader) writes data with custom ContentType and headers.
func (r Reader) Render(w http.ResponseWriter) (err error) {
	r.WriteContentType(w)
	if r.ContentLength >= 0 {
		// Copy the caller's headers map before adding Content-Length so the
		// map passed via DataFromReader is never mutated. Mutating it leaks a
		// stale Content-Length into later responses that reuse the map and
		// races when concurrent requests share it. See #4899.
		headers := make(map[string]string, len(r.Headers)+1)
		maps.Copy(headers, r.Headers)
		headers["Content-Length"] = strconv.FormatInt(r.ContentLength, 10)
		r.Headers = headers //nolint:revive // intentional: local copy consumed by writeHeaders below
	}
	r.writeHeaders(w)
	if r.ContentLength < 0 {
		_, err = io.Copy(w, r.Reader)
		return err
	}

	n, err := io.Copy(w, io.LimitReader(r.Reader, r.ContentLength))
	if err != nil {
		return err
	}
	if n < r.ContentLength {
		return io.ErrUnexpectedEOF
	}

	// Check for surplus data without writing it to the response.
	var extra [1]byte
	if _, err = io.ReadFull(r.Reader, extra[:]); err == nil {
		return http.ErrContentLength
	}
	if err == io.EOF {
		return nil
	}
	return err
}

// WriteContentType (Reader) writes custom ContentType.
func (r Reader) WriteContentType(w http.ResponseWriter) {
	writeContentType(w, []string{r.ContentType})
}

// writeHeaders writes headers from r.Headers into response.
func (r Reader) writeHeaders(w http.ResponseWriter) {
	header := w.Header()
	for k, v := range r.Headers {
		if header.Get(k) == "" {
			header.Set(k, v)
		}
	}
}
