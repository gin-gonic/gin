// Copyright 2019 Gin Core Team. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package binding

import (
	"encoding"
	"encoding/hex"
	"errors"
	"mime/multipart"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMapFormWithTagStringMapEmptyValues(t *testing.T) {
	form := map[string][]string{
		"missing": nil,
		"empty":   {},
		"blank":   {""},
		"multi":   {"first", "last"},
	}
	dst := map[string]string{"missing": "keep", "blank": "replace"}
	require.NoError(t, MapFormWithTag(&dst, form, "form"))
	assert.Equal(t, map[string]string{"missing": "keep", "blank": "", "multi": "last"}, dst)
}

func TestMappingBaseTypes(t *testing.T) {
	for _, tt := range []struct {
		name   string
		value  any
		form   string
		expect any
	}{
		{"base type", struct{ F int }{}, "9", int(9)},
		{"base type", struct{ F int8 }{}, "9", int8(9)},
		{"base type", struct{ F int16 }{}, "9", int16(9)},
		{"base type", struct{ F int32 }{}, "9", int32(9)},
		{"base type", struct{ F int64 }{}, "9", int64(9)},
		{"base type", struct{ F uint }{}, "9", uint(9)},
		{"base type", struct{ F uint8 }{}, "9", uint8(9)},
		{"base type", struct{ F uint16 }{}, "9", uint16(9)},
		{"base type", struct{ F uint32 }{}, "9", uint32(9)},
		{"base type", struct{ F uint64 }{}, "9", uint64(9)},
		{"base type", struct{ F bool }{}, "True", true},
		{"base type", struct{ F float32 }{}, "9.1", float32(9.1)},
		{"base type", struct{ F float64 }{}, "9.1", float64(9.1)},
		{"base type", struct{ F string }{}, "test", string("test")},
		{"base type", struct{ F *int }{}, "9", new(9)},

		// zero values
		{"zero value", struct{ F int }{}, "", int(0)},
		{"zero value", struct{ F uint }{}, "", uint(0)},
		{"zero value", struct{ F bool }{}, "", false},
		{"zero value", struct{ F float32 }{}, "", float32(0)},
		{"file value", struct{ F *multipart.FileHeader }{}, "", &multipart.FileHeader{}},
	} {
		tp := reflect.TypeOf(tt.value)
		testName := tt.name + ":" + tp.Field(0).Type.String()

		val := reflect.New(reflect.TypeOf(tt.value))
		val.Elem().Set(reflect.ValueOf(tt.value))

		field := val.Elem().Type().Field(0)

		_, err := mapping(val, emptyField, formSource{field.Name: {tt.form}}, "form", nil)
		require.NoError(t, err, testName)

		actual := val.Elem().Field(0).Interface()
		assert.Equal(t, tt.expect, actual, testName)
	}
}

func TestMappingDefault(t *testing.T) {
	var s struct {
		Str   string `form:",default=defaultVal"`
		Int   int    `form:",default=9"`
		Slice []int  `form:",default=9"`
		Array [1]int `form:",default=9"`
	}
	err := mappingByPtr(&s, formSource{}, "form")
	require.NoError(t, err)

	assert.Equal(t, "defaultVal", s.Str)
	assert.Equal(t, 9, s.Int)
	assert.Equal(t, []int{9}, s.Slice)
	assert.Equal(t, [1]int{9}, s.Array)
}

func TestMappingSkipField(t *testing.T) {
	var s struct {
		A int
	}
	err := mappingByPtr(&s, formSource{}, "form")
	require.NoError(t, err)

	assert.Equal(t, 0, s.A)
}

func TestMappingIgnoreField(t *testing.T) {
	var s struct {
		A int `form:"A"`
		B int `form:"-"`
	}
	err := mappingByPtr(&s, formSource{"A": {"9"}, "B": {"9"}}, "form")
	require.NoError(t, err)

	assert.Equal(t, 9, s.A)
	assert.Equal(t, 0, s.B)
}

func TestMappingUnexportedField(t *testing.T) {
	var s struct {
		A int `form:"a"`
		b int `form:"b"`
	}
	err := mappingByPtr(&s, formSource{"a": {"9"}, "b": {"9"}}, "form")
	require.NoError(t, err)

	assert.Equal(t, 9, s.A)
	assert.Equal(t, 0, s.b)
}

func TestMappingPrivateField(t *testing.T) {
	var s struct {
		f int `form:"field"`
	}
	err := mappingByPtr(&s, formSource{"field": {"6"}}, "form")
	require.NoError(t, err)
	assert.Equal(t, 0, s.f)
}

func TestMappingUnknownFieldType(t *testing.T) {
	var s struct {
		U uintptr
	}

	err := mappingByPtr(&s, formSource{"U": {"unknown"}}, "form")
	require.Error(t, err)
	assert.Equal(t, errUnknownType, err)
}

func TestMappingURI(t *testing.T) {
	var s struct {
		F int `uri:"field"`
	}
	err := mapURI(&s, map[string][]string{"field": {"6"}})
	require.NoError(t, err)
	assert.Equal(t, 6, s.F)
}

func TestMappingForm(t *testing.T) {
	var s struct {
		F int `form:"field"`
	}
	err := mapForm(&s, map[string][]string{"field": {"6"}})
	require.NoError(t, err)
	assert.Equal(t, 6, s.F)
}

func TestMappingFormFieldNotSent(t *testing.T) {
	var s struct {
		F string `form:"field,default=defVal"`
	}
	err := mapForm(&s, map[string][]string{})
	require.NoError(t, err)
	assert.Equal(t, "defVal", s.F)
}

func TestMappingFormWithEmptyToDefault(t *testing.T) {
	var s struct {
		F string `form:"field,default=DefVal"`
	}
	err := mapForm(&s, map[string][]string{"field": {""}})
	require.NoError(t, err)
	assert.Equal(t, "DefVal", s.F)
}

func TestMapFormWithTag(t *testing.T) {
	var s struct {
		F int `externalTag:"field"`
	}
	err := MapFormWithTag(&s, map[string][]string{"field": {"6"}}, "externalTag")
	require.NoError(t, err)
	assert.Equal(t, 6, s.F)
}

func TestMappingTime(t *testing.T) {
	var s struct {
		Time      time.Time
		LocalTime time.Time `time_format:"2006-01-02"`
		ZeroValue time.Time
		CSTTime   time.Time `time_format:"2006-01-02" time_location:"Asia/Shanghai"`
		UTCTime   time.Time `time_format:"2006-01-02" time_utc:"1"`
	}

	var err error
	time.Local, err = time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)

	err = mapForm(&s, map[string][]string{
		"Time":      {"2019-01-20T16:02:58Z"},
		"LocalTime": {"2019-01-20"},
		"ZeroValue": {},
		"CSTTime":   {"2019-01-20"},
		"UTCTime":   {"2019-01-20"},
	})
	require.NoError(t, err)

	assert.Equal(t, "2019-01-20 16:02:58 +0000 UTC", s.Time.String())
	assert.Equal(t, "2019-01-20 00:00:00 +0100 CET", s.LocalTime.String())
	assert.Equal(t, "2019-01-19 23:00:00 +0000 UTC", s.LocalTime.UTC().String())
	assert.Equal(t, "0001-01-01 00:00:00 +0000 UTC", s.ZeroValue.String())
	assert.Equal(t, "2019-01-20 00:00:00 +0800 CST", s.CSTTime.String())
	assert.Equal(t, "2019-01-19 16:00:00 +0000 UTC", s.CSTTime.UTC().String())
	assert.Equal(t, "2019-01-20 00:00:00 +0000 UTC", s.UTCTime.String())

	// wrong location
	var wrongLoc struct {
		Time time.Time `time_location:"wrong"`
	}
	err = mapForm(&wrongLoc, map[string][]string{"Time": {"2019-01-20T16:02:58Z"}})
	require.Error(t, err)

	// wrong time value
	var wrongTime struct {
		Time time.Time
	}
	err = mapForm(&wrongTime, map[string][]string{"Time": {"wrong"}})
	require.Error(t, err)
}

