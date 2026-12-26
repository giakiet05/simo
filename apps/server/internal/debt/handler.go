package debt

import (
	"github.com/gin-gonic/gin"

	"simo-online/server/internal/httpserver"
)

// Register adds the debt routes.
func Register(routes gin.IRoutes, service *Service) {
	routes.GET("/debt-people", httpserver.Read(service.List))
	routes.POST("/debt-people", httpserver.Create(service.CreatePerson))
	routes.GET("/debt-people/:id", httpserver.ReadID(service.Get))
	routes.PATCH("/debt-people/:id", httpserver.Update(service.UpdatePerson))
	routes.DELETE("/debt-people/:id", httpserver.Delete(service.DeletePerson))
	routes.POST("/debt-people/:id/entries", httpserver.CreateUnder(service.CreateEntry))
	routes.GET("/debt-entries/:id", httpserver.ReadID(service.GetEntry))
	routes.PATCH("/debt-entries/:id", httpserver.Update(service.UpdateEntry))
	routes.DELETE("/debt-entries/:id", httpserver.Delete(service.DeleteEntry))
}
