package gin_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// Use a defined type so it doesn't inherit time.Time's RFC 3339 JSON decoder.
type date time.Time

func (d *date) UnmarshalText(text []byte) error {
	t, err := time.Parse(time.DateOnly, string(text))
	if err != nil {
		return err
	}
	*d = date(t)
	return nil
}

// The time_format tag applies to form and query values, not JSON.
// To accept the same date format in both, opt in to UnmarshalText for
// query parameters. The standard JSON decoder calls it for strings.
func ExampleContext_ShouldBind_customDates() {
	defer gin.SetMode(gin.Mode())
	gin.SetMode(gin.TestMode)

	get := httptest.NewRequest(http.MethodGet, "/?date=2026-01-01&date=2026-01-02", nil)
	body := strings.NewReader(`{"dates":["2026-01-01","2026-01-02"]}`)
	post := httptest.NewRequest(http.MethodPost, "/", body)
	post.Header.Set("Content-Type", gin.MIMEJSON)

	for _, req := range []*http.Request{get, post} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = req
		var input struct {
			Dates []date `form:"date,parser=encoding.TextUnmarshaler" json:"dates"`
		}
		if err := c.ShouldBind(&input); err != nil {
			fmt.Println(err)
			return
		}
		for _, d := range input.Dates {
			fmt.Println(req.Method, time.Time(d).Format(time.DateOnly))
		}
	}
	// Output:
	// GET 2026-01-01
	// GET 2026-01-02
	// POST 2026-01-01
	// POST 2026-01-02
}
