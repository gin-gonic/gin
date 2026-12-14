// Copyright 2014 Manu Martinez-Almeida. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package render

import (
	"encoding/xml"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	testdata "github.com/gin-gonic/gin/testdata/protoexample"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/v2/bson"
	"google.golang.org/protobuf/proto"
)

func TestRenderJSON(t *testing.T) {
	w := httptest.NewRecorder()
	data := map[string]any{
		"foo":  "bar",
		"html": "<b>",
	}

	(JSON{data}).WriteContentType(w)
	assert.Equal(t, "application/json; charset=utf-8", w.Header().Get("Content-Type"))

	err := (JSON{data}).Render(w)

	require.NoError(t, err)
	assert.JSONEq(t, "{\"foo\":\"bar\",\"html\":\"\\u003cb\\u003e\"}", w.Body.String())
	assert.Equal(t, "application/json; charset=utf-8", w.Header().Get("Content-Type"))
}

func TestRenderJSONError(t *testing.T) {
	w := httptest.NewRecorder()
	data := make(chan int)

	// json: unsupported type: chan int
	require.Error(t, (JSON{data}).Render(w))
}

func TestRenderIndentedJSON(t *testing.T) {
	w := httptest.NewRecorder()
	data := map[string]any{
		"foo": "bar",
		"bar": "foo",
	}

	err := (IndentedJSON{data}).Render(w)

	require.NoError(t, err)
	assert.JSONEq(t, "{\n    \"bar\": \"foo\",\n    \"foo\": \"bar\"\n}", w.Body.String())
	assert.Equal(t, "application/json; charset=utf-8", w.Header().Get("Content-Type"))
}

func TestRenderIndentedJSONPanics(t *testing.T) {
	w := httptest.NewRecorder()
	data := make(chan int)

	// json: unsupported type: chan int
	err := (IndentedJSON{data}).Render(w)
	require.Error(t, err)
}

func TestRenderSecureJSON(t *testing.T) {
	w1 := httptest.NewRecorder()
	data := map[string]any{
		"foo": "bar",
	}

	(SecureJSON{"while(1);", data}).WriteContentType(w1)
	assert.Equal(t, "application/json; charset=utf-8", w1.Header().Get("Content-Type"))

	err1 := (SecureJSON{"while(1);", data}).Render(w1)

	require.NoError(t, err1)
	assert.JSONEq(t, "{\"foo\":\"bar\"}", w1.Body.String())
	assert.Equal(t, "application/json; charset=utf-8", w1.Header().Get("Content-Type"))

	w2 := httptest.NewRecorder()
	datas := []map[string]any{{
		"foo": "bar",
	}, {
		"bar": "foo",
	}}

	err2 := (SecureJSON{"while(1);", datas}).Render(w2)
	require.NoError(t, err2)
	assert.Equal(t, "while(1);[{\"foo\":\"bar\"},{\"bar\":\"foo\"}]", w2.Body.String())
	assert.Equal(t, "application/json; charset=utf-8", w2.Header().Get("Content-Type"))
}

func TestRenderSecureJSONFail(t *testing.T) {
	w := httptest.NewRecorder()
	data := make(chan int)

	// json: unsupported type: chan int
	err := (SecureJSON{"while(1);", data}).Render(w)
	require.Error(t, err)
}

func TestRenderJsonpJSON(t *testing.T) {
	w1 := httptest.NewRecorder()
	data := map[string]any{
		"foo": "bar",
	}

	(JsonpJSON{"x", data}).WriteContentType(w1)
	assert.Equal(t, "application/javascript; charset=utf-8", w1.Header().Get("Content-Type"))

	err1 := (JsonpJSON{"x", data}).Render(w1)

	require.NoError(t, err1)
	assert.Equal(t, "x({\"foo\":\"bar\"});", w1.Body.String())
	assert.Equal(t, "application/javascript; charset=utf-8", w1.Header().Get("Content-Type"))

	w2 := httptest.NewRecorder()
	datas := []map[string]any{{
		"foo": "bar",
	}, {
		"bar": "foo",
	}}

	err2 := (JsonpJSON{"x", datas}).Render(w2)
	require.NoError(t, err2)
	assert.Equal(t, "x([{\"foo\":\"bar\"},{\"bar\":\"foo\"}]);", w2.Body.String())
	assert.Equal(t, "application/javascript; charset=utf-8", w2.Header().Get("Content-Type"))
}

