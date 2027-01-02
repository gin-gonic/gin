// Copyright 2014 Manu Martinez-Almeida. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package gin

import (
	"io"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/mattn/go-isatty"
)

type consoleColorModeValue int

const (
	autoColor consoleColorModeValue = iota
	disableColor
	forceColor
)

const (
	green   = "\033[97;42m"
	white   = "\033[90;47m"
	yellow  = "\033[90;43m"
	red     = "\033[97;41m"
	blue    = "\033[97;44m"
	magenta = "\033[97;45m"
	cyan    = "\033[97;46m"
	reset   = "\033[0m"
)

var consoleColorMode = autoColor

// LoggerConfig defines the config for Logger middleware.
type LoggerConfig struct {
	// Optional. Default value is gin.defaultLogFormatter
	Formatter LogFormatter

	// Output is a writer where logs are written.
	// Optional. Default value is gin.DefaultWriter.
	Output io.Writer

	// SkipPaths is a URL path array which logs are not written.
	// Optional.
	SkipPaths []string

	// SkipQueryString indicates that query strings should not be written
	// for cases such as when API keys are passed via query strings.
	// Optional. Default value is false.
	SkipQueryString bool

	// Skip is a Skipper that indicates which logs should not be written.
	// Optional.
	Skip Skipper
}

// Skipper is a function to skip logs based on provided Context
type Skipper func(c *Context) bool

// LogFormatter gives the signature of the formatter function passed to LoggerWithFormatter
type LogFormatter func(params LogFormatterParams) string

// LogFormatterParams is the structure any formatter will be handed when time to log comes
type LogFormatterParams struct {
	Request *http.Request

	// TimeStamp shows the time after the server returns a response.
	TimeStamp time.Time
	// StatusCode is HTTP response code.
	StatusCode int
	// Latency is how much time the server cost to process a certain request.
	Latency time.Duration
	// ClientIP equals Context's ClientIP method.
	ClientIP string
	// Method is the HTTP method given to the request.
	Method string
	// Path is a path the client requests.
	Path string
	// ErrorMessage is set if error has occurred in processing the request.
	ErrorMessage string
	// isTerm shows whether gin's output descriptor refers to a terminal.
	isTerm bool
	// BodySize is the size of the Response Body
	BodySize int
	// Keys are the keys set on the request's context.
	Keys map[any]any
}

// StatusCodeColor is the ANSI color for appropriately logging http status code to a terminal.
func (p *LogFormatterParams) StatusCodeColor() string {
	code := p.StatusCode

	switch {
	case code >= http.StatusContinue && code < http.StatusOK:
		return white
	case code >= http.StatusOK && code < http.StatusMultipleChoices:
		return green
	case code >= http.StatusMultipleChoices && code < http.StatusBadRequest:
		return white
	case code >= http.StatusBadRequest && code < http.StatusInternalServerError:
		return yellow
	default:
		return red
	}
}

// LatencyColor is the ANSI color for latency
func (p *LogFormatterParams) LatencyColor() string {
	latency := p.Latency
	switch {
	case latency < time.Millisecond*100:
		return white
	case latency < time.Millisecond*200:
		return green
	case latency < time.Millisecond*300:
		return cyan
	case latency < time.Millisecond*500:
		return blue
	case latency < time.Second:
		return yellow
	case latency < time.Second*2:
		return magenta
	default:
		return red
	}
}

// MethodColor is the ANSI color for appropriately logging http method to a terminal.
func (p *LogFormatterParams) MethodColor() string {
	method := p.Method

	switch method {
	case http.MethodGet:
		return blue
	case http.MethodPost:
		return cyan
	case http.MethodPut:
		return yellow
	case http.MethodDelete:
		return red
	case http.MethodPatch:
		return green
	case http.MethodHead:
		return magenta
	case http.MethodOptions:
		return white
	default:
		return reset
	}
}

// ResetColor resets all escape attributes.
func (p *LogFormatterParams) ResetColor() string {
	return reset
}

// IsOutputColor indicates whether can colors be outputted to the log.
func (p *LogFormatterParams) IsOutputColor() bool {
	return consoleColorMode == forceColor || (consoleColorMode == autoColor && p.isTerm)
}

