// Copyright 2019 Gin Core Team. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package binding

import (
	"reflect"
	"strings"
)

// setBracketMap binds form keys written as key[sub]=value into a map[string]string
// field. The '[' must follow the field name immediately, the subkey must be
// non-empty, and the first value is kept, matching PostFormMap. An exact form
// key is left to the JSON map path.
func setBracketMap(value reflect.Value, form map[string][]string, key string) bool {
	typ := value.Type()
	if typ.Key().Kind() != reflect.String || typ.Elem().Kind() != reflect.String {
		return false
	}

	entries := bracketMapValues(form, key)
	if len(entries) == 0 {
		return false
	}

	dst := reflect.MakeMapWithSize(typ, len(entries))
	for sub, raw := range entries {
		dst.SetMapIndex(reflect.ValueOf(sub), reflect.ValueOf(raw))
	}
	value.Set(dst)
	return true
}

func bracketMapValues(form map[string][]string, key string) map[string]string {
	keyLen := len(key)
	var out map[string]string
	for name, vals := range form {
		if len(name) < keyLen+3 || name[:keyLen] != key || name[keyLen] != '[' {
			continue
		}
		end := strings.IndexByte(name[keyLen+1:], ']')
		if end <= 0 {
			continue
		}
		if out == nil {
			out = make(map[string]string)
		}
		sub := name[keyLen+1 : keyLen+1+end]
		raw := ""
		if len(vals) > 0 {
			raw = vals[0]
		}
		out[sub] = raw
	}
	return out
}
