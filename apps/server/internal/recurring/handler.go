package recurring

import (
	"github.com/gin-gonic/gin"

	"simo-online/server/internal/httpserver"
)

// Register adds the recurring routes.
func Register(routes gin.IRoutes, service *Service) {
	routes.GET("/recurring-rules", httpserver.Read(service.List))
	routes.POST("/recurring-rules", httpserver.Create(service.Create))
	routes.GET("/recurring-rules/:id", httpserver.ReadID(service.Get))
	routes.PATCH("/recurring-rules/:id", httpserver.Update(service.Update))
	routes.DELETE("/recurring-rules/:id", httpserver.Delete(service.Delete))
	routes.POST("/recurring-rules/:id/run", httpserver.CreateUnder(service.Run))
	routes.POST("/recurring-rules/preview", func(c *gin.Context) {
		var input PreviewInput
		if !httpserver.Bind(c, &input) {
			return
		}
		preview, err := service.Preview(c.Request.Context(), httpserver.Actor(c), input)
		if err != nil {
			httpserver.Fail(c, err)
			return
		}
		httpserver.OK(c, preview)
	})
}
