package querybody

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseFormQueryAfterStandardParseForm(t *testing.T) {
	for _, method := range []string{http.MethodPost, "QUERY"} {
		t.Run(method, func(t *testing.T) {
			req := httptest.NewRequest(method, "/search?term=query", strings.NewReader("term=body&extra=1"))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

			require.NoError(t, req.ParseForm())
			require.NoError(t, ParseForm(req))

			assert.Equal(t, url.Values{"term": {"body"}, "extra": {"1"}}, req.PostForm)
			assert.Equal(t, []string{"body", "query"}, req.Form["term"])
			assert.Equal(t, "body", req.FormValue("term"))
			assert.Equal(t, "body", req.PostFormValue("term"))
		})
	}
}

func TestParseMultipartFormQueryAfterStandardParseForm(t *testing.T) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	require.NoError(t, mw.WriteField("term", "body"))
	require.NoError(t, mw.Close())

	req := httptest.NewRequest("QUERY", "/search?term=query", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())

	require.NoError(t, req.ParseForm())
	require.NoError(t, ParseMultipartForm(req, 1024))

	assert.Equal(t, []string{"body"}, req.PostForm["term"])
	assert.Equal(t, []string{"query", "body"}, req.Form["term"])
	assert.Equal(t, "query", req.FormValue("term"))

	// Subsequent calls must be no-ops like net/http.
	require.NoError(t, ParseMultipartForm(req, 1024))
	assert.Equal(t, []string{"query", "body"}, req.Form["term"])
}

func TestParseMultipartFormQueryReadsURLEncodedBodyAfterStandardParseForm(t *testing.T) {
	req := httptest.NewRequest("QUERY", "/search?term=query", strings.NewReader("term=body"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	require.NoError(t, req.ParseForm())
	err := ParseMultipartForm(req, 1024)
	require.ErrorIs(t, err, http.ErrNotMultipart)
	assert.Equal(t, "body", req.PostForm.Get("term"))
}
