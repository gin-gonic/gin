// Copyright 2026 Gin Core Team. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package querybody parses forms like net/http, but also reads the urlencoded
// body of QUERY requests. net/http only does that for POST, PUT and PATCH.
package querybody

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// ParseForm is req.ParseForm with support for QUERY bodies.
func ParseForm(req *http.Request) error {
	if req.Method != "QUERY" || req.PostForm != nil || req.Body == nil {
		return req.ParseForm()
	}

	// Parse a shallow copy as POST, to reuse net/http's parsing and size limit.
	post := req.WithContext(req.Context())
	post.Method = http.MethodPost
	err := post.ParseForm()
	req.PostForm, req.Form = post.PostForm, post.Form
	return err
}

// ParseMultipartForm is req.ParseMultipartForm with support for QUERY bodies.
func ParseMultipartForm(req *http.Request, maxMemory int64) error {
	if req.Method != "QUERY" || req.Form != nil {
		return req.ParseMultipartForm(maxMemory)
	}

	// Like net/http, return the ParseForm error only if there is no other.
	formErr := ParseForm(req)
	if err := req.ParseMultipartForm(maxMemory); err != nil {
		return err
	}
	return formErr
}

// ParsePostForm parses only the request body into req.PostForm (and
// req.MultipartForm for multipart bodies), like the body half of
// ParseMultipartForm. It does not parse the URL query and does not populate
// req.Form, so a later ParseForm still merges the query with PostForm.
// Callers that only read body values avoid parsing the query and copying
// PostForm into Form.
func ParsePostForm(req *http.Request, maxMemory int64) error {
	if req.MultipartForm != nil {
		return nil
	}
	ct := req.Header.Get("Content-Type")
	switch {
	case hasMediaType(ct, "multipart/form-data"):
		// ParseMultipartForm calls ParseForm only when Form is nil; a
		// throwaway Form keeps it from parsing the query and merging it
		// into Form, while the multipart values still land in PostForm.
		if req.Form == nil {
			req.Form = url.Values{}
			defer func() { req.Form = nil }()
		}
		err := req.ParseMultipartForm(maxMemory)
		if req.PostForm == nil {
			req.PostForm = url.Values{}
		}
		return err
	case req.PostForm != nil:
		return nil
	case hasMediaType(ct, "application/x-www-form-urlencoded") &&
		(req.Method == http.MethodPost || req.Method == http.MethodPut ||
			req.Method == http.MethodPatch || req.Method == "QUERY"):
		if req.Body == nil {
			req.PostForm = url.Values{}
			return errors.New("missing form body")
		}
		// Same 10 MB cap as net/http's parsePostForm.
		b, err := io.ReadAll(io.LimitReader(req.Body, (10<<20)+1))
		if err != nil {
			req.PostForm = url.Values{}
			return err
		}
		if len(b) > 10<<20 {
			req.PostForm = url.Values{}
			return errors.New("http: POST too large")
		}
		var values url.Values
		values, err = url.ParseQuery(string(b))
		req.PostForm = values
		return err
	default:
		req.PostForm = url.Values{}
		return http.ErrNotMultipart
	}
}

// hasMediaType reports whether the Content-Type header carries the given
// media type, ignoring case and any parameters.
func hasMediaType(ct, mediaType string) bool {
	ct = strings.TrimSpace(ct)
	if len(ct) < len(mediaType) || !strings.EqualFold(ct[:len(mediaType)], mediaType) {
		return false
	}
	rest := strings.TrimSpace(ct[len(mediaType):])
	return rest == "" || rest[0] == ';'
}
