// Copyright 2014 Manu Martinez-Almeida. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package render

import (
	"net/http"
	"strconv"
)

// Data contains ContentType and bytes data.
type Data struct {
	ContentType string
	Data        []byte
}

// Render (Data) writes data with custom ContentType.
func (r Data) Render(w http.ResponseWriter) (err error) {
	r.WriteContentType(w)
	if len(r.Data) > 0 {
		w.Header().Set("Content-Length", strconv.Itoa(len(r.Data)))
	}
	_, err = w.Write(r.Data)
	return err
}

// WriteContentType (Data) writes custom ContentType.
// An empty ContentType is not written, so that net/http detects it from the body.
func (r Data) WriteContentType(w http.ResponseWriter) {
	if r.ContentType == "" {
		return
	}
	writeContentType(w, []string{r.ContentType})
}
