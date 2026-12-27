package notice

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"simo/server/internal/apperr"
	"simo/server/internal/httpserver"
)

// Register adds the notice routes to an authenticated router group.
func Register(private gin.IRoutes, service *Service) {
	private.GET("/notices", func(c *gin.Context) {
		list, err := service.List(c.Request.Context(), httpserver.Actor(c))
		if err != nil {
			httpserver.Fail(c, err)
			return
		}
		httpserver.OK(c, list)
	})
	private.POST("/notices/read", func(c *gin.Context) {
		var input struct {
			Through string `json:"through"`
		}
		if !httpserver.Bind(c, &input) {
			return
		}
		through, err := uuid.Parse(input.Through)
		if err != nil {
			httpserver.Fail(c, apperr.Invalid("through", "INVALID"))
			return
		}
		if err := service.MarkRead(c.Request.Context(), httpserver.Actor(c), through); err != nil {
			httpserver.Fail(c, err)
			return
		}
		httpserver.OK(c, gin.H{"read": true})
	})
}
