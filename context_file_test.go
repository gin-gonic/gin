package gin

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestContextFileSimple tests the Context.File() method with a simple case
func TestContextFileSimple(t *testing.T) {
	// Test serving an existing file
	testFile := "testdata/test_file.txt"
	w := httptest.NewRecorder()
	c, _ := CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/test", nil)

	c.File(testFile)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "This is a test file")
	assert.Equal(t, "text/plain; charset=utf-8", w.Header().Get("Content-Type"))
}

// TestContextFileNotFound tests serving a non-existent file
func TestContextFileNotFound(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/test", nil)

	c.File("non_existent_file.txt")

	assert.Equal(t, http.StatusNotFound, w.Code)
}

// TestContextFileAttachmentError tests that an error response has no Content-Disposition header
func TestContextFileAttachmentError(t *testing.T) {
	tests := []struct {
		name       string
		filepath   string
		rangeValue string
		status     int
	}{
		{"missing file", "non_existent_file.txt", "", http.StatusNotFound},
		{
			"unsatisfiable range",
			"testdata/test_file.txt",
			"bytes=1000-",
			http.StatusRequestedRangeNotSatisfiable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodGet, "/test", nil)
			c.Request.Header.Set("Range", tt.rangeValue)

			c.FileAttachment(tt.filepath, "report.pdf")

			assert.Equal(t, tt.status, w.Code)
			assert.Empty(t, w.Header().Get("Content-Disposition"))
		})
	}
}
