// Copyright 2017 Manu Martinez-Almeida. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package gin

import (
	"html/template"
	"net/http"
	"os"
	"testing"
)

func BenchmarkOneRoute(b *testing.B) {
	router := New()
	router.GET("/ping", func(c *Context) {})
	runRequest(b, router, http.MethodGet, "/ping")
}

func BenchmarkRemoveExtraSlash(b *testing.B) {
	router := New()
	router.RemoveExtraSlash = true
	router.GET("/api/v1/users/:id/profile", func(c *Context) {})
	for _, tc := range []struct{ name, path string }{
		{"shortID", "/api/v1/users/42/profile"},
		{"uuid", "/api/v1/users/12345678-1234-1234-1234-123456789abc/profile"},
		{"extraSlash", "/api//v1/users/42/profile"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			runRequest(b, router, http.MethodGet, tc.path)
		})
	}
}

func BenchmarkRecoveryMiddleware(b *testing.B) {
	router := New()
	router.Use(Recovery())
	router.GET("/", func(c *Context) {})
	runRequest(b, router, http.MethodGet, "/")
}

func BenchmarkLoggerMiddleware(b *testing.B) {
	router := New()
	router.Use(LoggerWithWriter(newMockWriter()))
	router.GET("/", func(c *Context) {})
	runRequest(b, router, http.MethodGet, "/")
}

func BenchmarkManyHandlers(b *testing.B) {
	router := New()
	router.Use(Recovery(), LoggerWithWriter(newMockWriter()))
	router.Use(func(c *Context) {})
	router.Use(func(c *Context) {})
	router.GET("/ping", func(c *Context) {})
	runRequest(b, router, http.MethodGet, "/ping")
}

func Benchmark5Params(b *testing.B) {
	DefaultWriter = os.Stdout
	router := New()
	router.Use(func(c *Context) {})
	router.GET("/param/:param1/:params2/:param3/:param4/:param5", func(c *Context) {})
	runRequest(b, router, http.MethodGet, "/param/path/to/parameter/john/12345")
}

func BenchmarkOneRouteJSON(b *testing.B) {
	router := New()
	data := struct {
		Status string `json:"status"`
	}{"ok"}
	router.GET("/json", func(c *Context) {
		c.JSON(http.StatusOK, data)
	})
	runRequest(b, router, http.MethodGet, "/json")
}

func BenchmarkOneRouteHTML(b *testing.B) {
	router := New()
	t := template.Must(template.New("index").Parse(`
		<html><body><h1>{{.}}</h1></body></html>`))
	router.SetHTMLTemplate(t)

	router.GET("/html", func(c *Context) {
		c.HTML(http.StatusOK, "index", "hola")
	})
	runRequest(b, router, http.MethodGet, "/html")
}

func BenchmarkOneRouteSet(b *testing.B) {
	router := New()
	router.GET("/ping", func(c *Context) {
		c.Set("key", "value")
	})
	runRequest(b, router, http.MethodGet, "/ping")
}

func BenchmarkOneRouteString(b *testing.B) {
	router := New()
	router.GET("/text", func(c *Context) {
		c.String(http.StatusOK, "this is a plain text")
	})
	runRequest(b, router, http.MethodGet, "/text")
}

func BenchmarkManyRoutesFirst(b *testing.B) {
	router := New()
	router.Any("/ping", func(c *Context) {})
	runRequest(b, router, http.MethodGet, "/ping")
}

func BenchmarkManyRoutesLast(b *testing.B) {
	router := New()
	router.Any("/ping", func(c *Context) {})
	runRequest(b, router, "OPTIONS", "/ping")
}

func Benchmark404(b *testing.B) {
	router := New()
	router.Any("/something", func(c *Context) {})
	router.NoRoute(func(c *Context) {})
	runRequest(b, router, http.MethodGet, "/ping")
}

func Benchmark404Many(b *testing.B) {
	router := New()
	router.GET("/", func(c *Context) {})
	router.GET("/path/to/something", func(c *Context) {})
	router.GET("/post/:id", func(c *Context) {})
	router.GET("/view/:id", func(c *Context) {})
	router.GET("/favicon.ico", func(c *Context) {})
	router.GET("/robots.txt", func(c *Context) {})
	router.GET("/delete/:id", func(c *Context) {})
	router.GET("/user/:id/:mode", func(c *Context) {})

	router.NoRoute(func(c *Context) {})
	runRequest(b, router, http.MethodGet, "/viewfake")
}

func Benchmark404WithMethodNotAllowed(b *testing.B) {
	router := New()
	router.HandleMethodNotAllowed = true
	h := func(*Context) {}
	router.HEAD("/api/version", h)
	router.GET("/api/version", h)
	router.POST("/api/chat", h)
	router.DELETE("/api/delete", h)
	router.NoRoute(h)
	runRequest(b, router, http.MethodGet, "/api/status")
}

type mockWriter struct {
	headers http.Header
}

func newMockWriter() *mockWriter {
	return &mockWriter{
		http.Header{},
	}
}

func (m *mockWriter) Header() (h http.Header) {
	return m.headers
}

func (m *mockWriter) Write(p []byte) (n int, err error) {
	return len(p), nil
}

func (m *mockWriter) WriteString(s string) (n int, err error) {
	return len(s), nil
}

func (m *mockWriter) WriteHeader(int) {}

func runRequest(b *testing.B, r *Engine, method, path string) {
	// create fake request
	req, err := http.NewRequest(method, path, nil)
	if err != nil {
		panic(err)
	}
	w := newMockWriter()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		r.ServeHTTP(w, req)
	}
}

func BenchmarkListRoutes(b *testing.B) {
	r := New()
	for _, resource := range []string{"builds", "issues", "labels", "pulls", "releases", "workflows"} {
		group := r.Group("/orgs/:org/repos/:repo/" + resource)
		group.GET("", handlerTest1)
		group.POST("", handlerTest1)
		group.GET("/:id", handlerTest1)
		group.PATCH("/:id", handlerTest1)
		group.DELETE("/:id", handlerTest1)
	}
	b.ReportAllocs()
	for b.Loop() {
		r.Routes()
	}
}