type bindTestData struct {
	need any
	got  any
	in   map[string][]string
}

func TestMappingTimeUnixNano(t *testing.T) {
	type needFixUnixNanoEmpty struct {
		CreateTime time.Time `form:"createTime" time_format:"unixNano"`
	}

	// ok
	tests := []bindTestData{
		{
			need: &needFixUnixNanoEmpty{},
			got:  &needFixUnixNanoEmpty{},
			in:   formSource{"createTime": []string{"   "}},
		},
		{
			need: &needFixUnixNanoEmpty{},
			got:  &needFixUnixNanoEmpty{},
			in:   formSource{"createTime": []string{}},
		},
	}

	for _, v := range tests {
		err := mapForm(v.got, v.in)
		require.NoError(t, err)
		assert.Equal(t, v.need, v.got)
	}
}

func TestMappingTimeDuration(t *testing.T) {
	type needFixDurationEmpty struct {
		Duration time.Duration `form:"duration"`
	}

	var s struct {
		D time.Duration
	}

	// ok
	err := mappingByPtr(&s, formSource{"D": {"5s"}}, "form")
	require.NoError(t, err)
	assert.Equal(t, 5*time.Second, s.D)

	// ok
	tests := []bindTestData{
		{
			need: &needFixDurationEmpty{},
			got:  &needFixDurationEmpty{},
			in:   formSource{"duration": []string{"   "}},
		},
		{
			need: &needFixDurationEmpty{},
			got:  &needFixDurationEmpty{},
			in:   formSource{"duration": []string{}},
		},
	}

	for _, v := range tests {
		err := mapForm(v.got, v.in)
		require.NoError(t, err)
		assert.Equal(t, v.need, v.got)
	}
	// error
	err = mappingByPtr(&s, formSource{"D": {"wrong"}}, "form")
	require.Error(t, err)
}

func TestMappingSlice(t *testing.T) {
	var s struct {
		Slice []int `form:"slice,default=9"`
	}

	// default value
	err := mappingByPtr(&s, formSource{}, "form")
	require.NoError(t, err)
	assert.Equal(t, []int{9}, s.Slice)

	// ok
	err = mappingByPtr(&s, formSource{"slice": {"3", "4"}}, "form")
	require.NoError(t, err)
	assert.Equal(t, []int{3, 4}, s.Slice)

	// error
	err = mappingByPtr(&s, formSource{"slice": {"wrong"}}, "form")
	require.Error(t, err)
}

func TestMappingArray(t *testing.T) {
	var s struct {
		Array [2]int `form:"array,default=9"`
	}

	// wrong default
	err := mappingByPtr(&s, formSource{}, "form")
	require.Error(t, err)

	// ok
	err = mappingByPtr(&s, formSource{"array": {"3", "4"}}, "form")
	require.NoError(t, err)
	assert.Equal(t, [2]int{3, 4}, s.Array)

	// error - not enough vals
	err = mappingByPtr(&s, formSource{"array": {"3"}}, "form")
	require.Error(t, err)

	// error - wrong value
	err = mappingByPtr(&s, formSource{"array": {"wrong"}}, "form")
	require.Error(t, err)
}

func TestMappingCollectionFormat(t *testing.T) {
	var s struct {
		SliceMulti []int  `form:"slice_multi" collection_format:"multi"`
		SliceCsv   []int  `form:"slice_csv" collection_format:"csv"`
		SliceSsv   []int  `form:"slice_ssv" collection_format:"ssv"`
		SliceTsv   []int  `form:"slice_tsv" collection_format:"tsv"`
		SlicePipes []int  `form:"slice_pipes" collection_format:"pipes"`
		ArrayMulti [2]int `form:"array_multi" collection_format:"multi"`
		ArrayCsv   [2]int `form:"array_csv" collection_format:"csv"`
		ArraySsv   [2]int `form:"array_ssv" collection_format:"ssv"`
		ArrayTsv   [2]int `form:"array_tsv" collection_format:"tsv"`
		ArrayPipes [2]int `form:"array_pipes" collection_format:"pipes"`
	}
	err := mappingByPtr(&s, formSource{
		"slice_multi": {"1", "2"},
		"slice_csv":   {"1,2"},
		"slice_ssv":   {"1 2"},
		"slice_tsv":   {"1	2"},
		"slice_pipes": {"1|2"},
		"array_multi": {"1", "2"},
		"array_csv":   {"1,2"},
		"array_ssv":   {"1 2"},
		"array_tsv":   {"1	2"},
		"array_pipes": {"1|2"},
	}, "form")
	require.NoError(t, err)

	assert.Equal(t, []int{1, 2}, s.SliceMulti)
	assert.Equal(t, []int{1, 2}, s.SliceCsv)
	assert.Equal(t, []int{1, 2}, s.SliceSsv)
	assert.Equal(t, []int{1, 2}, s.SliceTsv)
	assert.Equal(t, []int{1, 2}, s.SlicePipes)
	assert.Equal(t, [2]int{1, 2}, s.ArrayMulti)
	assert.Equal(t, [2]int{1, 2}, s.ArrayCsv)
	assert.Equal(t, [2]int{1, 2}, s.ArraySsv)
	assert.Equal(t, [2]int{1, 2}, s.ArrayTsv)
	assert.Equal(t, [2]int{1, 2}, s.ArrayPipes)
}

func TestMappingCollectionFormatInvalid(t *testing.T) {
	var s struct {
		SliceCsv []int `form:"slice_csv" collection_format:"xxx"`
	}
	err := mappingByPtr(&s, formSource{
		"slice_csv": {"1,2"},
	}, "form")
	require.Error(t, err)

	var s2 struct {
		ArrayCsv [2]int `form:"array_csv" collection_format:"xxx"`
	}
	err = mappingByPtr(&s2, formSource{
		"array_csv": {"1,2"},
	}, "form")
	require.Error(t, err)
}

