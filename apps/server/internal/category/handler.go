package category

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"simo-online/server/internal/actor"
	"simo-online/server/internal/calendar"
	"simo-online/server/internal/httpserver"
	"simo-online/server/internal/money"
)

// limitInput is a body of the form {"amount": "5000000"}; null removes the limit.
type limitInput struct {
	Amount *money.Amount `json:"amount"`
}

// monthly is the response of GET /categories.
type monthly struct {
	Month calendar.Month `json:"month"`
	Items []Category     `json:"items"`
}

// Register adds the category routes.
func Register(routes gin.IRoutes, service *Service) {
	routes.GET("/categories", httpserver.ReadMonth(func(ctx context.Context, a actor.Actor, month calendar.Month) (monthly, error) {
		items, err := service.List(ctx, a, month)
		return monthly{month, items}, err
	}))
	routes.POST("/categories", httpserver.Create(service.Create))
	routes.GET("/categories/:id", httpserver.ReadIDMonth(service.Get))
	routes.PATCH("/categories/:id", httpserver.Update(service.Update))
	routes.DELETE("/categories/:id", httpserver.Delete(service.Delete))
	routes.PUT("/categories/:id/limit", httpserver.Update(
		func(ctx context.Context, a actor.Actor, id uuid.UUID, input limitInput) (Limit, *uuid.UUID, error) {
			return service.SetLimit(ctx, a, id, input.Amount)
		}))
	routes.PUT("/categories/order", httpserver.Change(
		func(ctx context.Context, a actor.Actor, input Order) (monthly, *uuid.UUID, error) {
			items, undoID, err := service.Reorder(ctx, a, input)
			return monthly{a.Today().Month(), items}, undoID, err
		}))
}
