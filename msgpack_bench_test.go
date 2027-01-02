// Copyright 2027 Gin Core Team. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build !nomsgpack

package gin

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin/render"
)

func BenchmarkMsgPackResponse(b *testing.B) {
	type product struct {
		ID    int
		Name  string
		Price int
	}
	products := make([]product, 100)
	for i := range products {
		products[i] = product{i, "Coffee beans", 1499}
	}
	for _, tc := range []struct {
		name     string
		response render.Render
	}{
		{"Single", render.MsgPack{Data: products[0]}},
		{"List", render.MsgPack{Data: products}},
		{"JSONControl", render.JSON{Data: products[0]}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			router := New()
			router.GET("/products", func(c *Context) { c.Render(http.StatusOK, tc.response) })
			req := httptest.NewRequest(http.MethodGet, "/products", nil)
			b.ReportAllocs()
			for b.Loop() {
				w := httptest.NewRecorder()
				router.ServeHTTP(w, req)
				if w.Code != http.StatusOK || w.Body.Len() == 0 {
					b.Fatal("missing response")
				}
			}
		})
	}
}