func TestMappingMultipleDefaultWithCollectionFormat(t *testing.T) {
	var s struct {
		SliceMulti       []int     `form:",default=1;2;3" collection_format:"multi"`
		SliceCsv         []int     `form:",default=1;2;3" collection_format:"csv"`
		SliceSsv         []int     `form:",default=1 2 3" collection_format:"ssv"`
		SliceTsv         []int     `form:",default=1\t2\t3" collection_format:"tsv"`
		SlicePipes       []int     `form:",default=1|2|3" collection_format:"pipes"`
		ArrayMulti       [2]int    `form:",default=1;2" collection_format:"multi"`
		ArrayCsv         [2]int    `form:",default=1;2" collection_format:"csv"`
		ArraySsv         [2]int    `form:",default=1 2" collection_format:"ssv"`
		ArrayTsv         [2]int    `form:",default=1\t2" collection_format:"tsv"`
		ArrayPipes       [2]int    `form:",default=1|2" collection_format:"pipes"`
		SliceStringMulti []string  `form:",default=1;2;3" collection_format:"multi"`
		SliceStringCsv   []string  `form:",default=1;2;3" collection_format:"csv"`
		SliceStringSsv   []string  `form:",default=1 2 3" collection_format:"ssv"`
		SliceStringTsv   []string  `form:",default=1\t2\t3" collection_format:"tsv"`
		SliceStringPipes []string  `form:",default=1|2|3" collection_format:"pipes"`
		ArrayStringMulti [2]string `form:",default=1;2" collection_format:"multi"`
		ArrayStringCsv   [2]string `form:",default=1;2" collection_format:"csv"`
		ArrayStringSsv   [2]string `form:",default=1 2" collection_format:"ssv"`
		ArrayStringTsv   [2]string `form:",default=1\t2" collection_format:"tsv"`
		ArrayStringPipes [2]string `form:",default=1|2" collection_format:"pipes"`
		SlicePtr         *[]int    `form:",default=1;2;3"`
		SlicePtrMulti    *[]int    `form:",default=1;2;3" collection_format:"multi"`
		SlicePtrCsv      *[]int    `form:",default=1;2;3" collection_format:"csv"`
		ArrayPtr         *[2]int   `form:",default=1;2"`
		ArrayPtrMulti    *[2]int   `form:",default=1;2" collection_format:"multi"`
		ArrayPtrCsv      *[2]int   `form:",default=1;2" collection_format:"csv"`
		SliceStringPtr   *[]string `form:",default=one;two"`
		SlicePtrPtr      **[]int   `form:",default=1;2;3"`
	}
	err := mappingByPtr(&s, formSource{}, "form")
	require.NoError(t, err)

	assert.Equal(t, []int{1, 2, 3}, s.SliceMulti)
	assert.Equal(t, []int{1, 2, 3}, s.SliceCsv)
	assert.Equal(t, []int{1, 2, 3}, s.SliceSsv)
	assert.Equal(t, []int{1, 2, 3}, s.SliceTsv)
	assert.Equal(t, []int{1, 2, 3}, s.SlicePipes)
	assert.Equal(t, [2]int{1, 2}, s.ArrayMulti)
	assert.Equal(t, [2]int{1, 2}, s.ArrayCsv)
	assert.Equal(t, [2]int{1, 2}, s.ArraySsv)
	assert.Equal(t, [2]int{1, 2}, s.ArrayTsv)
	assert.Equal(t, [2]int{1, 2}, s.ArrayPipes)
	assert.Equal(t, []string{"1", "2", "3"}, s.SliceStringMulti)
	assert.Equal(t, []string{"1", "2", "3"}, s.SliceStringCsv)
	assert.Equal(t, []string{"1", "2", "3"}, s.SliceStringSsv)
	assert.Equal(t, []string{"1", "2", "3"}, s.SliceStringTsv)
	assert.Equal(t, []string{"1", "2", "3"}, s.SliceStringPipes)
	assert.Equal(t, [2]string{"1", "2"}, s.ArrayStringMulti)
	assert.Equal(t, [2]string{"1", "2"}, s.ArrayStringCsv)
	assert.Equal(t, [2]string{"1", "2"}, s.ArrayStringSsv)
	assert.Equal(t, [2]string{"1", "2"}, s.ArrayStringTsv)
	assert.Equal(t, [2]string{"1", "2"}, s.ArrayStringPipes)
	assert.Equal(t, &[]int{1, 2, 3}, s.SlicePtr)
	assert.Equal(t, &[]int{1, 2, 3}, s.SlicePtrMulti)
	assert.Equal(t, &[]int{1, 2, 3}, s.SlicePtrCsv)
	assert.Equal(t, &[2]int{1, 2}, s.ArrayPtr)
	assert.Equal(t, &[2]int{1, 2}, s.ArrayPtrMulti)
	assert.Equal(t, &[2]int{1, 2}, s.ArrayPtrCsv)
	assert.Equal(t, &[]string{"one", "two"}, s.SliceStringPtr)
	slicePtr := &[]int{1, 2, 3}
	assert.Equal(t, &slicePtr, s.SlicePtrPtr)
}

func TestMappingStructField(t *testing.T) {
	var s struct {
		J struct {
			I int
		}
	}

	err := mappingByPtr(&s, formSource{"J": {`{"I": 9}`}}, "form")
	require.NoError(t, err)
	assert.Equal(t, 9, s.J.I)
}

func TestMappingPtrField(t *testing.T) {
	type ptrStruct struct {
		Key int64 `json:"key"`
	}

	type ptrRequest struct {
		Items []*ptrStruct `json:"items" form:"items"`
	}

	var err error

	// With 0 items.
	var req0 ptrRequest
	err = mappingByPtr(&req0, formSource{}, "form")
	require.NoError(t, err)
	assert.Empty(t, req0.Items)

	// With 1 item.
	var req1 ptrRequest
	err = mappingByPtr(&req1, formSource{"items": {`{"key": 1}`}}, "form")
	require.NoError(t, err)
	assert.Len(t, req1.Items, 1)
	assert.EqualValues(t, 1, req1.Items[0].Key)

	// With 2 items.
	var req2 ptrRequest
	err = mappingByPtr(&req2, formSource{"items": {`{"key": 1}`, `{"key": 2}`}}, "form")
	require.NoError(t, err)
	assert.Len(t, req2.Items, 2)
	assert.EqualValues(t, 1, req2.Items[0].Key)
	assert.EqualValues(t, 2, req2.Items[1].Key)
}

func TestMappingMapField(t *testing.T) {
	var s struct {
		M map[string]int
	}

	err := mappingByPtr(&s, formSource{"M": {`{"one": 1}`}}, "form")
	require.NoError(t, err)
	assert.Equal(t, map[string]int{"one": 1}, s.M)
}

func TestMappingIgnoredCircularRef(t *testing.T) {
	type S struct {
		S *S `form:"-"`
	}
	var s S

	err := mappingByPtr(&s, formSource{}, "form")
	require.NoError(t, err)
}

type customUnmarshalParamHex int

func (f *customUnmarshalParamHex) UnmarshalParam(param string) error {
	v, err := strconv.ParseInt(param, 16, 64)
	if err != nil {
		return err
	}
	*f = customUnmarshalParamHex(v)
	return nil
}

func TestMappingCustomUnmarshalParamHexWithFormTag(t *testing.T) {
	var s struct {
		Foo customUnmarshalParamHex `form:"foo"`
	}
	err := mappingByPtr(&s, formSource{"foo": {`f5`}}, "form")
	require.NoError(t, err)

	assert.EqualValues(t, 245, s.Foo)
}

func TestMappingCustomUnmarshalParamHexWithURITag(t *testing.T) {
	var s struct {
		Foo customUnmarshalParamHex `uri:"foo"`
	}
	err := mappingByPtr(&s, formSource{"foo": {`f5`}}, "uri")
	require.NoError(t, err)

	assert.EqualValues(t, 245, s.Foo)
}

func TestMappingCustomUnmarshalParamHexDefault(t *testing.T) {
	var s struct {
		Foo customUnmarshalParamHex `form:"foo,default=f5"`
	}
	err := mappingByPtr(&s, formSource{"foo": {}}, "form")
	require.NoError(t, err)

	assert.EqualValues(t, 0xf5, s.Foo)
}

type customUnmarshalParamType struct {
	Protocol string
	Path     string
	Name     string
}

func (f *customUnmarshalParamType) UnmarshalParam(param string) error {
	parts := strings.Split(param, ":")
	if len(parts) != 3 {
		return errors.New("invalid format")
	}
	f.Protocol = parts[0]
	f.Path = parts[1]
	f.Name = parts[2]
	return nil
}