type errorWriter struct {
	bufString    string
	ErrThreshold int // 1-based threshold. If 1, errors on the 1st Write call.
	writeCount   int
	*httptest.ResponseRecorder
}

var _ http.ResponseWriter = (*errorWriter)(nil)

func (w *errorWriter) Header() http.Header {
	if w.ResponseRecorder == nil {
		w.ResponseRecorder = httptest.NewRecorder()
	}
	return w.ResponseRecorder.Header()
}

func (w *errorWriter) WriteHeader(statusCode int) {
	if w.ResponseRecorder == nil {
		w.ResponseRecorder = httptest.NewRecorder()
	}
	w.ResponseRecorder.WriteHeader(statusCode)
}

func (w *errorWriter) Write(buf []byte) (int, error) {
	w.writeCount++
	if (w.bufString != "" && string(buf) == w.bufString) ||
		(w.ErrThreshold > 0 && w.writeCount >= w.ErrThreshold) {
		return 0, errors.New(`write error`)
	}
	if w.ResponseRecorder == nil {
		w.ResponseRecorder = httptest.NewRecorder()
	}
	return w.ResponseRecorder.Write(buf)
}

func (w *errorWriter) reset() {
	w.writeCount = 0
	w.ResponseRecorder = httptest.NewRecorder()
}

func TestRenderJsonpJSONError(t *testing.T) {
	ew := &errorWriter{
		ResponseRecorder: httptest.NewRecorder(),
	}

	jsonpJSON := JsonpJSON{
		Callback: "foo",
		Data: map[string]string{
			"foo": "bar",
		},
	}

	// error was returned while writing callback
	ew.reset()
	ew.ErrThreshold = 1
	err := jsonpJSON.Render(ew)
	require.Error(t, err)
	assert.Equal(t, "write error", err.Error())

	// error was returned while writing "("
	ew.reset()
	ew.ErrThreshold = 2
	err = jsonpJSON.Render(ew)
	require.Error(t, err)
	assert.Equal(t, "write error", err.Error())

	// error was returned while writing data
	ew.reset()
	ew.ErrThreshold = 3
	err = jsonpJSON.Render(ew)
	require.Error(t, err)
	assert.Equal(t, "write error", err.Error())

	// error was returned while writing ");"
	ew.reset()
	ew.ErrThreshold = 4
	err = jsonpJSON.Render(ew)
	require.Error(t, err)
	assert.Equal(t, "write error", err.Error())
}

func TestRenderJsonpJSONError2(t *testing.T) {
	w := httptest.NewRecorder()
	data := map[string]any{
		"foo": "bar",
	}
	(JsonpJSON{"", data}).WriteContentType(w)
	assert.Equal(t, "application/javascript; charset=utf-8", w.Header().Get("Content-Type"))

	e := (JsonpJSON{"", data}).Render(w)
	require.NoError(t, e)

	assert.JSONEq(t, "{\"foo\":\"bar\"}", w.Body.String())
	assert.Equal(t, "application/javascript; charset=utf-8", w.Header().Get("Content-Type"))
}

func TestRenderJsonpJSONFail(t *testing.T) {
	w := httptest.NewRecorder()
	data := make(chan int)

	// json: unsupported type: chan int
	err := (JsonpJSON{"x", data}).Render(w)
	require.Error(t, err)
}

