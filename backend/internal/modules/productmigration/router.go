package productmigration

import "github.com/gin-gonic/gin"

// Register mounts product migration routes on an authenticated /api/v1 group.
func Register(g *gin.RouterGroup, h *Handler) {
	if g == nil || h == nil {
		return
	}
	g.GET("/product-migrations/options", h.Options)
	g.GET("/product-migrations", h.List)
	g.POST("/product-migrations", h.Create)
	g.GET("/product-migrations/:id", h.Get)
	g.POST("/product-migrations/:id/convert", h.Convert)
	g.POST("/product-migrations/:id/validate", h.Validate)
	g.POST("/product-migrations/:id/publish", h.Publish)
}
