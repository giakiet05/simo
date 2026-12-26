package goal

import (
	"context"

	"github.com/gin-gonic/gin"

	"simo-online/server/internal/actor"
	"simo-online/server/internal/httpserver"
)

// Register adds the goal routes.
func Register(routes gin.IRoutes, service *Service) {
	routes.GET("/goals", httpserver.Read(func(ctx context.Context, a actor.Actor) (gin.H, error) {
		items, err := service.List(ctx, a)
		return gin.H{"items": items}, err
	}))
	routes.POST("/goals", httpserver.Create(service.Create))
	routes.GET("/goals/:id", httpserver.ReadID(service.Get))
	routes.PATCH("/goals/:id", httpserver.Update(service.Update))
	routes.DELETE("/goals/:id", httpserver.Delete(service.Delete))
	routes.POST("/goals/:id/entries", httpserver.CreateUnder(service.CreateEntry))
	routes.DELETE("/goal-entries/:id", httpserver.Delete(service.DeleteEntry))
}
