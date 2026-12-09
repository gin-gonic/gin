package gin

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin/binding"
	"github.com/stretchr/testify/assert"
)

// The Accept header's q-values define the client's preference order
// (RFC 7231). NegotiateFormat must pick the offered format with the
// highest q-value, not the first one listed in the header.
func TestContextNegotiationFormatQValues(t *testing.T) {
	c, _ := CreateTestContext(httptest.NewRecorder())
	c.Request, _ = http.NewRequest(http.MethodPost, "/", nil)
	c.Request.Header.Add("Accept", "text/plain;q=0.1, application/json;q=0.9")

	assert.Equal(t, binding.MIMEJSON, c.NegotiateFormat(binding.MIMEPlain, binding.MIMEJSON))

	c, _ = CreateTestContext(httptest.NewRecorder())
	c.Request, _ = http.NewRequest(http.MethodPost, "/", nil)
	c.Request.Header.Add("Accept", "text/plain;q=0.1, application/json;q=0.9")

	assert.Equal(t, binding.MIMEJSON, c.NegotiateFormat(binding.MIMEJSON, binding.MIMEPlain))
}

// Header order must still decide between media ranges with equal
// (or missing) q-values.
func TestContextNegotiationFormatEqualQValues(t *testing.T) {
	c, _ := CreateTestContext(httptest.NewRecorder())
	c.Request, _ = http.NewRequest(http.MethodPost, "/", nil)
	c.Request.Header.Add("Accept", "text/plain;q=0.5, application/json;q=0.5")

	assert.Equal(t, binding.MIMEPlain, c.NegotiateFormat(binding.MIMEPlain, binding.MIMEJSON))

	c, _ = CreateTestContext(httptest.NewRecorder())
	c.Request, _ = http.NewRequest(http.MethodPost, "/", nil)
	c.Request.Header.Add("Accept", "application/json, text/plain")

	assert.Equal(t, binding.MIMEJSON, c.NegotiateFormat(binding.MIMEPlain, binding.MIMEJSON))
}

// A malformed q-value must not break negotiation; the entry keeps
// the default q=1.
func TestContextNegotiationFormatMalformedQValue(t *testing.T) {
	c, _ := CreateTestContext(httptest.NewRecorder())
	c.Request, _ = http.NewRequest(http.MethodPost, "/", nil)
	c.Request.Header.Add("Accept", "application/json;q=banana, text/plain;q=0.9")

	assert.Equal(t, binding.MIMEJSON, c.NegotiateFormat(binding.MIMEPlain, binding.MIMEJSON))
}
