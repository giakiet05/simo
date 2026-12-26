package transaction

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"simo-online/server/internal/actor"
	"simo-online/server/internal/apperr"
	"simo-online/server/internal/calendar"
	"simo-online/server/internal/category"
	"simo-online/server/internal/httpserver"
	"simo-online/server/internal/money"
	"simo-online/server/internal/page"
)

// Register adds the transaction and quick entry routes.
func Register(routes gin.IRoutes, service *Service) {
	routes.GET("/transactions", func(c *gin.Context) { list(c, service) })
	routes.POST("/transactions", httpserver.Create(service.Create))
	routes.GET("/transactions/:id", httpserver.ReadID(service.Get))
	routes.PATCH("/transactions/:id", httpserver.Update(service.Update))
	routes.DELETE("/transactions/:id", httpserver.Delete(service.Delete))
	routes.POST("/transactions/bulk-update", httpserver.Change(
		func(ctx context.Context, a actor.Actor, input BulkUpdate) (gin.H, *uuid.UUID, error) {
			count, undoID, err := service.UpdateMany(ctx, a, input)
			return gin.H{"count": count}, undoID, err
		}))
	routes.POST("/transactions/bulk-delete", httpserver.Change(
		func(ctx context.Context, a actor.Actor, input pins) (gin.H, *uuid.UUID, error) {
			undoID, err := service.DeleteMany(ctx, a, input.IDs)
			return gin.H{"count": len(input.IDs)}, undoID, err
		}))

	routes.GET("/quick-entries", httpserver.Read(func(ctx context.Context, a actor.Actor) (gin.H, error) {
		items, err := service.ListQuick(ctx, a)
		return gin.H{"items": items}, err
	}))
	routes.POST("/quick-entries", httpserver.Create(service.CreateQuick))
	routes.PATCH("/quick-entries/:id", httpserver.Update(service.UpdateQuick))
	routes.DELETE("/quick-entries/:id", httpserver.Delete(service.DeleteQuick))
	routes.POST("/quick-entries/:id/record", httpserver.CreateUnder(service.RecordQuick))
	routes.PUT("/quick-entries/pins", httpserver.Change(
		func(ctx context.Context, a actor.Actor, input pins) (gin.H, *uuid.UUID, error) {
			items, undoID, err := service.SetPins(ctx, a, input)
			return gin.H{"items": items}, undoID, err
		}))
}

// list serves a filtered page of transactions.
func list(c *gin.Context, service *Service) {
	filter, err := readFilter(c)
	if err != nil {
		httpserver.Fail(c, err)
		return
	}
	request, ok := page.Read(c)
	if !ok {
		return
	}
	result, err := service.List(c.Request.Context(), httpserver.Actor(c), filter, request)
	if err != nil {
		httpserver.Fail(c, err)
		return
	}
	httpserver.Page(c, result, result.Next)
}

// readFilter turns the query string into a filter. month wins over from and to.
func readFilter(c *gin.Context) (Filter, error) {
	malformed := func(name string) error { return apperr.New(apperr.Malformed, name+" is not valid.") }
	filter := Filter{Kind: c.Query("kind"), Query: c.Query("q")}
	if filter.Kind != "" && filter.Kind != category.Income && filter.Kind != category.Expense && filter.Kind != Transfer {
		return filter, malformed("kind")
	}
	if text := c.Query("month"); text != "" {
		month, err := calendar.ParseMonth(text)
		if err != nil {
			return filter, malformed("month")
		}
		first, last := month.First(), month.Last()
		filter.From, filter.To = &first, &last
	} else {
		for name, target := range map[string]**calendar.Date{"from": &filter.From, "to": &filter.To} {
			if text := c.Query(name); text != "" {
				date, err := calendar.ParseDate(text)
				if err != nil {
					return filter, malformed(name)
				}
				*target = &date
			}
		}
	}
	for name, target := range map[string]**money.Amount{"min_amount": &filter.Min, "max_amount": &filter.Max} {
		if text := c.Query(name); text != "" {
			amount, err := money.Parse(text)
			if err != nil {
				return filter, malformed(name)
			}
			*target = &amount
		}
	}
	for _, text := range c.QueryArray("wallet_id") {
		id, err := uuid.Parse(text)
		if err != nil {
			return filter, malformed("wallet_id")
		}
		filter.WalletIDs = append(filter.WalletIDs, id)
	}
	for _, text := range c.QueryArray("category_id") {
		if text == "none" {
			filter.Uncategorized = true
			continue
		}
		id, err := uuid.Parse(text)
		if err != nil {
			return filter, malformed("category_id")
		}
		filter.CategoryIDs = append(filter.CategoryIDs, id)
	}
	return filter, nil
}