func TestMappingCustomStructTypeWithFormTag(t *testing.T) {
	var s struct {
		FileData customUnmarshalParamType `form:"data"`
	}
	err := mappingByPtr(&s, formSource{"data": {`file:/foo:happiness`}}, "form")
	require.NoError(t, err)

	assert.Equal(t, "file", s.FileData.Protocol)
	assert.Equal(t, "/foo", s.FileData.Path)
	assert.Equal(t, "happiness", s.FileData.Name)
}

func TestMappingCustomStructTypeWithURITag(t *testing.T) {
	var s struct {
		FileData customUnmarshalParamType `uri:"data"`
	}
	err := mappingByPtr(&s, formSource{"data": {`file:/foo:happiness`}}, "uri")
	require.NoError(t, err)

	assert.Equal(t, "file", s.FileData.Protocol)
	assert.Equal(t, "/foo", s.FileData.Path)
	assert.Equal(t, "happiness", s.FileData.Name)
}

func TestMappingCustomPointerStructTypeWithFormTag(t *testing.T) {
	var s struct {
		FileData *customUnmarshalParamType `form:"data"`
	}
	err := mappingByPtr(&s, formSource{"data": {`file:/foo:happiness`}}, "form")
	require.NoError(t, err)

	assert.Equal(t, "file", s.FileData.Protocol)
	assert.Equal(t, "/foo", s.FileData.Path)
	assert.Equal(t, "happiness", s.FileData.Name)
}

func TestMappingCustomPointerStructTypeWithURITag(t *testing.T) {
	var s struct {
		FileData *customUnmarshalParamType `uri:"data"`
	}
	err := mappingByPtr(&s, formSource{"data": {`file:/foo:happiness`}}, "uri")
	require.NoError(t, err)

	assert.Equal(t, "file", s.FileData.Protocol)
	assert.Equal(t, "/foo", s.FileData.Path)
	assert.Equal(t, "happiness", s.FileData.Name)
}

type customPath []string

func (p *customPath) UnmarshalParam(param string) error {
	elems := strings.Split(param, "/")
	n := len(elems)
	if n < 2 {
		return errors.New("invalid format")
	}

	*p = elems
	return nil
}

func TestMappingCustomSliceUri(t *testing.T) {
	var s struct {
		FileData customPath `uri:"path"`
	}
	err := mappingByPtr(&s, formSource{"path": {`bar/foo`}}, "uri")
	require.NoError(t, err)

	assert.Equal(t, "bar", s.FileData[0])
	assert.Equal(t, "foo", s.FileData[1])
}

func TestMappingCustomSliceForm(t *testing.T) {
	var s struct {
		FileData customPath `form:"path"`
	}
	err := mappingByPtr(&s, formSource{"path": {`bar/foo`}}, "form")
	require.NoError(t, err)

	assert.Equal(t, "bar", s.FileData[0])
	assert.Equal(t, "foo", s.FileData[1])
}

func TestMappingCustomSliceStopsWhenError(t *testing.T) {
	var s struct {
		FileData customPath `form:"path"`
	}
	err := mappingByPtr(&s, formSource{"path": {"invalid"}}, "form")
	require.ErrorContains(t, err, "invalid format")
	require.Empty(t, s.FileData)
}

func TestMappingCustomSliceOfSliceUri(t *testing.T) {
	var s struct {
		FileData []customPath `uri:"path" collection_format:"csv"`
	}
	err := mappingByPtr(&s, formSource{"path": {"bar/foo,bar/foo/spam"}}, "uri")
	require.NoError(t, err)
	assert.Equal(t, []customPath{{"bar", "foo"}, {"bar", "foo", "spam"}}, s.FileData)
}

func TestMappingCustomSliceOfSliceForm(t *testing.T) {
	var s struct {
		FileData []customPath `form:"path" collection_format:"csv"`
	}
	err := mappingByPtr(&s, formSource{"path": {"bar/foo,bar/foo/spam"}}, "form")
	require.NoError(t, err)
	assert.Equal(t, []customPath{{"bar", "foo"}, {"bar", "foo", "spam"}}, s.FileData)
}

type objectID [12]byte

func (o *objectID) UnmarshalParam(param string) error {
	oid, err := convertTo(param)
	if err != nil {
		return err
	}

	*o = oid
	return nil
}

func convertTo(s string) (objectID, error) {
	var nilObjectID objectID
	if len(s) != 24 {
		return nilObjectID, errors.New("invalid format")
	}

	var oid [12]byte
	_, err := hex.Decode(oid[:], []byte(s))
	if err != nil {
		return nilObjectID, err
	}

	return oid, nil
}

func TestMappingCustomArrayUri(t *testing.T) {
	var s struct {
		FileData objectID `uri:"id"`
	}
	val := `664a062ac74a8ad104e0e80f`
	err := mappingByPtr(&s, formSource{"id": {val}}, "uri")
	require.NoError(t, err)

	expected, _ := convertTo(val)
	assert.Equal(t, expected, s.FileData)
}

func TestMappingCustomArrayForm(t *testing.T) {
	var s struct {
		FileData objectID `form:"id"`
	}
	val := `664a062ac74a8ad104e0e80f`
	err := mappingByPtr(&s, formSource{"id": {val}}, "form")
	require.NoError(t, err)

	expected, _ := convertTo(val)
	assert.Equal(t, expected, s.FileData)
}

func TestMappingCustomArrayOfArrayUri(t *testing.T) {
	id1, _ := convertTo(`664a062ac74a8ad104e0e80e`)
	id2, _ := convertTo(`664a062ac74a8ad104e0e80f`)

	var s struct {
		FileData []objectID `uri:"ids" collection_format:"csv"`
	}
	err := mappingByPtr(
		&s,
		formSource{"ids": {`664a062ac74a8ad104e0e80e,664a062ac74a8ad104e0e80f`}},
		"uri",
	)
	require.NoError(t, err)
	assert.Equal(t, []objectID{id1, id2}, s.FileData)
}

func TestMappingCustomArrayOfArrayForm(t *testing.T) {
	id1, _ := convertTo(`664a062ac74a8ad104e0e80e`)
	id2, _ := convertTo(`664a062ac74a8ad104e0e80f`)

	var s struct {
		FileData []objectID `form:"ids" collection_format:"csv"`
	}
	err := mappingByPtr(
		&s,
		formSource{"ids": {`664a062ac74a8ad104e0e80e,664a062ac74a8ad104e0e80f`}},
		"form",
	)
	require.NoError(t, err)
	assert.Equal(t, []objectID{id1, id2}, s.FileData)
}

// ====  TextUnmarshaler tests START ====

type customUnmarshalTextHex int

func (f *customUnmarshalTextHex) UnmarshalText(text []byte) error {
	v, err := strconv.ParseInt(string(text), 16, 64)
	if err != nil {
		return err
	}
	*f = customUnmarshalTextHex(v)
	return nil
}

// verify type implements TextUnmarshaler
var _ encoding.TextUnmarshaler = (*customUnmarshalTextHex)(nil)

func TestMappingCustomUnmarshalTextHexUri(t *testing.T) {
	var s struct {
		Field customUnmarshalTextHex `uri:"field,parser=encoding.TextUnmarshaler"`
	}
	err := mappingByPtr(&s, formSource{"field": {`f5`}}, "uri")
	require.NoError(t, err)
	assert.EqualValues(t, 245, s.Field)
}

