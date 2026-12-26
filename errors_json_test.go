// Copyright 2026 Gin Core Team. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package gin

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestErrorJSONMapMeta(t *testing.T) {
	type namedMap map[string]int

	tests := []struct {
		name     string
		meta     any
		expected H
	}{
		{"H", H{"a": 1}, H{"a": 1, "error": "boom"}},
		{"map[string]any", map[string]any{"a": 1}, H{"a": 1, "error": "boom"}},
		{"map[string]string", map[string]string{"a": "b"}, H{"a": "b", "error": "boom"}},
		{"named map", namedMap{"a": 1}, H{"a": 1, "error": "boom"}},
		{"nil H", H(nil), H{"error": "boom"}},
		{"error key is kept", map[string]any{"error": "custom"}, H{"error": "custom"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := &Error{Err: errors.New("boom"), Meta: tt.meta}
			assert.Equal(t, tt.expected, err.JSON())
		})
	}
}

func TestErrorJSONDoesNotModifyMeta(t *testing.T) {
	meta := H{"a": 1}
	err := &Error{Err: errors.New("boom"), Meta: meta}

	err.JSON()

	assert.Equal(t, H{"a": 1}, meta)
}
