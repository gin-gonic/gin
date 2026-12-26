package gin_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/gin-gonic/gin"
)

func ExampleCreateTestContext_redirect() {
	defer gin.SetMode(gin.Mode())
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	// CreateTestContext leaves c.Request nil. Redirect uses the request
	// path to resolve a relative location.
	c.Request = httptest.NewRequest(http.MethodGet, "/account/settings", nil)
	c.Redirect(http.StatusFound, "login")
	fmt.Println(w.Code, w.Header().Get("Location"))
	// Output: 302 /account/login
}
