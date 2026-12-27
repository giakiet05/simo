package analytics

import (
	"strings"

	"github.com/gin-gonic/gin"

	"simo/server/internal/category"
	"simo/server/internal/httpserver"
)

// Register adds the overview, statistics and regular payments routes.
func Register(routes gin.IRoutes, service *Service) {
	routes.GET("/overview", httpserver.ReadMonth(service.Overview))
	routes.GET("/stats/cash-flow", httpserver.Read(service.CashFlow))
	routes.GET("/stats/categories", func(c *gin.Context) {
		month, ok := httpserver.Month(c)
		if !ok {
			return
		}
		result, err := service.CategoryStats(c.Request.Context(), httpserver.Actor(c), month, c.DefaultQuery("kind", category.Expense))
		if err != nil {
			httpserver.Fail(c, err)
			return
		}
		httpserver.OK(c, result)
	})
	routes.GET("/regular-payments", httpserver.Read(service.RegularPayments))
	routes.POST("/regular-payments/ignore", func(c *gin.Context) {
		var input struct {
			Key string `json:"key"`
		}
		if !httpserver.Bind(c, &input) {
			return
		}
		undoID, err := service.IgnorePayment(c.Request.Context(), httpserver.Actor(c), input.Key)
		if err != nil {
			httpserver.Fail(c, err)
			return
		}
		httpserver.Changed(c, gin.H{"key": strings.TrimSpace(input.Key)}, undoID)
	})
}
