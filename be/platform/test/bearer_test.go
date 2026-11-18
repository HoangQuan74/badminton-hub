package test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	request "github.com/kainguyen/badminton-hub/be/platform/http/request"
)

func TestBearerTokenRejectsAmbiguousCredentials(t *testing.T) {
	for _, test := range []struct {
		name   string
		values []string
		want   string
	}{
		{name: "missing"},
		{name: "missing value", values: []string{"Bearer"}},
		{name: "wrong scheme", values: []string{"Basic value"}},
		{name: "multiple headers", values: []string{"Bearer one", "Bearer two"}},
		{name: "embedded spaces", values: []string{"Bearer one two"}},
		{name: "case insensitive", values: []string{"bearer token"}, want: "token"},
		{name: "surrounding whitespace", values: []string{" Bearer token "}, want: "token"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			ctx.Request = httptest.NewRequest(http.MethodGet, "/", nil)
			for _, value := range test.values {
				ctx.Request.Header.Add(request.AuthorizationHeader, value)
			}
			if token := request.BearerToken(ctx); token != test.want {
				t.Fatal("unexpected bearer parsing result")
			}
		})
	}
}
