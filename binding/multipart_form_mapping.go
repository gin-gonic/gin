// Copyright 2019 Gin Core Team. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package binding

import (
	"errors"
	"mime/multipart"
	"net/http"
	"reflect"
)

type multipartRequest http.Request

var _ setter = (*multipartRequest)(nil)

var (
	// ErrMultiFileHeader multipart.FileHeader invalid
	ErrMultiFileHeader = errors.New("unsupported field type for multipart.FileHeader")

	// ErrMultiFileHeaderLenInvalid array for []*multipart.FileHeader len invalid
	ErrMultiFileHeaderLenInvalid = errors.New(
		"unsupported len of array for []*multipart.FileHeader",
	)

	errNilMap = errors.New("can not bind into a nil map, pass a pointer to it")
)

// mapMultipartForm maps the parsed multipart form of req onto ptr. A map
// receives the form values, as with the other form bindings.
func mapMultipartForm(ptr any, req *http.Request) error {
	value := reflect.ValueOf(ptr)
	if value.Kind() == reflect.Pointer {
		value = value.Elem()
	}
	if value.Kind() == reflect.Map && value.Type().Key().Kind() == reflect.String {
		if value.IsNil() {
			if !value.CanSet() {
				return errNilMap
			}
			value.Set(reflect.MakeMap(value.Type()))
		}
		return mapForm(ptr, req.MultipartForm.Value)
	}

	return mappingByPtr(ptr, (*multipartRequest)(req), "form")
}

// TrySet tries to set a value by the multipart request with the binding a form file
func (r *multipartRequest) TrySet(
	value reflect.Value,
	field reflect.StructField,
	key string,
	opt setOptions,
) (bool, error) {
	if files := r.MultipartForm.File[key]; len(files) != 0 {
		return setByMultipartFormFile(value, field, files)
	}

	// A file input submitted without a selected file arrives as a part with an
	// empty filename, which mime/multipart stores as a form value instead of a
	// file. Do not turn that value into an empty FileHeader: leave the field
	// unset, as if the part were missing.
	if isFileHeaderType(value.Type()) {
		return false, nil
	}

	return setByForm(value, field, r.MultipartForm.Value, key, opt)
}

// isFileHeaderType reports whether t is multipart.FileHeader, a pointer to it,
// or a slice or array of either.
func isFileHeaderType(t reflect.Type) bool {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() == reflect.Slice || t.Kind() == reflect.Array {
		return isFileHeaderType(t.Elem())
	}
	return t == reflect.TypeFor[multipart.FileHeader]()
}

func setByMultipartFormFile(
	value reflect.Value,
	field reflect.StructField,
	files []*multipart.FileHeader,
) (isSet bool, err error) {
	switch value.Kind() {
	case reflect.Pointer:
		if _, ok := reflect.TypeAssert[*multipart.FileHeader](value); ok {
			value.Set(reflect.ValueOf(files[0]))
			return true, nil
		}
	case reflect.Struct:
		if _, ok := reflect.TypeAssert[multipart.FileHeader](value); ok {
			value.Set(reflect.ValueOf(*files[0]))
			return true, nil
		}
	case reflect.Slice:
		slice := reflect.MakeSlice(value.Type(), len(files), len(files))
		isSet, err = setArrayOfMultipartFormFiles(slice, field, files)
		if err != nil || !isSet {
			return isSet, err
		}
		value.Set(slice)
		return true, nil
	case reflect.Array:
		return setArrayOfMultipartFormFiles(value, field, files)
	}
	return false, ErrMultiFileHeader
}

func setArrayOfMultipartFormFiles(
	value reflect.Value,
	field reflect.StructField,
	files []*multipart.FileHeader,
) (isSet bool, err error) {
	if value.Len() != len(files) {
		return false, ErrMultiFileHeaderLenInvalid
	}
	for i := range files {
		set, err := setByMultipartFormFile(value.Index(i), field, files[i:i+1])
		if err != nil || !set {
			return set, err
		}
	}
	return true, nil
}