func TestRenderAsciiJSON(t *testing.T) {
	w1 := httptest.NewRecorder()
	data1 := map[string]any{
		"lang": "GO语言",
		"tag":  "<br>",
	}

	err := (AsciiJSON{data1}).Render(w1)

	require.NoError(t, err)
	assert.JSONEq(
		t,
		"{\"lang\":\"GO\\u8bed\\u8a00\",\"tag\":\"\\u003cbr\\u003e\"}",
		w1.Body.String(),
	)
	assert.Equal(t, "application/json", w1.Header().Get("Content-Type"))

	w2 := httptest.NewRecorder()
	data2 := 3.1415926

	err = (AsciiJSON{data2}).Render(w2)
	require.NoError(t, err)
	assert.Equal(t, "3.1415926", w2.Body.String())
}

func TestRenderAsciiJSONFail(t *testing.T) {
	w := httptest.NewRecorder()
	data := make(chan int)

	// json: unsupported type: chan int
	require.Error(t, (AsciiJSON{data}).Render(w))
}

func TestRenderPureJSON(t *testing.T) {
	w := httptest.NewRecorder()
	data := map[string]any{
		"foo":  "bar",
		"html": "<b>",
	}
	err := (PureJSON{data}).Render(w)
	require.NoError(t, err)
	assert.JSONEq(t, "{\"foo\":\"bar\",\"html\":\"<b>\"}\n", w.Body.String())
	assert.Equal(t, "application/json; charset=utf-8", w.Header().Get("Content-Type"))
}

type xmlmap map[string]any

// MarshalXML allows xmlmap to be used with xml.Marshal.
func (h xmlmap) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	start.Name = xml.Name{
		Space: "",
		Local: "map",
	}
	if err := e.EncodeToken(start); err != nil {
		return err
	}
	for key, value := range h {
		elem := xml.StartElement{
			Name: xml.Name{Space: "", Local: key},
			Attr: []xml.Attr{},
		}
		if err := e.EncodeElement(value, elem); err != nil {
			return err
		}
	}

	return e.EncodeToken(xml.EndElement{Name: start.Name})
}

func TestRenderYAML(t *testing.T) {
	w := httptest.NewRecorder()
	data := `
a : Easy!
b:
	c: 2
	d: [3, 4]
	`
	(YAML{data}).WriteContentType(w)
	assert.Equal(t, "application/yaml; charset=utf-8", w.Header().Get("Content-Type"))

	err := (YAML{data}).Render(w)
	require.NoError(t, err)

	// With github.com/goccy/go-yaml, the output format is different from gopkg.in/yaml.v3
	// We're checking that the output contains the expected data, not the exact formatting
	output := w.Body.String()
	assert.Contains(t, output, "a : Easy!")
	assert.Contains(t, output, "b:")
	assert.Contains(t, output, "c: 2")
	assert.Contains(t, output, "d: [3, 4]")
	assert.Equal(t, "application/yaml; charset=utf-8", w.Header().Get("Content-Type"))
}

type fail struct{}

// MarshalYAML returns an error for YAML rendering failure tests.
func (ft *fail) MarshalYAML() (any, error) {
	return nil, errors.New("fail")
}

func TestRenderYAMLFail(t *testing.T) {
	w := httptest.NewRecorder()
	err := (YAML{&fail{}}).Render(w)
	require.Error(t, err)
}

func TestRenderTOML(t *testing.T) {
	w := httptest.NewRecorder()
	data := map[string]any{
		"foo":  "bar",
		"html": "<b>",
	}
	(TOML{data}).WriteContentType(w)
	assert.Equal(t, "application/toml; charset=utf-8", w.Header().Get("Content-Type"))

	err := (TOML{data}).Render(w)
	require.NoError(t, err)
	assert.Equal(t, "foo = 'bar'\nhtml = '<b>'\n", w.Body.String())
	assert.Equal(t, "application/toml; charset=utf-8", w.Header().Get("Content-Type"))
}

