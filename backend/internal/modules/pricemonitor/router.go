package pricemonitor

import "github.com/gin-gonic/gin"

// Register mounts price monitoring routes on an authenticated /api/v1 group.
func Register(g *gin.RouterGroup, h *Handler) {
	if g == nil || h == nil {
		return
	}
	g.GET("/price-monitoring/summary", h.Summary)
	g.GET("/price-monitoring/monitors", h.ListMonitors)
	g.POST("/price-monitoring/monitors", h.CreateMonitor)
	g.GET("/price-monitoring/monitors/:id", h.GetMonitor)
	g.PUT("/price-monitoring/monitors/:id", h.UpdateMonitor)
	g.DELETE("/price-monitoring/monitors/:id", h.DeleteMonitor)
	g.POST("/price-monitoring/monitors/:id/points", h.RecordPoints)
	g.GET("/price-monitoring/comparisons", h.ListComparisons)
	g.PUT("/price-monitoring/comparisons/:id/guide", h.SaveGuide)
	g.GET("/price-monitoring/alerts", h.ListAlerts)
	g.POST("/price-monitoring/alerts/:id/acknowledge", h.AcknowledgeAlert)
}
