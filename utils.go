// Copyright 2014 Manu Martinez-Almeida. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package gin

import (
	"encoding/xml"
	"math"
	"net/http"
	"os"
	"path"
	"reflect"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// BindKey indicates a default bind key.
const BindKey = "_gin-gonic/gin/bindkey"

// localhostIP indicates the default localhost IP address.
const localhostIP = "127.0.0.1"

// localhostIPv6 indicates the default localhost IPv6 address.
const localhostIPv6 = "::1"

// Bind is a helper function for given interface object and returns a Gin middleware.
// It panics if val is a pointer; pass the struct value directly (e.g., gin.Bind(Struct{}) not gin.Bind(&Struct{})).
func Bind(val any) HandlerFunc {
	value := reflect.ValueOf(val)
	if value.Kind() == reflect.Ptr {
		panic(`Bind struct can not be a pointer. Example:
	Use: gin.Bind(Struct{}) instead of gin.Bind(&Struct{})
`)
	}
	typ := value.Type()

	return func(c *Context) {
		obj := reflect.New(typ).Interface()
		if c.Bind(obj) == nil {
			c.Set(BindKey, obj)
		}
	}
}

// WrapF is a helper function for wrapping http.HandlerFunc and returns a Gin middleware.
func WrapF(f http.HandlerFunc) HandlerFunc {
	return func(c *Context) {
		f(c.Writer, c.Request)
	}
}

// WrapH is a helper function for wrapping http.Handler and returns a Gin middleware.
func WrapH(h http.Handler) HandlerFunc {
	return func(c *Context) {
		h.ServeHTTP(c.Writer, c.Request)
	}
}

// H is a shortcut for map[string]any
type H map[string]any

// MarshalXML allows type H to be used with xml.Marshal.
func (h H) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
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

func assert1(guard bool, text string) {
	if !guard {
		panic(text)
	}
}

func filterFlags(content string) string {
	for i, char := range content {
		if char == ' ' || char == ';' {
			return content[:i]
		}
	}
	return content
}

func chooseData(custom, wildcard any) any {
	if custom != nil {
		return custom
	}
	if wildcard != nil {
		return wildcard
	}
	panic("negotiation config is invalid")
}

// acceptSpec is one media range of an Accept header with its q-value.
type acceptSpec struct {
	value string
	q     float64
}

// parseAcceptSpecs returns every media range of an Accept header ordered by
// descending q-value (RFC 7231 section 5.3.1). Ranges marked q=0 are kept:
// a refusal has to survive as a range, so that the most specific range
// matching an offer decides whether it is acceptable, and a wildcard in the
// same header cannot re-admit a format the client refused by name.
func parseAcceptSpecs(acceptHeader string) []acceptSpec {
	parts := strings.Split(acceptHeader, ",")
	specs := make([]acceptSpec, 0, len(parts))
	for _, part := range parts {
		var params string
		if i := strings.IndexByte(part, ';'); i > 0 {
			params = part[i+1:]
			part = part[:i]
		}
		if part = strings.TrimSpace(part); part == "" {
			continue
		}
		// The q-value defaults to 1 when missing or malformed. Values
		// outside [0, 1] are malformed, and so are the non-finite ones
		// ParseFloat accepts (NaN, Inf): NaN in particular would make
		// the comparison below inconsistent.
		q := 1.0
		for p := range strings.SplitSeq(params, ";") {
			// Parameter names are case-insensitive, so "Q=0.5" is valid.
			name, value, ok := strings.Cut(p, "=")
			if !ok || !strings.EqualFold(strings.TrimSpace(name), "q") {
				continue
			}
			v, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err == nil && v >= 0 && v <= 1 {
				q = v
			}
		}
		specs = append(specs, acceptSpec{part, q})
	}
	// Higher q-values are preferred; the sort is stable so that media
	// ranges with equal q-values keep their order in the header.
	sort.SliceStable(specs, func(i, j int) bool { return specs[i].q > specs[j].q })
	return specs
}

// parseAccept returns the media ranges of an Accept header ordered by
// descending q-value (RFC 7231 section 5.3.1). Ranges marked q=0 are
// left out because they are not acceptable rather than least preferred,
// and refused reports whether the header refused at least one range,
// which tells an explicit refusal apart from a request without a header.
func parseAccept(acceptHeader string) (accepted []string, refused bool) {
	specs := parseAcceptSpecs(acceptHeader)
	accepted = make([]string, 0, len(specs))
	for _, s := range specs {
		if s.q == 0 {
			refused = true
			continue
		}
		accepted = append(accepted, s.value)
	}
	return accepted, refused
}

// matchSpecificity reports how specifically a media range matches an offer:
// 2 for the same media type, 1 for a type wildcard or a server-side wildcard
// offer, 0 for "*/*", and -1 when the range does not match at all.
func matchSpecificity(accept, offer string) int {
	if accept == "*/*" || accept == "*" {
		return 0
	}
	if i := strings.IndexByte(offer, '*'); i >= 0 {
		if i <= len(accept) && strings.EqualFold(accept[:i], offer[:i]) {
			return 1
		}
		return -1
	}
	if strings.HasSuffix(accept, "/*") {
		prefix := accept[:len(accept)-1]
		if len(offer) >= len(prefix) && strings.EqualFold(prefix, offer[:len(prefix)]) {
			return 1
		}
		return -1
	}
	if strings.EqualFold(accept, offer) {
		return 2
	}
	return -1
}

// negotiateAccept returns the offered format with the highest q-value, using
// the most specific range that matches it, as RFC 7231 section 5.3.1 asks.
// It returns "" when every offer is refused or unmatched.
func negotiateAccept(specs []acceptSpec, offered []string) string {
	best := ""
	bestQ := 0.0
	bestOrder := len(specs)
	for _, offer := range offered {
		q, order := 0.0, len(specs)
		specificity := -1
		for i, spec := range specs {
			if s := matchSpecificity(spec.value, offer); s > specificity {
				specificity, q, order = s, spec.q, i
			}
		}
		if specificity < 0 || q <= 0 {
			continue
		}
		if q > bestQ || (q == bestQ && order < bestOrder) {
			best, bestQ, bestOrder = offer, q, order
		}
	}
	return best
}

func lastChar(str string) uint8 {
	if str == "" {
		panic("The length of the string can't be 0")
	}
	return str[len(str)-1]
}

func nameOfFunction(f any) string {
	return runtime.FuncForPC(reflect.ValueOf(f).Pointer()).Name()
}

func joinPaths(absolutePath, relativePath string) string {
	if relativePath == "" {
		return absolutePath
	}

	finalPath := path.Join(absolutePath, relativePath)
	if lastChar(relativePath) == '/' && lastChar(finalPath) != '/' {
		return finalPath + "/"
	}
	return finalPath
}

func resolveAddress(addr []string) string {
	switch len(addr) {
	case 0:
		if port := os.Getenv("PORT"); port != "" {
			debugPrint("Environment variable PORT=\"%s\"", port)
			return ":" + port
		}
		debugPrint("Environment variable PORT is undefined. Using port :8080 by default")
		return ":8080"
	case 1:
		return addr[0]
	default:
		panic("too many parameters")
	}
}

// isASCII reports whether s contains only ASCII characters.
// See https://stackoverflow.com/questions/53069040/checking-a-string-contains-only-ascii-characters.
func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] > unicode.MaxASCII {
			return false
		}
	}
	return true
}

// safeInt8 converts int to int8 safely, capping at math.MaxInt8
func safeInt8(n int) int8 {
	if n > math.MaxInt8 {
		return math.MaxInt8
	}
	return int8(n)
}

// safeUint16 converts int to uint16 safely, capping at math.MaxUint16
func safeUint16(n int) uint16 {
	if n > math.MaxUint16 {
		return math.MaxUint16
	}
	return uint16(n)
}
