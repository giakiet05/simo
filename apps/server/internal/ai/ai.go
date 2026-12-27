// Package ai is the assistant module. It calls the rest of the application; nothing
// except the composition root may import it, so it can be removed or switched off.
package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"simo/server/internal/actor"
	"simo/server/internal/ai/agent"
	"simo/server/internal/ai/conversation"
	"simo/server/internal/ai/llm"
	"simo/server/internal/ai/memory"
	"simo/server/internal/ai/tools"
	"simo/server/internal/apperr"
	"simo/server/internal/config"
	"simo/server/internal/httpserver"
	"simo/server/internal/page"
	"simo/server/internal/postgres"
)

const heartbeatInterval = 15 * time.Second

// Module is the assistant with its routes.
type Module struct {
	store    *conversation.Store
	memories *memory.Service
	agent    *agent.Service // nil when the assistant is off
}

// memoryList is the response of GET /ai/memories.
type memoryList struct {
	Items []memory.Memory `json:"items"`
	Limit int             `json:"limit"`
}

// New builds the module. A nil model means the provider from the configuration.
func New(cfg config.AI, pool postgres.Pool, services tools.Services, model llm.Client) *Module {
	memories := memory.NewService(pool, services.Changes)
	services.Memories = memories
	module := &Module{store: conversation.NewStore(pool), memories: memories}
	if !cfg.Enabled {
		return module
	}
	if model == nil {
		model = llm.NewOpenAI(cfg.BaseURL, cfg.APIKey, cfg.Model, cfg.ReasoningEffort)
	}
	module.agent = agent.NewService(module.store, services, model, cfg)
	return module
}

// Recover cleans up answers cut off by a restart.
func (m *Module) Recover(ctx context.Context) error { return m.store.Recover(ctx) }

// Register adds the /ai routes. streams must not have a time limit.
func (m *Module) Register(streams, private gin.IRouter) {
	streams = streams.Group("", m.requireEnabled)
	private = private.Group("", m.requireEnabled)
	streams.POST("/ai/messages", m.send)
	private.GET("/ai/messages", m.list)
	private.DELETE("/ai/messages", m.clear)
	private.POST("/ai/messages/:id/stop", m.stop)
	private.POST("/ai/actions/:id/confirm", m.confirm)
	private.POST("/ai/actions/:id/cancel", m.cancel)
	private.GET("/ai/memories", httpserver.Read(func(ctx context.Context, a actor.Actor) (memoryList, error) {
		items, err := m.memories.List(ctx, a)
		if items == nil {
			items = []memory.Memory{}
		}
		return memoryList{Items: items, Limit: memory.Limit}, err
	}))
	private.POST("/ai/memories", httpserver.Create(m.memories.Create))
	private.PATCH("/ai/memories/:id", httpserver.Update(m.memories.Update))
	private.DELETE("/ai/memories/:id", httpserver.Delete(m.memories.Delete))
}

func (m *Module) requireEnabled(c *gin.Context) {
	if m.agent == nil {
		httpserver.Fail(c, apperr.New(apperr.AIUnavailable, "The assistant is off."))
		return
	}
	c.Next()
}

// send streams the answer to a question as server-sent events.
func (m *Module) send(c *gin.Context) {
	var input struct {
		ID      uuid.UUID `json:"id"`
		Content string    `json:"content"`
		Image   []byte    `json:"image"`
	}
	if !httpserver.Bind(c, &input) {
		return
	}
	if input.ID == uuid.Nil {
		httpserver.Fail(c, apperr.Invalid("id", "REQUIRED"))
		return
	}
	turn, err := m.agent.Send(c.Request.Context(), httpserver.Actor(c), input.ID, input.Content, input.Image)
	if err != nil {
		httpserver.Fail(c, err)
		return
	}
	httpserver.StartStream(c)
	events := make(chan agent.Event)
	go func() {
		defer close(events)
		// An error only means this reader left; the answer continues without it.
		_ = turn.Read(c.Request.Context(), func(event agent.Event) error {
			select {
			case events <- event:
				return nil
			case <-c.Request.Context().Done():
				return c.Request.Context().Err()
			}
		})
	}()
	heartbeat := time.NewTicker(heartbeatInterval)
	defer heartbeat.Stop()
	for {
		var err error
		select {
		case <-heartbeat.C:
			_, err = fmt.Fprint(c.Writer, ": keep-alive\n\n")
		case event, open := <-events:
			if !open {
				return
			}
			var payload []byte
			if payload, err = json.Marshal(event.Data); err == nil {
				_, err = fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", event.Name, payload)
			}
		}
		if err != nil {
			_ = c.Error(err)
			// Keep draining so the reader goroutine can end with the request.
			for range events {
			}
			return
		}
		c.Writer.(http.Flusher).Flush()
	}
}

func (m *Module) list(c *gin.Context) {
	request, ok := page.Read(c)
	if !ok {
		return
	}
	messages, next, err := m.store.List(c.Request.Context(), httpserver.Actor(c), c.Query("q"), request)
	if err != nil {
		httpserver.Fail(c, err)
		return
	}
	data := gin.H{"items": messages}
	// Only the first page of the plain chat says where the assistant's memory starts and
	// how much of today's allowance is left.
	if request.Cursor == "" && c.Query("q") == "" {
		if data["remembered_from"], err = m.agent.RememberedFrom(c.Request.Context(), httpserver.Actor(c)); err != nil {
			httpserver.Fail(c, err)
			return
		}
		if data["allowance"], err = m.agent.Allowance(c.Request.Context(), httpserver.Actor(c)); err != nil {
			httpserver.Fail(c, err)
			return
		}
	}
	httpserver.Page(c, data, next)
}

func (m *Module) stop(c *gin.Context) {
	id, ok := httpserver.ID(c)
	if !ok {
		return
	}
	if err := m.agent.Stop(c.Request.Context(), httpserver.Actor(c), id); err != nil {
		httpserver.Fail(c, err)
		return
	}
	httpserver.OK(c, gin.H{"id": id})
}

// confirm runs a pending action, optionally with edited receipt arguments.
func (m *Module) confirm(c *gin.Context) {
	id, ok := httpserver.ID(c)
	if !ok {
		return
	}
	var input struct {
		Arguments json.RawMessage `json:"arguments"`
	}
	if c.Request.ContentLength != 0 {
		if !httpserver.Bind(c, &input) {
			return
		}
	}
	outcome, err := m.agent.Confirm(c.Request.Context(), httpserver.Actor(c), id, input.Arguments)
	if err != nil {
		httpserver.Fail(c, err)
		return
	}
	httpserver.Changed(c, outcome, outcome.UndoID)
}

// cancel drops a pending action.
func (m *Module) cancel(c *gin.Context) {
	id, ok := httpserver.ID(c)
	if !ok {
		return
	}
	outcome, err := m.agent.Cancel(c.Request.Context(), httpserver.Actor(c), id)
	if err != nil {
		httpserver.Fail(c, err)
		return
	}
	httpserver.Changed(c, outcome, outcome.UndoID)
}

// clear deletes the whole chat.
func (m *Module) clear(c *gin.Context) {
	if err := m.store.Clear(c.Request.Context(), httpserver.Actor(c)); err != nil {
		httpserver.Fail(c, err)
		return
	}
	httpserver.OK(c, gin.H{"deleted": true})
}
