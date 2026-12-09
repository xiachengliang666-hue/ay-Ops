package standardproduct

import "github.com/gin-gonic/gin"

// Register mounts HUB standard product and matching routes on an authenticated group.
func Register(g *gin.RouterGroup, h *Handler) {
	if g == nil || h == nil {
		return
	}
	g.GET("/standard-products", h.ListStandardProducts)
	g.POST("/standard-products", h.CreateStandardProduct)
	g.GET("/standard-products/:id", h.GetStandardProduct)
	g.POST("/standard-products/:id/links", h.AttachProduct)

	g.GET("/standard-product-matches", h.ListLinks)
	g.POST("/standard-product-matches/run", h.RunMatching)
	g.GET("/standard-product-matches/unlinked-products", h.ListUnlinkedProducts)
	g.POST("/standard-product-matches/:id/confirm", h.ConfirmLink)
	g.POST("/standard-product-matches/:id/reject", h.RejectLink)
}
