package gin

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestContextPostFormDeleteMethod(t *testing.T) {
	req := httptest.NewRequest(http.MethodDelete, "/test", strings.NewReader("foo=bar&empty="))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	c, _ := CreateTestContext(httptest.NewRecorder())
	c.Request = req

	assert.Equal(t, "bar", c.PostForm("foo"))
	assert.Equal(t, "bar", c.DefaultPostForm("foo", "default"))
	assert.Equal(t, "default", c.DefaultPostForm("missing", "default"))

	val, ok := c.GetPostForm("empty")
	assert.True(t, ok)
	assert.Equal(t, "", val)
}
