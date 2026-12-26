package httpserver

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestLimiterRefills(t *testing.T) {
	now := time.Unix(0, 0)
	limiter := NewLimiter(2)
	limiter.now = func() time.Time { return now }
	for range 2 {
		allowed, _ := limiter.Allow("a")
		assert.True(t, allowed)
	}
	allowed, wait := limiter.Allow("a")
	assert.False(t, allowed)
	assert.Equal(t, 30*time.Second, wait)
	other, _ := limiter.Allow("b")
	assert.True(t, other)
	now = now.Add(30 * time.Second)
	allowed, _ = limiter.Allow("a")
	assert.True(t, allowed)
}

func TestBindIsStrict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for body, want := range map[string]int{
		`{"name":"a"}`: 200, `{"name":"a","x":1}`: 400, `{"name":"a"} {}`: 400, `{`: 400, ``: 400,
	} {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		var target struct {
			Name string `json:"name"`
		}
		if Bind(c, &target) {
			OK(c, target)
		}
		assert.Equal(t, want, recorder.Code, body)
	}
}
