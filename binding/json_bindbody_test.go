package binding

import (
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type bindBodyUser struct {
	Name string `json:"name" binding:"required"`
}

func TestJSONBindBodyFastPathAndFallback(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{name: "valid", body: `{"name":"gin"}`},
		{name: "trailing data", body: `{"name":"gin"}xyz`},
		{name: "two objects", body: `{"name":"gin"}{"name":"other"}`},
		{name: "invalid JSON", body: `{"name":`, wantErr: true},
		{name: "validation error", body: `{}`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var obj bindBodyUser
			err := jsonBinding{}.BindBody([]byte(tt.body), &obj)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "gin", obj.Name)
		})
	}
}

type rejectingField struct {
	calls int
}

func (f *rejectingField) UnmarshalJSON([]byte) error {
	f.calls++
	return io.ErrUnexpectedEOF
}

func TestJSONBindBodyDoesNotRetryUnmarshalError(t *testing.T) {
	var obj struct {
		Name rejectingField `json:"name"`
	}
	err := JSON.BindBody([]byte(`{"name":"gin"}`), &obj)
	require.Error(t, err)
	assert.Equal(t, 1, obj.Name.calls)
}

func TestJSONBindBodyEmptyBodyReturnsEOF(t *testing.T) {
	var obj bindBodyUser
	err := jsonBinding{}.BindBody([]byte(""), &obj)
	require.ErrorIs(t, err, io.EOF)
}

func TestJSONBindBodyDisallowUnknownFields(t *testing.T) {
	old := EnableDecoderDisallowUnknownFields
	EnableDecoderDisallowUnknownFields = true
	defer func() { EnableDecoderDisallowUnknownFields = old }()

	var obj bindBodyUser
	err := jsonBinding{}.BindBody([]byte(`{"name":"gin","extra":1}`), &obj)
	require.Error(t, err)
}

func TestJSONBindBodyUseNumber(t *testing.T) {
	old := EnableDecoderUseNumber
	EnableDecoderUseNumber = true
	defer func() { EnableDecoderUseNumber = old }()

	var obj map[string]any
	require.NoError(t, jsonBinding{}.BindBody([]byte(`{"n":1}`), &obj))
	assert.NotEqual(t, float64(1), obj["n"])
}
