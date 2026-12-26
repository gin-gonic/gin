// Copyright 2025 Gin Core Team. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package binding

import (
	"io"
	"net/http"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type bsonBinding struct{}

func (bsonBinding) Name() string {
	return "bson"
}

func (b bsonBinding) Bind(req *http.Request, obj any) error {
	buf, err := io.ReadAll(io.LimitReader(req.Body, DefaultMaxBodySize+1))
	if err == nil {
		if len(buf) > DefaultMaxBodySize {
			return http.ErrBodyReadAfterClose
		}
		err = b.BindBody(buf, obj)
	}
	return err
}

func (bsonBinding) BindBody(body []byte, obj any) error {
	if err := bson.Unmarshal(body, obj); err != nil {
		return err
	}
	return validate(obj)
}
