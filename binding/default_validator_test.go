// Copyright 2020 Gin Core Team. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package binding

import (
	"errors"
	"testing"

	"github.com/go-playground/validator/v10"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSliceValidationError(t *testing.T) {
	tests := []struct {
		name string
		err  SliceValidationError
		want string
	}{
		{
			"has nil elements",
			SliceValidationError{errors.New("test error"), nil},
			"[0]: test error",
		},
		{"has zero elements", SliceValidationError{}, ""},
		{
			"has one element",
			SliceValidationError{errors.New("test one error")},
			"[0]: test one error",
		},
		{
			"has two elements",
			SliceValidationError{
				errors.New("first error"),
				errors.New("second error"),
			},
			"[0]: first error\n[1]: second error",
		},
		{
			"has many elements",
			SliceValidationError{
				errors.New("first error"),
				errors.New("second error"),
				nil,
				nil,
				nil,
				errors.New("last error"),
			},
			"[0]: first error\n[1]: second error\n[5]: last error",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.err.Error(); got != tt.want {
				t.Errorf("SliceValidationError.Error() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSliceValidationErrorUnwrap(t *testing.T) {
	errFirst := errors.New("first error")
	errLast := errors.New("last error")
	err := SliceValidationError{errFirst, nil, errLast}

	assert.Equal(t, []error{errFirst, errLast}, err.Unwrap())
	require.ErrorIs(t, err, errFirst)
	require.ErrorIs(t, err, errLast)
	require.NotErrorIs(t, err, errors.New("other error"))
	assert.Empty(t, SliceValidationError{}.Unwrap())
}

func TestSliceValidationErrorAsValidationErrors(t *testing.T) {
	type item struct {
		Name string `json:"name" binding:"required"`
	}

	tests := []struct {
		name string
		body string
		obj  any
	}{
		{"struct", `{}`, &item{}},
		{"slice", `[{"name":"gin"},{}]`, &[]item{}},
		{"slice of pointers", `[{"name":"gin"},{}]`, &[]*item{}},
		{"array", `[{"name":"gin"},{}]`, &[2]item{}},
		{"nested slice", `[[{"name":"gin"}],[{}]]`, &[][]item{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := JSON.BindBody([]byte(tt.body), tt.obj)

			var validationErrs validator.ValidationErrors
			require.ErrorAs(t, err, &validationErrs)
			require.Len(t, validationErrs, 1)
			assert.Equal(t, "Name", validationErrs[0].Field())
			assert.Equal(t, "required", validationErrs[0].Tag())
		})
	}
}

func TestDefaultValidator(t *testing.T) {
	type exampleStruct struct {
		A string `binding:"max=8"`
		B int    `binding:"gt=0"`
	}
	tests := []struct {
		name    string
		v       *defaultValidator
		obj     any
		wantErr bool
	}{
		{"validate nil obj", &defaultValidator{}, nil, false},
		{"validate int obj", &defaultValidator{}, 3, false},
		{
			"validate struct failed-1",
			&defaultValidator{},
			exampleStruct{A: "123456789", B: 1},
			true,
		},
		{"validate struct failed-2", &defaultValidator{}, exampleStruct{A: "12345678", B: 0}, true},
		{"validate struct passed", &defaultValidator{}, exampleStruct{A: "12345678", B: 1}, false},
		{
			"validate *struct failed-1",
			&defaultValidator{},
			&exampleStruct{A: "123456789", B: 1},
			true,
		},
		{
			"validate *struct failed-2",
			&defaultValidator{},
			&exampleStruct{A: "12345678", B: 0},
			true,
		},
		{
			"validate *struct passed",
			&defaultValidator{},
			&exampleStruct{A: "12345678", B: 1},
			false,
		},
		{
			"validate []struct failed-1",
			&defaultValidator{},
			[]exampleStruct{{A: "123456789", B: 1}},
			true,
		},
		{
			"validate []struct failed-2",
			&defaultValidator{},
			[]exampleStruct{{A: "12345678", B: 0}},
			true,
		},
		{
			"validate []struct passed",
			&defaultValidator{},
			[]exampleStruct{{A: "12345678", B: 1}},
			false,
		},
		{
			"validate []*struct failed-1",
			&defaultValidator{},
			[]*exampleStruct{{A: "123456789", B: 1}},
			true,
		},
		{
			"validate []*struct failed-2",
			&defaultValidator{},
			[]*exampleStruct{{A: "12345678", B: 0}},
			true,
		},
		{
			"validate []*struct passed",
			&defaultValidator{},
			[]*exampleStruct{{A: "12345678", B: 1}},
			false,
		},
		{
			"validate *[]struct failed-1",
			&defaultValidator{},
			&[]exampleStruct{{A: "123456789", B: 1}},
			true,
		},
		{
			"validate *[]struct failed-2",
			&defaultValidator{},
			&[]exampleStruct{{A: "12345678", B: 0}},
			true,
		},
		{
			"validate *[]struct passed",
			&defaultValidator{},
			&[]exampleStruct{{A: "12345678", B: 1}},
			false,
		},
		{
			"validate *[]*struct failed-1",
			&defaultValidator{},
			&[]*exampleStruct{{A: "123456789", B: 1}},
			true,
		},
		{
			"validate *[]*struct failed-2",
			&defaultValidator{},
			&[]*exampleStruct{{A: "12345678", B: 0}},
			true,
		},
		{
			"validate *[]*struct passed",
			&defaultValidator{},
			&[]*exampleStruct{{A: "12345678", B: 1}},
			false,
		},
		{"validate nil *struct", &defaultValidator{}, (*exampleStruct)(nil), false},
		{"validate **struct to nil", &defaultValidator{}, new(*exampleStruct), false},
		{"validate []*struct with nil element", &defaultValidator{}, []*exampleStruct{nil}, false},
		{
			"validate *[]*struct with nil element failed",
			&defaultValidator{},
			&[]*exampleStruct{nil, {A: "12345678", B: 0}},
			true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.v.ValidateStruct(tt.obj); (err != nil) != tt.wantErr {
				t.Errorf("defaultValidator.Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
