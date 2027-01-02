// Copyright 2020 Gin Core Team. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build !nomsgpack

package binding

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/ugorji/go/codec"
)

func TestBindingMsgPack(t *testing.T) {
	test := FooStruct{
		Foo: "bar",
	}

	h := new(codec.MsgpackHandle)
	assert.NotNil(t, h)
	buf := bytes.NewBuffer([]byte{})
	assert.NotNil(t, buf)
	err := codec.NewEncoder(buf, h).Encode(test)
	require.NoError(t, err)

	data := buf.Bytes()

	testMsgPackBodyBinding(t,
		MsgPack, "msgpack",
		"/", "/",
		string(data), string(data[1:]))
}

func testMsgPackBodyBinding(t *testing.T, b Binding, name, path, badPath, body, badBody string) {
	assert.Equal(t, name, b.Name())

	obj := FooStruct{}
	req := requestWithBody(http.MethodPost, path, body)
	req.Header.Add("Content-Type", MIMEMSGPACK)
	err := b.Bind(req, &obj)
	require.NoError(t, err)
	assert.Equal(t, "bar", obj.Foo)

	obj = FooStruct{}
	req = requestWithBody(http.MethodPost, badPath, badBody)
	req.Header.Add("Content-Type", MIMEMSGPACK)
	err = MsgPack.Bind(req, &obj)
	require.Error(t, err)
}

func TestBindingDefaultMsgPack(t *testing.T) {
	assert.Equal(t, MsgPack, Default(http.MethodPost, MIMEMSGPACK))
	assert.Equal(t, MsgPack, Default(http.MethodPut, MIMEMSGPACK2))
}

func TestBindingMsgPackNilRequestAndBody(t *testing.T) {
	t.Run("nil request", func(t *testing.T) {
		var obj FooStruct
		err := MsgPack.Bind(nil, &obj)
		require.EqualError(t, err, "invalid request")
	})
	t.Run("nil body", func(t *testing.T) {
		var obj FooStruct
		req, err := http.NewRequest(http.MethodPost, "/", nil)
		require.NoError(t, err)
		err = MsgPack.Bind(req, &obj)
		require.EqualError(t, err, "invalid request")
	})
}

func TestBindingMsgPackNilPayloadValidatesTarget(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, codec.NewEncoder(&buf, new(codec.MsgpackHandle)).Encode(nil))

	t.Run("BindBody", func(t *testing.T) {
		var obj FooStruct
		err := MsgPack.BindBody(buf.Bytes(), &obj)
		require.ErrorContains(t, err, "Foo")
	})

	t.Run("Bind", func(t *testing.T) {
		var obj FooStruct
		req := requestWithBody(http.MethodPost, "/", buf.String())
		req.Header.Set("Content-Type", MIMEMSGPACK)
		err := MsgPack.Bind(req, &obj)
		require.ErrorContains(t, err, "Foo")
	})
}

func TestBindingMsgPackInvalidTarget(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(
		t,
		codec.NewEncoder(&buf, new(codec.MsgpackHandle)).Encode(FooStruct{Foo: "bar"}),
	)
	data := buf.Bytes()

	t.Run("nil", func(t *testing.T) {
		require.Error(t, MsgPack.BindBody(data, nil))
	})

	t.Run("typed nil pointer", func(t *testing.T) {
		var obj *FooStruct
		require.Error(t, MsgPack.BindBody(data, obj))
	})

	t.Run("non-pointer struct", func(t *testing.T) {
		var obj FooStruct
		require.Error(t, MsgPack.BindBody(data, obj))
	})
}