var logBufPool = sync.Pool{
	New: func() any {
		buf := make([]byte, 0, 256)
		return &buf
	},
}

// appendLogTimestamp appends t formatted as "2006/01/02 - 15:04:05" without
// parsing a layout string.
func appendLogTimestamp(buf []byte, t time.Time) []byte {
	year, month, day := t.Date()
	hour, minute, sec := t.Clock()
	var tmp [21]byte
	// Year (4 digits)
	if year < 0 || year > 9999 {
		return t.AppendFormat(buf, "2006/01/02 - 15:04:05")
	}
	y := year
	tmp[0] = byte('0' + (y/1000)%10)
	tmp[1] = byte('0' + (y/100)%10)
	tmp[2] = byte('0' + (y/10)%10)
	tmp[3] = byte('0' + y%10)
	tmp[4] = '/'
	tmp[5] = byte('0' + int(month)/10)
	tmp[6] = byte('0' + int(month)%10)
	tmp[7] = '/'
	tmp[8] = byte('0' + day/10)
	tmp[9] = byte('0' + day%10)
	tmp[10] = ' '
	tmp[11] = '-'
	tmp[12] = ' '
	tmp[13] = byte('0' + hour/10)
	tmp[14] = byte('0' + hour%10)
	tmp[15] = ':'
	tmp[16] = byte('0' + minute/10)
	tmp[17] = byte('0' + minute%10)
	tmp[18] = ':'
	tmp[19] = byte('0' + sec/10)
	tmp[20] = byte('0' + sec%10)
	return append(buf, tmp[:]...)
}

// appendDefaultLog formats param into buf matching defaultLogFormatter.
func appendDefaultLog(buf []byte, param LogFormatterParams) []byte {
	var statusColor, methodColor, resetColor, latencyColor string
	if param.IsOutputColor() {
		statusColor = param.StatusCodeColor()
		methodColor = param.MethodColor()
		resetColor = param.ResetColor()
		latencyColor = param.LatencyColor()
	}

	switch {
	case param.Latency > time.Minute:
		param.Latency = param.Latency.Truncate(time.Second * 10)
	case param.Latency > time.Second:
		param.Latency = param.Latency.Truncate(time.Millisecond * 10)
	case param.Latency > time.Millisecond:
		param.Latency = param.Latency.Truncate(time.Microsecond * 10)
	}

	// Built by hand instead of fmt.Sprintf to cut per-request allocations;
	// the output matches "[GIN] %v |%s %3d %s|%s %8v %s| %15s |%s %-7s %s %#v\n%s".
	buf = append(buf, "[GIN] "...)
	buf = appendLogTimestamp(buf, param.TimeStamp)
	buf = append(buf, " |"...)
	buf = append(buf, statusColor...)
	buf = append(buf, ' ')
	var num [20]byte
	status := strconv.AppendInt(num[:0], int64(param.StatusCode), 10)
	for i := len(status); i < 3; i++ {
		buf = append(buf, ' ')
	}
	buf = append(buf, status...)
	buf = append(buf, ' ')
	buf = append(buf, resetColor...)
	buf = append(buf, '|')
	buf = append(buf, latencyColor...)
	buf = append(buf, ' ')
	buf = appendPadded(buf, param.Latency.String(), 8, false)
	buf = append(buf, ' ')
	buf = append(buf, resetColor...)
	buf = append(buf, "| "...)
	buf = appendPadded(buf, param.ClientIP, 15, false)
	buf = append(buf, " |"...)
	buf = append(buf, methodColor...)
	buf = append(buf, ' ')
	buf = appendPadded(buf, param.Method, 7, true)
	buf = append(buf, ' ')
	buf = append(buf, resetColor...)
	buf = append(buf, ' ')
	buf = strconv.AppendQuote(buf, param.Path)
	buf = append(buf, '\n')
	buf = append(buf, param.ErrorMessage...)
	return buf
}

// defaultLogFormatter is the default log format function Logger middleware uses.
var defaultLogFormatter = func(param LogFormatterParams) string {
	buf := make([]byte, 0, 256)
	return string(appendDefaultLog(buf, param))
}