func TestMappingCustomUnmarshalTextHexForm(t *testing.T) {
	var s struct {
		Field customUnmarshalTextHex `form:"field,parser=encoding.TextUnmarshaler"`
	}
	err := mappingByPtr(&s, formSource{"field": {`f5`}}, "form")
	require.NoError(t, err)
	assert.EqualValues(t, 245, s.Field)
}

func TestMappingCustomUnmarshalTextHexDefault(t *testing.T) {
	var s struct {
		Field customUnmarshalTextHex `form:"field,default=f5,parser=encoding.TextUnmarshaler"`
	}
	err := mappingByPtr(&s, formSource{"field1": {}}, "form")
	require.NoError(t, err)
	assert.EqualValues(t, 0xf5, s.Field)
}

type customUnmarshalTextType struct {
	Protocol string
	Path     string
	Name     string
}

func (f *customUnmarshalTextType) UnmarshalText(text []byte) error {
	parts := strings.Split(string(text), ":")
	if len(parts) != 3 {
		return errors.New("invalid format")
	}
	f.Protocol = parts[0]
	f.Path = parts[1]
	f.Name = parts[2]
	return nil
}

var _ encoding.TextUnmarshaler = (*customUnmarshalTextType)(nil)

func TestMappingCustomStructTypeUnmarshalTextForm(t *testing.T) {
	var s struct {
		FileData customUnmarshalTextType `form:"data,parser=encoding.TextUnmarshaler"`
	}
	err := mappingByPtr(&s, formSource{"data": {`file:/foo:happiness`}}, "form")
	require.NoError(t, err)

	assert.Equal(t, "file", s.FileData.Protocol)
	assert.Equal(t, "/foo", s.FileData.Path)
	assert.Equal(t, "happiness", s.FileData.Name)
}

func TestMappingCustomStructTypeUnmarshalTextUri(t *testing.T) {
	var s struct {
		FileData customUnmarshalTextType `uri:"data,parser=encoding.TextUnmarshaler"`
	}
	err := mappingByPtr(&s, formSource{"data": {`file:/foo:happiness`}}, "uri")
	require.NoError(t, err)

	assert.Equal(t, "file", s.FileData.Protocol)
	assert.Equal(t, "/foo", s.FileData.Path)
	assert.Equal(t, "happiness", s.FileData.Name)
}

func TestMappingCustomPointerStructTypeUnmarshalTextForm(t *testing.T) {
	var s struct {
		FileData *customUnmarshalTextType `form:"data,parser=encoding.TextUnmarshaler"`
	}
	err := mappingByPtr(&s, formSource{"data": {`file:/foo:happiness`}}, "form")
	require.NoError(t, err)

	assert.Equal(t, "file", s.FileData.Protocol)
	assert.Equal(t, "/foo", s.FileData.Path)
	assert.Equal(t, "happiness", s.FileData.Name)
}

func TestMappingCustomPointerStructTypeUnmarshalTextUri(t *testing.T) {
	var s struct {
		FileData *customUnmarshalTextType `uri:"data,parser=encoding.TextUnmarshaler"`
	}
	err := mappingByPtr(&s, formSource{"data": {`file:/foo:happiness`}}, "uri")
	require.NoError(t, err)

	assert.Equal(t, "file", s.FileData.Protocol)
	assert.Equal(t, "/foo", s.FileData.Path)
	assert.Equal(t, "happiness", s.FileData.Name)
}

type customPathUnmarshalText []string

func (p *customPathUnmarshalText) UnmarshalText(text []byte) error {
	elems := strings.Split(string(text), "/")
	n := len(elems)
	if n < 2 {
		return errors.New("invalid format")
	}

	*p = elems
	return nil
}

var _ encoding.TextUnmarshaler = (*customPathUnmarshalText)(nil)

func TestMappingCustomSliceUnmarshalTextUri(t *testing.T) {
	var s struct {
		FileData customPathUnmarshalText `uri:"path,parser=encoding.TextUnmarshaler"`
	}
	err := mappingByPtr(&s, formSource{"path": {`bar/foo`}}, "uri")
	require.NoError(t, err)

	assert.Equal(t, "bar", s.FileData[0])
	assert.Equal(t, "foo", s.FileData[1])
}

func TestMappingCustomSliceUnmarshalTextForm(t *testing.T) {
	var s struct {
		FileData customPathUnmarshalText `form:"path,parser=encoding.TextUnmarshaler"`
	}
	err := mappingByPtr(&s, formSource{"path": {`bar/foo`}}, "form")
	require.NoError(t, err)

	assert.Equal(t, "bar", s.FileData[0])
	assert.Equal(t, "foo", s.FileData[1])
}

func TestMappingCustomSliceUnmarshalTextStopsWhenError(t *testing.T) {
	var s struct {
		FileData customPathUnmarshalText `form:"path,parser=encoding.TextUnmarshaler"`
	}
	err := mappingByPtr(&s, formSource{"path": {"invalid"}}, "form")
	require.ErrorContains(t, err, "invalid format")
	require.Empty(t, s.FileData)
}

func TestMappingCustomSliceOfSliceUnmarshalTextUri(t *testing.T) {
	var s struct {
		FileData []customPathUnmarshalText `uri:"path,parser=encoding.TextUnmarshaler" collection_format:"csv"`
	}
	err := mappingByPtr(&s, formSource{"path": {"bar/foo,bar/foo/spam"}}, "uri")
	require.NoError(t, err)
	assert.Equal(t, []customPathUnmarshalText{{"bar", "foo"}, {"bar", "foo", "spam"}}, s.FileData)
}

func TestMappingCustomSliceOfSliceUnmarshalTextForm(t *testing.T) {
	var s struct {
		FileData []customPathUnmarshalText `form:"path,parser=encoding.TextUnmarshaler" collection_format:"csv"`
	}
	err := mappingByPtr(&s, formSource{"path": {"bar/foo,bar/foo/spam"}}, "form")
	require.NoError(t, err)
	assert.Equal(t, []customPathUnmarshalText{{"bar", "foo"}, {"bar", "foo", "spam"}}, s.FileData)
}

func TestMappingCustomSliceOfSliceUnmarshalTextDefault(t *testing.T) {
	var s struct {
		FileData []customPathUnmarshalText `form:"path,default=bar/foo;bar/foo/spam,parser=encoding.TextUnmarshaler" collection_format:"csv"`
	}
	err := mappingByPtr(&s, formSource{"path": {}}, "form")
	require.NoError(t, err)
	assert.Equal(t, []customPathUnmarshalText{{"bar", "foo"}, {"bar", "foo", "spam"}}, s.FileData)
}

type objectIDUnmarshalText [12]byte

func (o *objectIDUnmarshalText) UnmarshalText(text []byte) error {
	oid, err := convertToOidUnmarshalText(string(text))
	if err != nil {
		return err
	}

	*o = oid
	return nil
}

func convertToOidUnmarshalText(s string) (objectIDUnmarshalText, error) {
	oid, err := convertTo(s)
	return objectIDUnmarshalText(oid), err
}

var _ encoding.TextUnmarshaler = (*objectIDUnmarshalText)(nil)

func TestMappingCustomArrayUnmarshalTextUri(t *testing.T) {
	var s struct {
		FileData objectIDUnmarshalText `uri:"id,parser=encoding.TextUnmarshaler"`
	}
	val := `664a062ac74a8ad104e0e80f`
	err := mappingByPtr(&s, formSource{"id": {val}}, "uri")
	require.NoError(t, err)

	expected, _ := convertToOidUnmarshalText(val)
	assert.Equal(t, expected, s.FileData)
}