func TestRenderTOMLFail(t *testing.T) {
	w := httptest.NewRecorder()
	err := (TOML{net.IPv4bcast}).Render(w)
	require.Error(t, err)
}

// test Protobuf rendering
func TestRenderProtoBuf(t *testing.T) {
	w := httptest.NewRecorder()
	reps := []int64{int64(1), int64(2)}
	label := "test"
	data := &testdata.Test{
		Label: &label,
		Reps:  reps,
	}

	(ProtoBuf{data}).WriteContentType(w)
	protoData, err := proto.Marshal(data)
	require.NoError(t, err)
	assert.Equal(t, "application/x-protobuf", w.Header().Get("Content-Type"))

	err = (ProtoBuf{data}).Render(w)

	require.NoError(t, err)
	assert.Equal(t, string(protoData), w.Body.String())
	assert.Equal(t, "application/x-protobuf", w.Header().Get("Content-Type"))
}

func TestRenderProtoBufFail(t *testing.T) {
	w := httptest.NewRecorder()
	data := &testdata.Test{}
	err := (ProtoBuf{data}).Render(w)
	require.Error(t, err)
}

func TestRenderBSON(t *testing.T) {
	w := httptest.NewRecorder()
	reps := []int64{int64(1), int64(2)}
	type mystruct struct {
		Label string
		Reps  []int64
	}

	data := &mystruct{
		Label: "test",
		Reps:  reps,
	}

	(BSON{data}).WriteContentType(w)
	bsonData, err := bson.Marshal(data)
	require.NoError(t, err)
	assert.Equal(t, "application/bson", w.Header().Get("Content-Type"))

	err = (BSON{data}).Render(w)

	require.NoError(t, err)
	assert.Equal(t, bsonData, w.Body.Bytes())
	assert.Equal(t, "application/bson", w.Header().Get("Content-Type"))
}

func TestRenderBSONError(t *testing.T) {
	w := httptest.NewRecorder()
	data := make(chan int)

	err := (BSON{data}).Render(w)
	require.Error(t, err)
}

func TestRenderBSONWriteError(t *testing.T) {
	type testStruct struct {
		Value string
	}
	data := &testStruct{Value: "test"}

	ew := &errorWriter{
		ErrThreshold:     1,
		ResponseRecorder: httptest.NewRecorder(),
	}

	err := (BSON{data}).Render(ew)
	require.Error(t, err)
	assert.Equal(t, "write error", err.Error())
}

func TestRenderXML(t *testing.T) {
	w := httptest.NewRecorder()
	data := xmlmap{
		"foo": "bar",
	}

	(XML{data}).WriteContentType(w)
	assert.Equal(t, "application/xml; charset=utf-8", w.Header().Get("Content-Type"))

	err := (XML{data}).Render(w)

	require.NoError(t, err)
	assert.Equal(t, "<map><foo>bar</foo></map>", w.Body.String())
	assert.Equal(t, "application/xml; charset=utf-8", w.Header().Get("Content-Type"))
}

func TestRenderXMLError(t *testing.T) {
	w := httptest.NewRecorder()
	data := make(chan int)

	err := (XML{data}).Render(w)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "xml: unsupported type: chan int")
}

func TestRenderPDF(t *testing.T) {
	w := httptest.NewRecorder()
	data := []byte("%Test pdf content")

	pdf := PDF{data}

	pdf.WriteContentType(w)
	assert.Equal(t, "application/pdf", w.Header().Get("Content-Type"))

	err := pdf.Render(w)
	require.NoError(t, err)

	assert.Equal(t, data, w.Body.Bytes())
	assert.Equal(t, "application/pdf", w.Header().Get("Content-Type"))
}

