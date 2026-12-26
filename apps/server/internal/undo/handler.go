package undo

import (
	"github.com/gin-gonic/gin"

	"simo-online/server/internal/httpserver"
)

// Register adds POST /undo/:id.
func Register(routes gin.IRoutes, manager *Manager) {
	routes.POST("/undo/:id", func(c *gin.Context) {
		id, ok := httpserver.ID(c)
		if !ok {
			return
		}
		if err := manager.Undo(c.Request.Context(), httpserver.Actor(c), id); err != nil {
			httpserver.Fail(c, err)
			return
		}
		httpserver.OK(c, gin.H{"undone": true})
	})
}