func TestMappingCustomArrayUnmarshalTextForm(t *testing.T) {
	var s struct {
		FileData objectIDUnmarshalText `form:"id,parser=encoding.TextUnmarshaler"`
	}
	val := `664a062ac74a8ad104e0e80f`
	err := mappingByPtr(&s, formSource{"id": {val}}, "form")
	require.NoError(t, err)

	expected, _ := convertToOidUnmarshalText(val)
	assert.Equal(t, expected, s.FileData)
}

func TestMappingCustomArrayOfArrayUnmarshalTextUri(t *testing.T) {
	id1, _ := convertToOidUnmarshalText(`664a062ac74a8ad104e0e80e`)
	id2, _ := convertToOidUnmarshalText(`664a062ac74a8ad104e0e80f`)

	var s struct {
		FileData []objectIDUnmarshalText `uri:"ids,parser=encoding.TextUnmarshaler" collection_format:"csv"`
	}
	err := mappingByPtr(
		&s,
		formSource{"ids": {`664a062ac74a8ad104e0e80e,664a062ac74a8ad104e0e80f`}},
		"uri",
	)
	require.NoError(t, err)
	assert.Equal(t, []objectIDUnmarshalText{id1, id2}, s.FileData)
}

func TestMappingCustomArrayOfArrayUnmarshalTextForm(t *testing.T) {
	id1, _ := convertToOidUnmarshalText(`664a062ac74a8ad104e0e80e`)
	id2, _ := convertToOidUnmarshalText(`664a062ac74a8ad104e0e80f`)

	var s struct {
		FileData []objectIDUnmarshalText `form:"ids,parser=encoding.TextUnmarshaler" collection_format:"csv"`
	}
	err := mappingByPtr(
		&s,
		formSource{"ids": {`664a062ac74a8ad104e0e80e,664a062ac74a8ad104e0e80f`}},
		"form",
	)
	require.NoError(t, err)
	assert.Equal(t, []objectIDUnmarshalText{id1, id2}, s.FileData)
}

func TestMappingCustomArrayOfArrayUnmarshalTextDefault(t *testing.T) {
	id1, _ := convertToOidUnmarshalText(`664a062ac74a8ad104e0e80e`)
	id2, _ := convertToOidUnmarshalText(`664a062ac74a8ad104e0e80f`)

	var s struct {
		FileData []objectIDUnmarshalText `form:"ids,default=664a062ac74a8ad104e0e80e;664a062ac74a8ad104e0e80f,parser=encoding.TextUnmarshaler" collection_format:"csv"`
	}
	err := mappingByPtr(&s, formSource{"ids": {}}, "form")
	require.NoError(t, err)
	assert.Equal(t, []objectIDUnmarshalText{id1, id2}, s.FileData)
}

// If someone specifies parser=TextUnmarshaler and it's not defined for the type, gin should revert to using its default
// binding logic.
func TestMappingUsingBindUnmarshalerAndTextUnmarshalerWhenOnlyBindUnmarshalerDefined(t *testing.T) {
	var s struct {
		Hex                customUnmarshalParamHex `form:"hex"`
		HexByUnmarshalText customUnmarshalParamHex `form:"hex2,parser=encoding.TextUnmarshaler"`
	}
	err := mappingByPtr(&s, formSource{
		"hex":  {`f5`},
		"hex2": {`f5`},
	}, "form")
	require.NoError(t, err)

	assert.EqualValues(t, 0xf5, s.Hex)
	assert.EqualValues(t, 0xf5, s.HexByUnmarshalText) // reverts to BindUnmarshaler binding
}

// If someone does not specify parser=TextUnmarshaler even when it's defined for the type, gin should ignore the
// UnmarshalText logic and continue using its default binding logic. (This ensures gin does not break backwards
// compatibility)
func TestMappingUsingBindUnmarshalerAndTextUnmarshalerWhenOnlyTextUnmarshalerDefined(t *testing.T) {
	var s struct {
		Hex                customUnmarshalTextHex `form:"hex"`
		HexByUnmarshalText customUnmarshalTextHex `form:"hex2,parser=encoding.TextUnmarshaler"`
	}
	err := mappingByPtr(&s, formSource{
		"hex":  {`11`},
		"hex2": {`11`},
	}, "form")
	require.NoError(t, err)

	assert.EqualValues(
		t,
		11,
		s.Hex,
	) // this is using default int binding, not our custom hex binding. 0x11 should be 17 in decimal
	assert.EqualValues(
		t,
		0x11,
		s.HexByUnmarshalText,
	) // correct expected value for normal hex binding
}

type customHexUnmarshalParamAndUnmarshalText int

func (f *customHexUnmarshalParamAndUnmarshalText) UnmarshalParam(param string) error {
	return errors.New("should not be called in unit test if parser tag present")
}

func (f *customHexUnmarshalParamAndUnmarshalText) UnmarshalText(text []byte) error {
	v, err := strconv.ParseInt(string(text), 16, 64)
	if err != nil {
		return err
	}
	*f = customHexUnmarshalParamAndUnmarshalText(v)
	return nil
}

// If a type has both UnmarshalParam and UnmarshalText methods defined, but the parser tag is set to TextUnmarshaler,
// then only the UnmarshalText method should be invoked.
func TestMappingUsingTextUnmarshalerWhenBindUnmarshalerAlsoDefined(t *testing.T) {
	var s struct {
		Hex customHexUnmarshalParamAndUnmarshalText `form:"hex,parser=encoding.TextUnmarshaler"`
	}
	err := mappingByPtr(&s, formSource{
		"hex": {`f5`},
	}, "form")
	require.NoError(t, err)

	assert.EqualValues(t, 0xf5, s.Hex)
}

// ====  TextUnmarshaler tests END ====

func TestMappingEmptyValues(t *testing.T) {
	t.Run("slice with default", func(t *testing.T) {
		var s struct {
			Slice []int `form:"slice,default=5"`
		}

		// field not present
		err := mappingByPtr(&s, formSource{}, "form")
		require.NoError(t, err)
		assert.Equal(t, []int{5}, s.Slice)

		// field present but empty
		err = mappingByPtr(&s, formSource{"slice": {}}, "form")
		require.NoError(t, err)
		assert.Equal(t, []int{5}, s.Slice)

		// field present with values
		err = mappingByPtr(&s, formSource{"slice": {"1", "2", "3"}}, "form")
		require.NoError(t, err)
		assert.Equal(t, []int{1, 2, 3}, s.Slice)
	})

	t.Run("array with default", func(t *testing.T) {
		var s struct {
			Array [1]int `form:"array,default=5"`
		}

		// field not present
		err := mappingByPtr(&s, formSource{}, "form")
		require.NoError(t, err)
		assert.Equal(t, [1]int{5}, s.Array)

		// field present but empty
		err = mappingByPtr(&s, formSource{"array": {}}, "form")
		require.NoError(t, err)
		assert.Equal(t, [1]int{5}, s.Array)
	})

	t.Run("slice without default", func(t *testing.T) {
		var s struct {
			Slice []int `form:"slice"`
		}

		// field present but empty
		err := mappingByPtr(&s, formSource{"slice": {}}, "form")
		require.NoError(t, err)
		assert.Equal(t, []int(nil), s.Slice)
	})

	t.Run("array without default", func(t *testing.T) {
		var s struct {
			Array [1]int `form:"array"`
		}

		// field present but empty
		err := mappingByPtr(&s, formSource{"array": {}}, "form")
		require.NoError(t, err)
		assert.Equal(t, [1]int{0}, s.Array)
	})

	t.Run("slice with collection format", func(t *testing.T) {
		var s struct {
			SliceMulti []int `form:"slice_multi,default=1;2;3" collection_format:"multi"`
			SliceCsv   []int `form:"slice_csv,default=1;2;3" collection_format:"csv"`
		}

		// field not present
		err := mappingByPtr(&s, formSource{}, "form")
		require.NoError(t, err)
		assert.Equal(t, []int{1, 2, 3}, s.SliceMulti)
		assert.Equal(t, []int{1, 2, 3}, s.SliceCsv)

		// field present but empty
		err = mappingByPtr(&s, formSource{"slice_multi": {}, "slice_csv": {}}, "form")
		require.NoError(t, err)
		assert.Equal(t, []int{1, 2, 3}, s.SliceMulti)
		assert.Equal(t, []int{1, 2, 3}, s.SliceCsv)
	})
}