// appendPadded appends s padded with spaces to width runes, like fmt's %*s / %-*s.
func appendPadded(buf []byte, s string, width int, left bool) []byte {
	pad := width - utf8.RuneCountInString(s)
	if left {
		buf = append(buf, s...)
	}
	for ; pad > 0; pad-- {
		buf = append(buf, ' ')
	}
	if !left {
		buf = append(buf, s...)
	}
	return buf
}

// DisableConsoleColor disables color output in the console.
func DisableConsoleColor() {
	consoleColorMode = disableColor
}

// ForceConsoleColor force color output in the console.
func ForceConsoleColor() {
	consoleColorMode = forceColor
}

// ErrorLogger returns a HandlerFunc for any error type.
func ErrorLogger() HandlerFunc {
	return ErrorLoggerT(ErrorTypeAny)
}

// ErrorLoggerT returns a HandlerFunc for a given error type.
func ErrorLoggerT(typ ErrorType) HandlerFunc {
	return func(c *Context) {
		c.Next()
		errors := c.Errors.ByType(typ)
		if len(errors) > 0 {
			c.JSON(-1, errors)
		}
	}
}

// Logger instances a Logger middleware that will write the logs to gin.DefaultWriter.
// By default, gin.DefaultWriter = os.Stdout.
func Logger() HandlerFunc {
	return LoggerWithConfig(LoggerConfig{})
}

// LoggerWithFormatter instance a Logger middleware with the specified log format function.
func LoggerWithFormatter(f LogFormatter) HandlerFunc {
	return LoggerWithConfig(LoggerConfig{
		Formatter: f,
	})
}

// LoggerWithWriter instance a Logger middleware with the specified writer buffer.
// Example: os.Stdout, a file opened in write mode, a socket...
func LoggerWithWriter(out io.Writer, notlogged ...string) HandlerFunc {
	return LoggerWithConfig(LoggerConfig{
		Output:    out,
		SkipPaths: notlogged,
	})
}

// LoggerWithConfig instance a Logger middleware with config.
func LoggerWithConfig(conf LoggerConfig) HandlerFunc {
	formatter := conf.Formatter
	useDefaultFormatter := formatter == nil
	if useDefaultFormatter {
		formatter = defaultLogFormatter
	}

	out := conf.Output
	if out == nil {
		out = DefaultWriter
	}

	notlogged := conf.SkipPaths

	isTerm := true

	if w, ok := out.(*os.File); !ok || os.Getenv("TERM") == "dumb" ||
		(!isatty.IsTerminal(w.Fd()) && !isatty.IsCygwinTerminal(w.Fd())) {
		isTerm = false
	}

	var skip map[string]struct{}

	if length := len(notlogged); length > 0 {
		skip = make(map[string]struct{}, length)

		for _, path := range notlogged {
			skip[path] = struct{}{}
		}
	}

	return func(c *Context) {
		// Start timer
		start := time.Now()
		path := c.Request.URL.Path
		raw := c.Request.URL.RawQuery

		// Process request
		c.Next()

		// Log only when it is not being skipped
		if _, ok := skip[path]; ok || (conf.Skip != nil && conf.Skip(c)) {
			return
		}

		param := LogFormatterParams{
			Request: c.Request,
			isTerm:  isTerm,
			Keys:    c.Keys,
		}

		// Stop timer
		param.TimeStamp = time.Now()
		param.Latency = param.TimeStamp.Sub(start)

		param.ClientIP = c.ClientIP()
		param.Method = c.Request.Method
		param.StatusCode = c.Writer.Status()
		param.ErrorMessage = c.Errors.ByType(ErrorTypePrivate).String()

		param.BodySize = c.Writer.Size()
		// The engine may still be waiting to write the headers after middleware returns.
		if param.BodySize == noWritten {
			param.BodySize = 0
		}

		if raw != "" && !conf.SkipQueryString {
			path = path + "?" + raw
		}

		param.Path = path

		if useDefaultFormatter {
			bufPtr := logBufPool.Get().(*[]byte)
			*bufPtr = appendDefaultLog((*bufPtr)[:0], param)
			_, _ = out.Write(*bufPtr)
			logBufPool.Put(bufPtr)
		} else {
			_, _ = io.WriteString(out, formatter(param))
		}
	}
}
