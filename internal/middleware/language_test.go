package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
)

func TestLanguageFallsBackToConfiguredDefault(t *testing.T) {
	t.Setenv("WEKNORA_LANGUAGE", "")
	types.SetDefaultLanguage("en-US")
	t.Cleanup(func() { types.SetDefaultLanguage("zh-CN") })
	gin.SetMode(gin.TestMode)
	for header, want := range map[string]string{"": "en-US", "sv-SE,sv;q=0.9": "sv-SE", "zh-CN": "zh-CN"} {
		router := gin.New()
		router.Use(Language())
		got := ""
		router.GET("/", func(c *gin.Context) {
			got, _ = types.LanguageFromContext(c.Request.Context())
		})
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if header != "" {
			req.Header.Set("Accept-Language", header)
		}
		router.ServeHTTP(httptest.NewRecorder(), req)
		if got != want {
			t.Errorf("Accept-Language %q: language = %q, want %q", header, got, want)
		}
	}
}