type semicolonParamList []string

func (l *semicolonParamList) UnmarshalParam(param string) error {
	*l = strings.Split(param, ";")
	return nil
}

type semicolonTextList []string

func (l *semicolonTextList) UnmarshalText(text []byte) error {
	*l = strings.Split(string(text), ";")
	return nil
}

func TestMappingPointerCustomUnmarshalerKeepsRawDefault(t *testing.T) {
	var s struct {
		Param    *semicolonParamList `form:",default=a;b"`
		ParamCsv *semicolonParamList `form:",default=a;b" collection_format:"csv"`
		Text     *semicolonTextList  `form:",default=a;b,parser=encoding.TextUnmarshaler"`
	}
	require.NoError(t, mappingByPtr(&s, formSource{}, "form"))

	assert.Equal(t, &semicolonParamList{"a", "b"}, s.Param)
	assert.Equal(t, &semicolonParamList{"a", "b"}, s.ParamCsv)
	assert.Equal(t, &semicolonTextList{"a", "b"}, s.Text)
}

type recursiveNode struct {
	Name   string `form:"name"`
	Parent *recursiveNode
}

type cycleA struct {
	B *cycleB
}

type cycleB struct {
	X int `form:"x"`
	A *cycleA
}

func TestMappingRecursiveStruct(t *testing.T) {
	var s recursiveNode
	err := mappingByPtr(&s, formSource{}, "form")
	require.NoError(t, err)
	assert.Nil(t, s.Parent)
}

func TestMappingRecursiveStructSetsFieldsOutsideCycle(t *testing.T) {
	var s recursiveNode
	err := mappingByPtr(&s, formSource{"name": {"root"}}, "form")
	require.NoError(t, err)
	assert.Equal(t, "root", s.Name)
	assert.Nil(t, s.Parent)
}

func TestMappingRecursiveStructFieldAsWholeValue(t *testing.T) {
	var s recursiveNode
	err := mappingByPtr(&s, formSource{"Parent": {`{"Name": "p"}`}}, "form")
	require.NoError(t, err)
	require.NotNil(t, s.Parent)
	assert.Equal(t, "p", s.Parent.Name)
}

func TestMappingMutuallyRecursiveStructs(t *testing.T) {
	var s cycleA
	err := mappingByPtr(&s, formSource{}, "form")
	require.NoError(t, err)
	assert.Nil(t, s.B)

	err = mappingByPtr(&s, formSource{"x": {"1"}}, "form")
	require.NoError(t, err)
	require.NotNil(t, s.B)
	assert.Equal(t, 1, s.B.X)
	assert.Nil(t, s.B.A)
}

func TestMappingDeepNonRecursiveStruct(t *testing.T) {
	type chainL6 struct {
		Leaf string `form:"leaf"`
	}
	type chainL5 struct{ N *chainL6 }
	type chainL4 struct{ N *chainL5 }
	type chainL3 struct{ N *chainL4 }
	type chainL2 struct{ N *chainL3 }
	type chainL1 struct{ N *chainL2 }

	var s chainL1
	err := mappingByPtr(&s, formSource{"leaf": {"hello"}}, "form")
	require.NoError(t, err)
	require.NotNil(t, s.N)
	require.NotNil(t, s.N.N)
	require.NotNil(t, s.N.N.N)
	require.NotNil(t, s.N.N.N.N)
	require.NotNil(t, s.N.N.N.N.N)
	assert.Equal(t, "hello", s.N.N.N.N.N.Leaf)
}

func TestMappingSameTypeSiblingFields(t *testing.T) {
	type siblingT struct {
		V int `form:"v"`
	}
	var s struct {
		X *siblingT
		Y *siblingT
	}

	err := mappingByPtr(&s, formSource{"v": {"1"}}, "form")
	require.NoError(t, err)
	require.NotNil(t, s.X)
	require.NotNil(t, s.Y)
	assert.Equal(t, 1, s.X.V)
	assert.Equal(t, 1, s.Y.V)
}