func TestRenderRedirect(t *testing.T) {
	req, err := http.NewRequest(http.MethodGet, "/test-redirect", nil)
	require.NoError(t, err)

	data1 := Redirect{
		Code:     http.StatusMovedPermanently,
		Request:  req,
		Location: "/new/location",
	}

	w := httptest.NewRecorder()
	err = data1.Render(w)
	require.NoError(t, err)

	data2 := Redirect{
		Code:     http.StatusOK,
		Request:  req,
		Location: "/new/location",
	}

	w = httptest.NewRecorder()
	assert.PanicsWithValue(t, "Cannot redirect with status code 200", func() {
		err := data2.Render(w)
		require.NoError(t, err)
	})

	data3 := Redirect{
		Code:     http.StatusCreated,
		Request:  req,
		Location: "/new/location",
	}

	w = httptest.NewRecorder()
	err = data3.Render(w)
	require.NoError(t, err)

	// only improve coverage
	data2.WriteContentType(w)
}

func TestRenderData(t *testing.T) {
	w := httptest.NewRecorder()
	data := []byte("#!PNG some raw data")

	err := (Data{
		ContentType: "image/png",
		Data:        data,
	}).Render(w)

	require.NoError(t, err)
	assert.Equal(t, "#!PNG some raw data", w.Body.String())
	assert.Equal(t, "image/png", w.Header().Get("Content-Type"))
	assert.Equal(t, "19", w.Header().Get("Content-Length"))
}

func TestRenderDataContentLength(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		size, err := strconv.Atoi(r.URL.Query().Get("size"))
		assert.NoError(t, err)

		data := Data{
			ContentType: "application/octet-stream",
			Data:        make([]byte, size),
		}
		assert.NoError(t, data.Render(w))
	}))
	t.Cleanup(srv.Close)

	for _, size := range []int{0, 1, 100, 100_000} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			resp, err := http.Get(srv.URL + "?size=" + strconv.Itoa(size))
			require.NoError(t, err)
			defer resp.Body.Close()

			assert.Equal(t, "application/octet-stream", resp.Header.Get("Content-Type"))
			assert.Equal(t, strconv.Itoa(size), resp.Header.Get("Content-Length"))

			actual, err := io.Copy(io.Discard, resp.Body)
			require.NoError(t, err)
			assert.EqualValues(t, size, actual)
		})
	}
}

func TestRenderDataError(t *testing.T) {
	ew := &errorWriter{
		ErrThreshold:     1,
		ResponseRecorder: httptest.NewRecorder(),
	}
	data := []byte("#!PNG some raw data")

	err := (Data{
		ContentType: "image/png",
		Data:        data,
	}).Render(ew)

	require.Error(t, err)
	assert.Equal(t, "write error", err.Error())
}

func TestRenderString(t *testing.T) {
	w := httptest.NewRecorder()

	(String{
		Format: "hello %s %d",
		Data:   []any{},
	}).WriteContentType(w)
	assert.Equal(t, "text/plain; charset=utf-8", w.Header().Get("Content-Type"))

	err := (String{
		Format: "hola %s %d",
		Data:   []any{"manu", 2},
	}).Render(w)

	require.NoError(t, err)
	assert.Equal(t, "hola manu 2", w.Body.String())
	assert.Equal(t, "text/plain; charset=utf-8", w.Header().Get("Content-Type"))
}

func TestRenderStringLenZero(t *testing.T) {
	w := httptest.NewRecorder()

	err := (String{
		Format: "hola %s %d",
		Data:   []any{},
	}).Render(w)

	require.NoError(t, err)
	assert.Equal(t, "hola %s %d", w.Body.String())
	assert.Equal(t, "text/plain; charset=utf-8", w.Header().Get("Content-Type"))
}

func TestRenderHTMLTemplate(t *testing.T) {
	w := httptest.NewRecorder()
	templ := template.Must(template.New("t").Parse(`Hello {{.name}}`))

	htmlRender := HTMLProduction{Template: templ}
	instance := htmlRender.Instance("t", map[string]any{
		"name": "alexandernyquist",
	})

	err := instance.Render(w)

	require.NoError(t, err)
	assert.Equal(t, "Hello alexandernyquist", w.Body.String())
	assert.Equal(t, "text/html; charset=utf-8", w.Header().Get("Content-Type"))
}

