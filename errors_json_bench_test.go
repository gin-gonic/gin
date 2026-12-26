package gin

import (
	"errors"
	"testing"
)

type benchMeta struct{ A string }

var sink any

func BenchmarkErrJSON(b *testing.B) {
	for _, c := range []struct {
		n string
		m any
	}{
		{"H", H{"a": 1, "b": "x", "c": true}},
		{"mapString", map[string]string{"a": "1", "b": "2", "c": "3"}},
		{"nil", nil},
		{"struct", benchMeta{"x"}},
	} {
		e := &Error{Err: errors.New("boom"), Meta: c.m}
		b.Run(c.n, func(b *testing.B) {
			for b.Loop() {
				sink = e.JSON()
			}
		})
		b.Run("marshal_"+c.n, func(b *testing.B) {
			for b.Loop() {
				sink, _ = e.MarshalJSON()
			}
		})
	}
}
