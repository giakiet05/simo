// Package app wires every module together. It is the only package that knows them all.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"simo/server/internal/account"
	"simo/server/internal/ai"
	"simo/server/internal/ai/llm"
	"simo/server/internal/ai/tools"
	"simo/server/internal/analytics"
	"simo/server/internal/apperr"
	"simo/server/internal/category"
	"simo/server/internal/config"
	"simo/server/internal/debt"
	"simo/server/internal/events"
	"simo/server/internal/export"
	"simo/server/internal/goal"
	"simo/server/internal/httpserver"
	"simo/server/internal/notice"
	"simo/server/internal/postgres"
	"simo/server/internal/recurring"
	"simo/server/internal/transaction"
	"simo/server/internal/undo"
	"simo/server/internal/wallet"
)

const (
	requestTimeout     = 15 * time.Second
	signInsPerMinute   = 20
	requestsPerMinute  = 600
	pruneInterval      = 6 * time.Hour
	readinessTimeout   = 2 * time.Second
	shutdownGracePause = 10 * time.Second
)

// App is the assembled server.
type App struct {
	Handler   http.Handler
	Recurring *recurring.Service
	Notices   *notice.Service

	account   *account.Service
	changes   *undo.Manager
	assistant *ai.Module
	config    config.Config
}

// New builds every module on one database pool, with the configured model provider.
func New(cfg config.Config, pool postgres.Pool, logger *slog.Logger) (*App, error) {
	return NewWithModel(cfg, pool, logger, nil)
}

// NewWithModel is New with another model client, which tests use to script answers.
func NewWithModel(cfg config.Config, pool postgres.Pool, logger *slog.Logger, model llm.Client) (*App, error) {
	hub := events.NewHub()
	changes := undo.NewManager(pool, hub)
	wallets := wallet.NewService(pool, changes)
	categories := category.NewService(pool, changes)
	transactions := transaction.NewService(pool, changes)
	rules := recurring.NewService(pool, changes, hub)
	debts := debt.NewService(pool, changes)
	goals := goal.NewService(pool, changes)
	stats := analytics.NewService(pool, changes, wallets, categories, transactions, rules, goals)
	notices := notice.NewService(pool, stats, hub)
	exports := export.NewService(pool)
	// Every other module works without this one. TestNothingDependsOnAI keeps it so.
	assistant := ai.New(cfg.AI, pool, tools.Services{
		Wallets: wallets, Categories: categories, Transactions: transactions, Rules: rules,
		Debts: debts, Goals: goals, Stats: stats, Changes: changes,
	}, model)

	var verifier account.Verifier = account.NewGoogleVerifier(cfg.GoogleClientIDs)
	if cfg.DevLogin {
		logger.Warn("development sign-in is enabled")
		verifier = account.DevVerifier{Next: verifier}
	}
	accounts := account.NewService(pool, verifier, categories, hub, cfg.AllowedEmails, !cfg.Production)
	auth := account.NewHandler(accounts, cfg.WebOrigins, cfg.Production)

	router := gin.New()
	if err := router.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		return nil, fmt.Errorf("trusted proxies: %w", err)
	}
	// The cluster hides client addresses from its proxy, so only the CDN in front knows them.
	router.TrustedPlatform = cfg.ClientIPHeader
	router.Use(httpserver.Observe(logger), httpserver.Recover(logger), httpserver.Harden(map[string]int64{
		"POST /api/v1/ai/messages": 6 << 20,
	}))
	router.NoRoute(func(c *gin.Context) { httpserver.Fail(c, apperr.Missing("The page")) })
	router.GET("/healthz", func(c *gin.Context) { c.Status(http.StatusOK) })
	router.GET("/readyz", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), readinessTimeout)
		defer cancel()
		if _, err := postgres.Scalar[int](ctx, pool, `SELECT 1`); err != nil {
			c.Status(http.StatusServiceUnavailable)
			return
		}
		c.Status(http.StatusOK)
	})

	api := router.Group("/api/v1")
	public := api.Group("", httpserver.Timeout(requestTimeout),
		httpserver.Limit(httpserver.NewLimiter(signInsPerMinute), httpserver.ByIP))
	limit := httpserver.Limit(httpserver.NewLimiter(requestsPerMinute), httpserver.ByUser)
	// Streams stay open, so they authenticate but have no time limit.
	streams := api.Group("", auth.Authenticate, limit)
	private := api.Group("", httpserver.Timeout(requestTimeout), auth.Authenticate, limit)

	auth.Register(public, private)
	events.Register(streams, hub)
	undo.Register(private, changes)
	wallet.Register(private, wallets)
	category.Register(private, categories)
	transaction.Register(private, transactions)
	recurring.Register(private, rules)
	debt.Register(private, debts)
	goal.Register(private, goals)
	analytics.Register(private, stats)
	notice.Register(private, notices)
	export.Register(private, exports)
	assistant.Register(streams, private)

	return &App{Handler: router, Recurring: rules, Notices: notices, account: accounts, changes: changes, assistant: assistant, config: cfg}, nil
}

// Run serves HTTP and background work until ctx ends, then finishes open requests.
func (a *App) Run(ctx context.Context) error {
	if err := a.assistant.Recover(ctx); err != nil {
		return err
	}
	background, stop := context.WithCancel(ctx)
	defer stop()
	go a.runScheduled(background)
	go a.prune(background)

	server := &http.Server{
		Addr: ":" + a.config.Port, Handler: a.Handler,
		ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 2 * time.Minute,
	}
	// Event streams never finish on their own; closing them lets Shutdown complete.
	base, closeStreams := context.WithCancel(context.WithoutCancel(ctx))
	defer closeStreams()
	server.BaseContext = func(net.Listener) context.Context { return base }

	failed := make(chan error, 1)
	go func() { failed <- server.ListenAndServe() }()
	slog.InfoContext(ctx, "server started", "port", a.config.Port)
	select {
	case err := <-failed:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	slog.Info("server stopping")
	time.AfterFunc(shutdownGracePause/2, closeStreams)
	deadline, cancel := context.WithTimeout(context.Background(), shutdownGracePause)
	defer cancel()
	if err := server.Shutdown(deadline); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("shut down: %w", err)
	}
	return nil
}

// runScheduled runs recurring rules first so today's due payments are already recorded
// before proactive notices inspect balances and spending.
func (a *App) runScheduled(ctx context.Context) {
	ticker := time.NewTicker(a.config.RecurringEvery)
	defer ticker.Stop()
	for {
		if created, err := a.Recurring.RunDue(ctx); err != nil {
			slog.ErrorContext(ctx, "recurring run failed", "error", err, "created", created)
		} else if created > 0 {
			slog.InfoContext(ctx, "recurring transactions created", "count", created)
		}
		if created, err := a.Notices.RunDue(ctx); err != nil {
			slog.ErrorContext(ctx, "notice run failed", "error", err, "created", created)
		} else if created > 0 {
			slog.InfoContext(ctx, "notices created", "count", created)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// prune removes expired sessions, old notices, and undo history that is too old to use.
func (a *App) prune(ctx context.Context) {
	ticker := time.NewTicker(pruneInterval)
	defer ticker.Stop()
	for {
		if err := errors.Join(a.account.PruneSessions(ctx), a.changes.Prune(ctx), a.Notices.Prune(ctx)); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "cleanup failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
