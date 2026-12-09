package standardproduct

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// An unconfigured handler fails closed with a JSON envelope; the point here is
// that every route registers without a Gin path conflict and is reachable.
func TestRegisterMountsEveryRouteWithEnvelope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	Register(engine.Group("/api/v1"), &Handler{})

	const id = "11111111-1111-1111-1111-111111111111"
	routes := []struct{ method, path string }{
		{http.MethodGet, "/api/v1/standard-products"},
		{http.MethodPost, "/api/v1/standard-products"},
		{http.MethodGet, "/api/v1/standard-products/" + id},
		{http.MethodPost, "/api/v1/standard-products/" + id + "/links"},
		{http.MethodGet, "/api/v1/standard-product-matches"},
		{http.MethodPost, "/api/v1/standard-product-matches/run"},
		{http.MethodGet, "/api/v1/standard-product-matches/unlinked-products"},
		{http.MethodPost, "/api/v1/standard-product-matches/" + id + "/confirm"},
		{http.MethodPost, "/api/v1/standard-product-matches/" + id + "/reject"},
	}
	for _, rt := range routes {
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(rt.method, rt.path, strings.NewReader("{}")))
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("%s %s status = %d, want 500 (fail closed)", rt.method, rt.path, rec.Code)
			continue
		}
		var body struct {
			Code    int             `json:"code"`
			Message string          `json:"message"`
			Data    json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Code == 0 || body.Message == "" {
			t.Errorf("%s %s did not return an error envelope: %s", rt.method, rt.path, rec.Body.String())
		}
	}
}

func TestRegisterIgnoresNilInputs(t *testing.T) {
	Register(nil, &Handler{})
	Register(gin.New().Group("/"), nil)
}
