// Copyright 2027 Gin Core Team. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package gin

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestContextNegotiateFormatCombinesAcceptFieldLines(t *testing.T) {
	// Accept is a list header: its field lines combine in order (RFC 9110,
	// section 5.2), so two Accept lines offer the same media types as one.
	newRequest := func(values ...string) *http.Request {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		for _, value := range values {
			req.Header.Add("Accept", value)
		}
		return req
	}

	single := CreateTestContextOnly(httptest.NewRecorder(), New())
	single.Request = newRequest("text/html, application/json")
	assert.Equal(t, MIMEJSON, single.NegotiateFormat(MIMEJSON))

	separate := CreateTestContextOnly(httptest.NewRecorder(), New())
	separate.Request = newRequest("text/html", "application/json")
	assert.Equal(t, MIMEJSON, separate.NegotiateFormat(MIMEJSON))
}