func TestRenderHTMLWithoutTemplate(t *testing.T) {
	w := httptest.NewRecorder()

	err := (HTML{}).Render(w)

	require.EqualError(t, err, "html renderer is not configured")
	assert.Empty(t, w.Body.String())
	assert.Equal(t, "text/html; charset=utf-8", w.Header().Get("Content-Type"))
}

func TestRenderHTMLTemplateEmptyName(t *testing.T) {
	w := httptest.NewRecorder()
	templ := template.Must(template.New("").Parse(`Hello {{.name}}`))

	htmlRender := HTMLProduction{Template: templ}
	instance := htmlRender.Instance("", map[string]any{
		"name": "alexandernyquist",
	})

	err := instance.Render(w)

	require.NoError(t, err)
	assert.Equal(t, "Hello alexandernyquist", w.Body.String())
	assert.Equal(t, "text/html; charset=utf-8", w.Header().Get("Content-Type"))
}

func TestRenderHTMLDebugFiles(t *testing.T) {
	w := httptest.NewRecorder()
	htmlRender := HTMLDebug{
		Files:      []string{"../testdata/template/hello.tmpl"},
		Glob:       "",
		FileSystem: nil,
		Patterns:   nil,
		Delims:     Delims{Left: "{[{", Right: "}]}"},
		FuncMap:    nil,
	}
	instance := htmlRender.Instance("hello.tmpl", map[string]any{
		"name": "thinkerou",
	})

	err := instance.Render(w)

	require.NoError(t, err)
	assert.Equal(t, "<h1>Hello thinkerou</h1>", w.Body.String())
	assert.Equal(t, "text/html; charset=utf-8", w.Header().Get("Content-Type"))
}

func TestRenderHTMLDebugGlob(t *testing.T) {
	w := httptest.NewRecorder()
	htmlRender := HTMLDebug{
		Files:      nil,
		Glob:       "../testdata/template/hello*",
		FileSystem: nil,
		Patterns:   nil,
		Delims:     Delims{Left: "{[{", Right: "}]}"},
		FuncMap:    nil,
	}
	instance := htmlRender.Instance("hello.tmpl", map[string]any{
		"name": "thinkerou",
	})

	err := instance.Render(w)

	require.NoError(t, err)
	assert.Equal(t, "<h1>Hello thinkerou</h1>", w.Body.String())
	assert.Equal(t, "text/html; charset=utf-8", w.Header().Get("Content-Type"))
}

func TestRenderHTMLDebugFS(t *testing.T) {
	w := httptest.NewRecorder()
	htmlRender := HTMLDebug{
		Files:      nil,
		Glob:       "",
		FileSystem: http.Dir("../testdata/template"),
		Patterns:   []string{"hello.tmpl"},
		Delims:     Delims{Left: "{[{", Right: "}]}"},
		FuncMap:    nil,
	}
	instance := htmlRender.Instance("hello.tmpl", map[string]any{
		"name": "thinkerou",
	})

	err := instance.Render(w)

	require.NoError(t, err)
	assert.Equal(t, "<h1>Hello thinkerou</h1>", w.Body.String())
	assert.Equal(t, "text/html; charset=utf-8", w.Header().Get("Content-Type"))
}

func TestRenderHTMLDebugPanics(t *testing.T) {
	htmlRender := HTMLDebug{
		Files:      nil,
		Glob:       "",
		FileSystem: nil,
		Patterns:   nil,
		Delims:     Delims{"{{", "}}"},
		FuncMap:    nil,
	}
	assert.Panics(t, func() { htmlRender.Instance("", nil) })
}

