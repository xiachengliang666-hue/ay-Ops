package pricemonitor

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// An unconfigured handler fails closed with a JSON envelope; every route must
// register without a Gin path conflict and be reachable.
func TestRegisterMountsEveryRouteWithEnvelope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	Register(engine.Group("/api/v1"), &Handler{})

	const id = "11111111-1111-1111-1111-111111111111"
	routes := []struct{ method, path string }{
		{http.MethodGet, "/api/v1/price-monitoring/summary"},
		{http.MethodGet, "/api/v1/price-monitoring/monitors"},
		{http.MethodPost, "/api/v1/price-monitoring/monitors"},
		{http.MethodGet, "/api/v1/price-monitoring/monitors/" + id},
		{http.MethodPut, "/api/v1/price-monitoring/monitors/" + id},
		{http.MethodDelete, "/api/v1/price-monitoring/monitors/" + id},
		{http.MethodPost, "/api/v1/price-monitoring/monitors/" + id + "/points"},
		{http.MethodGet, "/api/v1/price-monitoring/comparisons"},
		{http.MethodPut, "/api/v1/price-monitoring/comparisons/" + id + "/guide"},
		{http.MethodGet, "/api/v1/price-monitoring/alerts"},
		{http.MethodPost, "/api/v1/price-monitoring/alerts/" + id + "/acknowledge"},
	}
	for _, rt := range routes {
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(rt.method, rt.path, strings.NewReader("{}")))
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("%s %s status = %d, want 500 (fail closed)", rt.method, rt.path, rec.Code)
			continue
		}
		var body struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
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
