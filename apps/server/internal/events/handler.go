package events

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"simo-online/server/internal/httpserver"
)

const heartbeatInterval = 25 * time.Second

// Register adds GET /events.
func Register(routes gin.IRoutes, hub *Hub) {
	routes.GET("/events", func(c *gin.Context) { stream(c, hub) })
}

// stream writes changes until the client disconnects or the server stops.
func stream(c *gin.Context, hub *Hub) {
	subscription := hub.Subscribe(httpserver.Actor(c).UserID)
	defer subscription.Close()
	httpserver.StartStream(c)
	heartbeat := time.NewTicker(heartbeatInterval)
	defer heartbeat.Stop()
	for {
		var err error
		select {
		case <-c.Request.Context().Done():
			return
		case <-heartbeat.C:
			_, err = fmt.Fprint(c.Writer, ": keep-alive\n\n")
		case <-subscription.Ready():
			payload, marshalErr := json.Marshal(gin.H{"resources": subscription.Take()})
			if marshalErr != nil {
				httpserver.Fail(c, marshalErr)
				return
			}
			_, err = fmt.Fprintf(c.Writer, "event: changed\ndata: %s\n\n", payload)
		}
		if err != nil {
			return
		}
		c.Writer.(http.Flusher).Flush()
	}
}
