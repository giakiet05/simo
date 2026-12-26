package wallet

import (
	"github.com/gin-gonic/gin"

	"simo-online/server/internal/calendar"
	"simo-online/server/internal/httpserver"
	"simo-online/server/internal/page"
)

// Register adds the wallet, transfer and adjustment routes.
func Register(routes gin.IRoutes, service *Service) {
	routes.GET("/wallets", httpserver.Read(service.List))
	routes.POST("/wallets", httpserver.Create(service.Create))
	routes.GET("/wallets/:id", httpserver.ReadIDMonth(service.Get))
	routes.PATCH("/wallets/:id", httpserver.Update(service.Update))
	routes.DELETE("/wallets/:id", httpserver.Delete(service.Delete))
	routes.GET("/wallets/:id/movements", func(c *gin.Context) { movements(c, service) })
	routes.POST("/transfers", httpserver.Create(service.CreateTransfer))
	routes.GET("/transfers/:id", httpserver.ReadID(service.GetTransfer))
	routes.PATCH("/transfers/:id", httpserver.Update(service.UpdateTransfer))
	routes.DELETE("/transfers/:id", httpserver.Delete(service.DeleteTransfer))
	routes.POST("/wallet-adjustments", httpserver.Create(service.Adjust))
	routes.GET("/wallet-adjustments/:id", httpserver.ReadID(service.GetAdjustment))
	routes.PATCH("/wallet-adjustments/:id", httpserver.Update(service.UpdateAdjustment))
	routes.DELETE("/wallet-adjustments/:id", httpserver.Delete(service.DeleteAdjustment))
}

// movements serves a page of wallet history. Without month it covers all time.
func movements(c *gin.Context, service *Service) {
	id, ok := httpserver.ID(c)
	if !ok {
		return
	}
	request, ok := page.Read(c)
	if !ok {
		return
	}
	var month *calendar.Month
	if c.Query("month") != "" {
		value, ok := httpserver.Month(c)
		if !ok {
			return
		}
		month = &value
	}
	items, next, err := service.Movements(c.Request.Context(), httpserver.Actor(c), id, month, c.QueryArray("source"), request)
	if err != nil {
		httpserver.Fail(c, err)
		return
	}
	httpserver.Page(c, gin.H{"items": items}, next)
}
