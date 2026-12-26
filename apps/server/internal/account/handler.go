package account

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"simo-online/server/internal/apperr"
	"simo-online/server/internal/httpserver"
)

const (
	tokenKey     = "session_token"
	cookieKey    = "session_from_cookie"
	devCookie    = "simo_session"
	secureCookie = "__Host-simo_session"
)

// Handler exposes accounts over HTTP and authenticates every other module's routes.
type Handler struct {
	service *Service
	origins []string
	secure  bool
}

// NewHandler creates the handler. origins lists the web app addresses allowed to
// write with a cookie; secure is false only in local development.
func NewHandler(service *Service, origins []string, secure bool) *Handler {
	return &Handler{service: service, origins: origins, secure: secure}
}

// Register adds the routes. public has no authentication, private has.
func (h *Handler) Register(public, private gin.IRoutes) {
	public.POST("/auth/google", h.signIn)
	private.POST("/auth/logout", h.signOut)
	private.GET("/me", h.profile)
	private.PATCH("/me", h.update)
	private.POST("/me/wipe", h.wipe)
}

// Authenticate requires a session from the Authorization header or the web cookie.
func (h *Handler) Authenticate(c *gin.Context) {
	token, fromHeader := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	if !fromHeader {
		token, _ = c.Cookie(h.cookieName()) // a missing cookie is an empty token, rejected below
		// Browsers attach cookies on their own, so writes must prove where they come from.
		safe := c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead
		if token != "" && !safe && !h.trusted(c) {
			httpserver.Fail(c, apperr.New(apperr.OriginRejected, "This origin may not send changes."))
			return
		}
	}
	a, err := h.service.Authenticate(c.Request.Context(), token)
	if err != nil {
		httpserver.Fail(c, err)
		return
	}
	httpserver.SetActor(c, a)
	c.Set(tokenKey, token)
	c.Set(cookieKey, !fromHeader)
	c.Next()
}

// trusted reports whether a request comes from the web app.
func (h *Handler) trusted(c *gin.Context) bool {
	return slices.Contains(h.origins, c.GetHeader("Origin"))
}

func (h *Handler) cookieName() string {
	if h.secure {
		return secureCookie
	}
	return devCookie
}

func (h *Handler) setCookie(c *gin.Context, value string, lifetime time.Duration) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: h.cookieName(), Value: value, Path: "/", MaxAge: int(lifetime.Seconds()),
		HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) signIn(c *gin.Context) {
	var input struct {
		IDToken  string `json:"id_token"`
		Platform string `json:"platform"`
	}
	if !httpserver.Bind(c, &input) {
		return
	}
	if input.Platform == "web" && !h.trusted(c) {
		httpserver.Fail(c, apperr.New(apperr.OriginRejected, "This origin may not sign in."))
		return
	}
	session, err := h.service.SignIn(c.Request.Context(), input.IDToken, input.Platform)
	if err != nil {
		httpserver.Fail(c, err)
		return
	}
	body := gin.H{"user": session.User, "is_new": session.IsNew}
	if input.Platform == "web" {
		h.setCookie(c, session.Token, sessionLifetime)
	} else {
		body["token"] = session.Token
	}
	httpserver.OK(c, body)
}

func (h *Handler) signOut(c *gin.Context) {
	if err := h.service.SignOut(c.Request.Context(), c.GetString(tokenKey)); err != nil {
		httpserver.Fail(c, err)
		return
	}
	if c.GetBool(cookieKey) {
		h.setCookie(c, "", -time.Second)
	}
	httpserver.OK(c, gin.H{"signed_out": true})
}

func (h *Handler) profile(c *gin.Context) {
	profile, err := h.service.Profile(c.Request.Context(), httpserver.Actor(c))
	if err != nil {
		httpserver.Fail(c, err)
		return
	}
	// Keep the browser cookie as long-lived as the session it carries.
	if c.GetBool(cookieKey) {
		h.setCookie(c, c.GetString(tokenKey), sessionLifetime)
	}
	httpserver.OK(c, profile)
}

func (h *Handler) update(c *gin.Context) {
	var input Settings
	if !httpserver.Bind(c, &input) {
		return
	}
	profile, err := h.service.UpdateSettings(c.Request.Context(), httpserver.Actor(c), input)
	if err != nil {
		httpserver.Fail(c, err)
		return
	}
	httpserver.OK(c, profile)
}

func (h *Handler) wipe(c *gin.Context) {
	var input struct {
		Confirm string `json:"confirm"`
	}
	if !httpserver.Bind(c, &input) {
		return
	}
	if input.Confirm != "DELETE" {
		httpserver.Fail(c, apperr.Invalid("confirm", "REQUIRED"))
		return
	}
	if err := h.service.Wipe(c.Request.Context(), httpserver.Actor(c)); err != nil {
		httpserver.Fail(c, err)
		return
	}
	httpserver.OK(c, gin.H{"wiped": true})
}
