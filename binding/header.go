// Copyright 2022 Gin Core Team. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package binding

import (
	"net/http"
	"net/textproto"
	"reflect"
	"strings"
)

type headerBinding struct{}

func (headerBinding) Name() string {
	return "header"
}

func (headerBinding) Bind(req *http.Request, obj any) error {
	if err := mapHeader(obj, req.Header); err != nil {
		return err
	}

	return validate(obj)
}

func mapHeader(ptr any, h map[string][]string) error {
	return mappingByPtr(ptr, headerSource(h), "header")
}

type headerSource map[string][]string

var _ setter = headerSource(nil)

func (hs headerSource) TrySet(value reflect.Value, field reflect.StructField, tagValue string, opt setOptions) (bool, error) {
	key := textproto.CanonicalMIMEHeaderKey(tagValue)
	if _, ok := hs[key]; ok {
		return setByForm(value, field, hs, key, opt)
	}
	// Field names are case-insensitive per RFC 7230; header maps built
	// outside net/http canonicalization (proxies, adapters) must still bind.
	for k := range hs {
		if strings.EqualFold(k, tagValue) {
			return setByForm(value, field, hs, k, opt)
		}
	}
	return setByForm(value, field, hs, key, opt)
}
