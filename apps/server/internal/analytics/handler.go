package analytics

import (
	"github.com/gin-gonic/gin"

	"simo-online/server/internal/category"
	"simo-online/server/internal/httpserver"
)

// Register adds the overview and statistics routes.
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
}
