package export

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"simo-online/server/internal/apperr"
	"simo-online/server/internal/calendar"
	"simo-online/server/internal/httpserver"
)

// Register adds GET /exports, which returns the file itself instead of JSON.
func Register(routes gin.IRoutes, service *Service) {
	routes.GET("/exports", func(c *gin.Context) {
		request := Request{Format: c.DefaultQuery("format", "xlsx")}
		for name, target := range map[string]**calendar.Date{"from": &request.From, "to": &request.To} {
			text := c.Query(name)
			if text == "" {
				continue
			}
			date, err := calendar.ParseDate(text)
			if err != nil {
				httpserver.Fail(c, apperr.New(apperr.Malformed, name+" must be YYYY-MM-DD."))
				return
			}
			*target = &date
		}
		file, err := service.Create(c.Request.Context(), httpserver.Actor(c), request)
		if err != nil {
			httpserver.Fail(c, err)
			return
		}
		c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, file.Name))
		c.Data(http.StatusOK, file.ContentType, file.Data)
	})
}
