// Copyright 2026 Gin Core Team. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package querybody parses forms like net/http, but also reads the urlencoded
// body of QUERY requests. net/http only does that for POST, PUT and PATCH.
package querybody

import "net/http"

// ParseForm is req.ParseForm with support for QUERY bodies.
func ParseForm(req *http.Request) error {
	if req.Method != "QUERY" || req.Body == nil || (req.PostForm != nil && (len(req.PostForm) > 0 || req.Form == nil)) {
		return req.ParseForm()
	}

	// Parse a shallow copy as POST, to reuse net/http's parsing and size limit.
	post := req.WithContext(req.Context())
	post.Method = http.MethodPost
	post.PostForm = nil
	post.Form = nil
	err := post.ParseForm()

	if req.Form == nil {
		req.PostForm = post.PostForm
		if formErr := req.ParseForm(); err == nil {
			err = formErr
		}
		return err
	}
	for k, v := range post.PostForm {
		req.PostForm[k] = append(v, req.PostForm[k]...)
		req.Form[k] = append(append([]string(nil), v...), req.Form[k]...)
	}
	return err
}

// ParseMultipartForm is req.ParseMultipartForm with support for QUERY bodies.
func ParseMultipartForm(req *http.Request, maxMemory int64) error {
	if req.Method != "QUERY" || (req.Form != nil && (req.MultipartForm != nil || len(req.PostForm) > 0)) {
		return req.ParseMultipartForm(maxMemory)
	}

	// Like net/http, return the ParseForm error only if there is no other.
	formErr := ParseForm(req)
	if err := req.ParseMultipartForm(maxMemory); err != nil {
		return err
	}
	return formErr
}