func TestRenderHTMLTemplateError(t *testing.T) {
	w := httptest.NewRecorder()
	templ := template.Must(
		template.New("t").Parse(`Hello {{if .name}}{{.name.DoesNotExist}}{{end}}`),
	)

	htmlRender := HTMLProduction{Template: templ}
	instance := htmlRender.Instance("t", map[string]any{
		"name": "alexandernyquist",
	})

	err := instance.Render(w)
	require.Error(t, err)
}

func TestRenderHTMLTemplateExecuteError(t *testing.T) {
	w := httptest.NewRecorder()
	templ := template.Must(template.New("t").Parse(`Hello {{.name.invalid}}`))

	htmlRender := HTMLProduction{Template: templ}
	instance := htmlRender.Instance("t", map[string]any{
		"name": "alexandernyquist",
	})

	err := instance.Render(w)
	require.Error(t, err)
}

func TestRenderReader(t *testing.T) {
	w := httptest.NewRecorder()

	body := "#!PNG some raw data"
	headers := make(map[string]string)
	headers["Content-Disposition"] = `attachment; filename="filename.png"`
	headers["x-request-id"] = "requestId"

	err := (Reader{
		ContentLength: int64(len(body)),
		ContentType:   "image/png",
		Reader:        strings.NewReader(body),
		Headers:       headers,
	}).Render(w)

	require.NoError(t, err)
	assert.Equal(t, body, w.Body.String())
	assert.Equal(t, "image/png", w.Header().Get("Content-Type"))
	assert.Equal(t, strconv.Itoa(len(body)), w.Header().Get("Content-Length"))
	assert.Equal(t, headers["Content-Disposition"], w.Header().Get("Content-Disposition"))
	assert.Equal(t, headers["x-request-id"], w.Header().Get("x-request-id"))
}

func TestRenderReaderNoContentLength(t *testing.T) {
	w := httptest.NewRecorder()

	body := "#!PNG some raw data"
	headers := make(map[string]string)
	headers["Content-Disposition"] = `attachment; filename="filename.png"`
	headers["x-request-id"] = "requestId"

	err := (Reader{
		ContentLength: -1,
		ContentType:   "image/png",
		Reader:        strings.NewReader(body),
		Headers:       headers,
	}).Render(w)

	require.NoError(t, err)
	assert.Equal(t, body, w.Body.String())
	assert.Equal(t, "image/png", w.Header().Get("Content-Type"))
	assert.NotContains(t, "Content-Length", w.Header())
	assert.Equal(t, headers["Content-Disposition"], w.Header().Get("Content-Disposition"))
	assert.Equal(t, headers["x-request-id"], w.Header().Get("x-request-id"))
}

func TestRenderWriteError(t *testing.T) {
	data := []any{"value1", "value2"}
	prefix := "my-prefix:"
	r := SecureJSON{Data: data, Prefix: prefix}
	ew := &errorWriter{
		ErrThreshold:     1,
		ResponseRecorder: httptest.NewRecorder(),
	}
	err := r.Render(ew)
	require.Error(t, err)
	assert.Equal(t, "write error", err.Error())
}

