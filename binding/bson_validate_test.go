// Copyright 2026 Gin Core Team. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package binding

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestBsonBindingValidates(t *testing.T) {
	type S struct {
		Name string `bson:"name" binding:"required"`
	}
	data, err := bson.Marshal(bson.M{"other": "x"})
	require.NoError(t, err)

	var s S
	require.Error(t, BSON.BindBody(data, &s))

	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(data))
	var s2 S
	require.Error(t, BSON.Bind(req, &s2))

	var s3 S
	require.Error(t, BSON.BindBody([]byte("not bson"), &s3))
}
