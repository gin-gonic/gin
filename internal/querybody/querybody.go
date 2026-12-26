// Copyright 2026 Gin Core Team. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package querybody parses forms like net/http, but also reads the urlencoded
// body of QUERY requests. net/http only does that for POST, PUT and PATCH.
package querybody

import "net/http"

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
