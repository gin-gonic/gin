package gin_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/gin-gonic/gin"
)

func ExampleContext_Next() {
	defer gin.SetMode(gin.Mode())
	gin.SetMode(gin.TestMode)

	r := gin.New()
	r.Use(func(c *gin.Context) {
		fmt.Println("before")
		c.Next()
		fmt.Println("after")
	})
	r.Use(func(c *gin.Context) {
		// Returning without calling Next still lets the route handler run.
		fmt.Println("middleware")
	})
	r.GET("/", func(c *gin.Context) {
		fmt.Println("handler")
	})

	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	// Output:
	// before
	// middleware
	// handler
	// after
}