func TestRendererContentTypeResponseIsolation(t *testing.T) {
	tests := []struct {
		name        string
		renderer    Render
		contentType string
	}{
		{"JSON", JSON{}, "application/json; charset=utf-8"},
		{"IndentedJSON", IndentedJSON{}, "application/json; charset=utf-8"},
		{"SecureJSON", SecureJSON{}, "application/json; charset=utf-8"},
		{"PureJSON", PureJSON{}, "application/json; charset=utf-8"},
		{"JSONP", JsonpJSON{}, "application/javascript; charset=utf-8"},
		{"AsciiJSON", AsciiJSON{}, "application/json"},
		{"XML", XML{}, "application/xml; charset=utf-8"},
		{"YAML", YAML{}, "application/yaml; charset=utf-8"},
		{"TOML", TOML{}, "application/toml; charset=utf-8"},
		{"ProtoBuf", ProtoBuf{}, "application/x-protobuf"},
		{"BSON", BSON{}, "application/bson"},
		{"HTML", HTML{}, "text/html; charset=utf-8"},
		{"String", String{}, "text/plain; charset=utf-8"},
		{"PDF", PDF{}, "application/pdf"},
		{"Data", Data{ContentType: "application/custom"}, "application/custom"},
		{"Reader", Reader{ContentType: "application/custom"}, "application/custom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			first := httptest.NewRecorder()
			second := httptest.NewRecorder()
			tt.renderer.WriteContentType(first)
			tt.renderer.WriteContentType(second)
			require.Equal(t, tt.contentType, first.Header().Get("Content-Type"))
			original := first.Header()["Content-Type"]
			t.Cleanup(func() { original[0] = tt.contentType })
			original[0] = "application/first-response"
			require.Equal(t, tt.contentType, second.Header().Get("Content-Type"))
			second.Header()["Content-Type"][0] = "application/second-response"
			require.Equal(t, "application/first-response", first.Header().Get("Content-Type"))
			fresh := httptest.NewRecorder()
			tt.renderer.WriteContentType(fresh)
			require.Equal(t, tt.contentType, fresh.Header().Get("Content-Type"))
		})
	}
}

func TestWriteContentTypeInputIsolation(t *testing.T) {
	source := []string{"application/custom", "application/fallback"}
	first := httptest.NewRecorder()
	second := httptest.NewRecorder()
	writeContentType(first, source)
	writeContentType(second, source)
	source[0] = "application/source-change"
	require.Equal(t, []string{"application/custom", "application/fallback"}, first.Header()["Content-Type"])
	require.Equal(t, []string{"application/custom", "application/fallback"}, second.Header()["Content-Type"])
	first.Header()["Content-Type"][1] = "application/response-change"
	require.Equal(t, "application/fallback", source[1])
	require.Equal(t, "application/fallback", second.Header()["Content-Type"][1])
	require.Equal(t, "application/source-change", source[0])
}

func TestWriteContentTypeExistingValues(t *testing.T) {
	tests := []struct {
		name     string
		initial  []string
		expected []string
	}{
		{"nil", nil, []string{"application/default", "application/fallback"}},
		{"empty", []string{}, []string{"application/default", "application/fallback"}},
		{"explicit", []string{"application/explicit"}, []string{"application/explicit"}},
		{"multiple", []string{"application/explicit", "application/other"}, []string{"application/explicit", "application/other"}},
		{"empty value", []string{""}, []string{""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			w.Header()["Content-Type"] = tt.initial
			source := []string{"application/default", "application/fallback"}
			writeContentType(w, source)
			require.Equal(t, tt.expected, w.Header()["Content-Type"])
			require.Equal(t, []string{"application/default", "application/fallback"}, source)
		})
	}
}

func TestRendererContentTypeConcurrentResponses(t *testing.T) {
	const workers = 8
	errors := make(chan string, workers)
	var wg sync.WaitGroup
	for worker := range workers {
		wg.Go(func() {
			for range 32 {
				w := httptest.NewRecorder()
				JSON{}.WriteContentType(w)
				if got := w.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
					errors <- fmt.Sprintf("worker %d inherited %q", worker, got)
					return
				}
				w.Header()["Content-Type"][0] = fmt.Sprintf("application/worker-%d", worker)
				w.WriteHeader(http.StatusOK)
				if got := w.Result().Header.Get("Content-Type"); got != fmt.Sprintf("application/worker-%d", worker) {
					errors <- fmt.Sprintf("worker %d response was changed to %q", worker, got)
					return
				}
			}
		})
	}
	wg.Wait()
	close(errors)
	for err := range errors {
		t.Error(err)
	}
	fresh := httptest.NewRecorder()
	JSON{}.WriteContentType(fresh)
	require.Equal(t, "application/json; charset=utf-8", fresh.Header().Get("Content-Type"))
}