func TestMappingEmbeddedStructShadowing(t *testing.T) {
	t.Run("outer field shadows embedded field regardless of declaration order", func(t *testing.T) {
		type Super struct {
			Problem []int  `form:"problem"`
			Keep    string `form:"keep"`
		}
		type EmbeddedFirst struct {
			Super
			Problem string `form:"problem"`
		}
		type OuterFirst struct {
			Problem string `form:"problem"`
			Super
		}

		// Non-integer value should bind to outer string without failing on embedded []int.
		var ef EmbeddedFirst
		err := mapForm(&ef, map[string][]string{"problem": {"abc"}, "keep": {"ok"}})
		require.NoError(t, err)
		assert.Equal(t, "abc", ef.Problem)
		assert.Nil(t, ef.Super.Problem)
		assert.Equal(t, "ok", ef.Keep)

		var of OuterFirst
		err = mapForm(&of, map[string][]string{"problem": {"abc"}, "keep": {"ok"}})
		require.NoError(t, err)
		assert.Equal(t, "abc", of.Problem)
		assert.Nil(t, of.Super.Problem)
		assert.Equal(t, "ok", of.Keep)

		// Integer-like value should only populate the outer field, not both.
		var efNum EmbeddedFirst
		err = mapForm(&efNum, map[string][]string{"problem": {"42"}, "keep": {"ok"}})
		require.NoError(t, err)
		assert.Equal(t, "42", efNum.Problem)
		assert.Nil(t, efNum.Super.Problem)
		assert.Equal(t, "ok", efNum.Keep)

		var ofNum OuterFirst
		err = mapForm(&ofNum, map[string][]string{"problem": {"42"}, "keep": {"ok"}})
		require.NoError(t, err)
		assert.Equal(t, "42", ofNum.Problem)
		assert.Nil(t, ofNum.Super.Problem)
		assert.Equal(t, "ok", ofNum.Keep)
	})

	t.Run("embedded pointer struct stays nil when only shadowed field is sent", func(t *testing.T) {
		type Super struct {
			Problem []int  `form:"problem"`
			Keep    string `form:"keep"`
		}
		type One struct {
			*Super
			Problem string `form:"problem"`
		}

		var onlyShadowed One
		err := mapForm(&onlyShadowed, map[string][]string{"problem": {"abc"}})
		require.NoError(t, err)
		assert.Equal(t, "abc", onlyShadowed.Problem)
		assert.Nil(t, onlyShadowed.Super)

		var withKeep One
		err = mapForm(&withKeep, map[string][]string{"problem": {"abc"}, "keep": {"ok"}})
		require.NoError(t, err)
		assert.Equal(t, "abc", withKeep.Problem)
		require.NotNil(t, withKeep.Super)
		assert.Nil(t, withKeep.Super.Problem)
		assert.Equal(t, "ok", withKeep.Keep)
	})

	t.Run("multi-level embedded structs", func(t *testing.T) {
		type GrandParent struct {
			A []int  `form:"a"`
			B []int  `form:"b"`
			C string `form:"c"`
		}
		type Parent struct {
			*GrandParent
			B string `form:"b"`
		}
		type Child struct {
			*Parent
			A string `form:"a"`
		}

		var c Child
		err := mapForm(&c, map[string][]string{"a": {"alpha"}, "b": {"beta"}, "c": {"gamma"}})
		require.NoError(t, err)
		assert.Equal(t, "alpha", c.A)
		require.NotNil(t, c.Parent)
		assert.Equal(t, "beta", c.B)
		require.NotNil(t, c.GrandParent)
		assert.Nil(t, c.GrandParent.A)
		assert.Nil(t, c.GrandParent.B)
		assert.Equal(t, "gamma", c.C)
	})

	t.Run("shallower sibling embedded field shadows deeper embedded field", func(t *testing.T) {
		type Deep struct {
			Problem []int  `form:"problem"`
			DeepVal string `form:"deep"`
		}
		type BranchA struct {
			Deep
		}
		type BranchB struct {
			Problem string `form:"problem"`
		}
		type Root struct {
			BranchA
			BranchB
		}

		var r Root
		err := mapForm(&r, map[string][]string{"problem": {"abc"}, "deep": {"yes"}})
		require.NoError(t, err)
		assert.Equal(t, "abc", r.BranchB.Problem)
		assert.Nil(t, r.Deep.Problem)
		assert.Equal(t, "yes", r.DeepVal)
	})

	t.Run("tagged field dominates untagged field at same depth", func(t *testing.T) {
		type BranchA struct {
			Problem []int
		}
		type BranchB struct {
			Problem string `form:"Problem"`
		}
		type Root struct {
			BranchA
			BranchB
		}

		var r Root
		err := mapForm(&r, map[string][]string{"Problem": {"abc"}})
		require.NoError(t, err)
		assert.Equal(t, "abc", r.BranchB.Problem)
		assert.Nil(t, r.BranchA.Problem)
	})

	t.Run("untagged outer field shadows tagged embedded field with same key", func(t *testing.T) {
		type Super struct {
			Problem []int `form:"Problem"`
		}
		type One struct {
			Super
			Problem string
		}

		var o One
		err := mapForm(&o, map[string][]string{"Problem": {"abc"}})
		require.NoError(t, err)
		assert.Equal(t, "abc", o.Problem)
		assert.Nil(t, o.Super.Problem)
	})

	t.Run("different field names sharing same tag", func(t *testing.T) {
		type Super struct {
			Legacy []int `form:"problem"`
		}
		type One struct {
			Super
			Current string `form:"problem"`
		}

		var o One
		err := mapForm(&o, map[string][]string{"problem": {"abc"}})
		require.NoError(t, err)
		assert.Equal(t, "abc", o.Current)
		assert.Nil(t, o.Legacy)
	})

	t.Run("same field name with different tags binds both", func(t *testing.T) {
		type Super struct {
			Problem []int `form:"super_problem"`
		}
		type One struct {
			Super
			Problem string `form:"problem"`
		}

		var o One
		err := mapForm(&o, map[string][]string{"problem": {"abc"}, "super_problem": {"1", "2"}})
		require.NoError(t, err)
		assert.Equal(t, "abc", o.Problem)
		assert.Equal(t, []int{1, 2}, o.Super.Problem)
	})

	t.Run("ignored outer field does not shadow embedded field", func(t *testing.T) {
		type Super struct {
			Problem string `form:"problem"`
		}
		type One struct {
			Super
			Problem string `form:"-"`
		}

		var o One
		err := mapForm(&o, map[string][]string{"problem": {"abc"}})
		require.NoError(t, err)
		assert.Empty(t, o.Problem)
		assert.Equal(t, "abc", o.Super.Problem)
	})

	t.Run("shadowed embedded field default value is not applied", func(t *testing.T) {
		type Super struct {
			Problem int `form:"problem,default=99"`
		}
		type One struct {
			Super
			Problem string `form:"problem"`
		}

		var o One
		err := mapForm(&o, map[string][]string{})
		require.NoError(t, err)
		assert.Empty(t, o.Problem)
		assert.Equal(t, 0, o.Super.Problem)
	})

	t.Run("unexported embedded struct with shadowed field", func(t *testing.T) {
		type hidden struct {
			Problem []int  `form:"problem"`
			Keep    string `form:"keep"`
			secret  string `form:"secret"`
		}
		type One struct {
			hidden
			Problem string `form:"problem"`
		}

		var o One
		err := mapForm(
			&o,
			map[string][]string{"problem": {"abc"}, "keep": {"ok"}, "secret": {"nope"}},
		)
		require.NoError(t, err)
		assert.Equal(t, "abc", o.Problem)
		assert.Nil(t, o.hidden.Problem)
		assert.Equal(t, "ok", o.Keep)
		assert.Empty(t, o.secret)
	})

	t.Run("non-shadowed embedded field error propagates", func(t *testing.T) {
		type Super struct {
			Problem []int `form:"problem"`
			Count   int   `form:"count"`
		}
		type One struct {
			Super
			Problem string `form:"problem"`
		}

		var o One
		err := mapForm(&o, map[string][]string{"problem": {"abc"}, "count": {"not-an-int"}})
		require.Error(t, err)
	})

	t.Run("named nested struct applies its own embedded shadowing", func(t *testing.T) {
		type Super struct {
			Problem []int  `form:"problem"`
			Keep    string `form:"keep"`
		}
		type Inner struct {
			Super
			Problem string `form:"problem"`
		}
		type Outer struct {
			Inner Inner
		}

		var o Outer
		err := mapForm(&o, map[string][]string{"problem": {"abc"}, "keep": {"ok"}})
		require.NoError(t, err)
		assert.Equal(t, "abc", o.Inner.Problem)
		assert.Nil(t, o.Inner.Super.Problem)
		assert.Equal(t, "ok", o.Inner.Keep)
	})

	t.Run("self-referential embedded struct pointer terminates", func(t *testing.T) {
		type selfEmbed struct {
			*selfEmbed
			Name string `form:"name"`
		}

		var s selfEmbed
		err := mapForm(&s, map[string][]string{"name": {"alice"}})
		require.NoError(t, err)
		assert.Equal(t, "alice", s.Name)
		assert.Nil(t, s.selfEmbed)
	})

	t.Run("uri and header binding honor embedded shadowing", func(t *testing.T) {
		type SuperURI struct {
			ID int `uri:"id"`
		}
		type OneURI struct {
			SuperURI
			ID string `uri:"id"`
		}

		var u OneURI
		err := mapURI(&u, map[string][]string{"id": {"abc"}})
		require.NoError(t, err)
		assert.Equal(t, "abc", u.ID)
		assert.Equal(t, 0, u.SuperURI.ID)

		type SuperHeader struct {
			Token int `header:"x-token"`
		}
		type OneHeader struct {
			SuperHeader
			Token string `header:"X-Token"`
		}

		var h OneHeader
		err = mapHeader(&h, map[string][]string{"X-Token": {"secret"}})
		require.NoError(t, err)
		assert.Equal(t, "secret", h.Token)
		assert.Equal(t, 0, h.SuperHeader.Token)
	})
}
