// Copyright 2026 Gin Core Team. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package binding

import (
	"mime/multipart"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type planList []string

func (l *planList) UnmarshalParam(s string) error {
	*l = strings.Split(s, "|")
	return nil
}

type planPair [2]string

func (p *planPair) UnmarshalParam(s string) error {
	p[0], p[1], _ = strings.Cut(s, "|")
	return nil
}

func TestMappingPlanScalarKinds(t *testing.T) {
	var s struct {
		I    int
		I8   int8
		I16  int16
		I32  int32
		I64  int64
		U    uint
		U8   uint8
		U16  uint16
		U32  uint32
		U64  uint64
		B    bool
		F32  float32
		F64  float64
		M    map[string]int
		St   struct{ A int }
		File multipart.FileHeader
	}
	form := map[string][]string{
		"M":    {`{"a":1}`},
		"St":   {`{"A":1}`},
		"File": {"ignored"},
		"B":    {"true"},
	}
	for _, k := range []string{"I", "I8", "I16", "I32", "I64", "U", "U8", "U16", "U32", "U64", "F32", "F64"} {
		form[k] = []string{" 7 "}
	}

	require.NoError(t, mapForm(&s, form))
	assert.Equal(t, 7, s.I)
	assert.Equal(t, int8(7), s.I8)
	assert.Equal(t, int16(7), s.I16)
	assert.Equal(t, int32(7), s.I32)
	assert.Equal(t, int64(7), s.I64)
	assert.Equal(t, uint(7), s.U)
	assert.Equal(t, uint8(7), s.U8)
	assert.Equal(t, uint16(7), s.U16)
	assert.Equal(t, uint32(7), s.U32)
	assert.Equal(t, uint64(7), s.U64)
	assert.True(t, s.B)
	assert.InDelta(t, 7, s.F32, 0)
	assert.InDelta(t, 7, s.F64, 0)
	assert.Equal(t, map[string]int{"a": 1}, s.M)
	assert.Equal(t, 1, s.St.A)
}

func TestMappingPlanSlicesAndArrays(t *testing.T) {
	var s struct {
		S  []string  `form:"s,default=a;b"`
		A  [2]string `form:"a,default=a;b"`
		NS []string
		NA [2]string
		CS planList
		CA planPair
	}

	require.NoError(t, mapForm(&s, map[string][]string{
		"s": {}, "a": {}, "NS": {}, "NA": {}, "CS": {"x|y"}, "CA": {"x|y"},
	}))
	assert.Equal(t, []string{"a", "b"}, s.S)
	assert.Equal(t, [2]string{"a", "b"}, s.A)
	assert.Nil(t, s.NS)
	assert.Equal(t, planList{"x", "y"}, s.CS)
	assert.Equal(t, planPair{"x", "y"}, s.CA)
}

func TestMappingPlanErrors(t *testing.T) {
	cases := map[string]any{
		"slice format": &struct {
			V []string `form:"v" collection_format:"bad"`
		}{},
		"array format": &struct {
			V [1]string `form:"v" collection_format:"bad"`
		}{},
		"array length": &struct {
			V [2]string `form:"v"`
		}{},
		"unknown type": &struct {
			V chan int `form:"v"`
		}{},
		"pointer field": &struct {
			V *int `form:"v"`
		}{},
		"nested field": &struct {
			N struct {
				V int `form:"v"`
			}
		}{},
		"unix time": &struct {
			V time.Time `form:"v" time_format:"unix"`
		}{},
		"time location": &struct {
			V time.Time `form:"v" time_location:"Nowhere/City"`
		}{},
		"time layout": &struct {
			V time.Time `form:"v"`
		}{},
	}

	for name, ptr := range cases {
		t.Run(name, func(t *testing.T) {
			require.Error(t, mapForm(ptr, map[string][]string{"v": {"abc"}}))
		})
	}
}

func TestMappingPlanTimes(t *testing.T) {
	var s struct {
		Sec   time.Time `form:"v" time_format:"unix"`
		Milli time.Time `form:"v" time_format:"unixmilli"`
		Micro time.Time `form:"v" time_format:"unixmicro"`
		Nano  time.Time `form:"v" time_format:"unixnano"`
		Empty time.Time `form:"empty"`
	}

	require.NoError(t, mapForm(&s, map[string][]string{"v": {"1000"}, "empty": {""}}))
	assert.Equal(t, time.Unix(1000, 0), s.Sec)
	assert.Equal(t, time.UnixMilli(1000), s.Milli)
	assert.Equal(t, time.UnixMicro(1000), s.Micro)
	assert.Equal(t, time.Unix(0, 1000), s.Nano)
	assert.True(t, s.Empty.IsZero())
}

type planNode struct {
	Name string    `form:"name"`
	Next *planNode `form:"-"`
	Self *planNode
}

func TestMappingPlanCycleAndMultiPointer(t *testing.T) {
	var s struct {
		P    **int `form:"p"`
		Node struct {
			N planNode
		}
	}

	assert.True(t, getStructPlan(reflect.TypeOf(s), "form").hasCycle)
}

func TestMappingPlanMapByValueAndUnmatchedPointer(t *testing.T) {
	m := map[string]string{}
	require.NoError(t, mapForm(m, map[string][]string{"a": {"b"}}))
	assert.Equal(t, map[string]string{"a": "b"}, m)

	var s struct {
		P *struct {
			A int `form:"a"`
		}
	}
	require.NoError(t, mapForm(&s, map[string][]string{}))
	assert.Nil(t, s.P)
	assert.False(t, planHasMatch(nil, nil))
}
