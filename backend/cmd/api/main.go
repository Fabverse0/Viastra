// Command api runs the Viastra HTTP server.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // Users' time zones must load without system zone files.

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/achievements"
	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/calendar"
	"github.com/Fabverse0/viastra/backend/internal/dailylog"
	"github.com/Fabverse0/viastra/backend/internal/dataimport"
	"github.com/Fabverse0/viastra/backend/internal/export"
	"github.com/Fabverse0/viastra/backend/internal/goalimport"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/inbox"
	"github.com/Fabverse0/viastra/backend/internal/integrations"
	"github.com/Fabverse0/viastra/backend/internal/integrations/github"
	"github.com/Fabverse0/viastra/backend/internal/integrations/obsidian"
	"github.com/Fabverse0/viastra/backend/internal/integrations/wakatime"
	"github.com/Fabverse0/viastra/backend/internal/links"
	"github.com/Fabverse0/viastra/backend/internal/live"
	"github.com/Fabverse0/viastra/backend/internal/manifesting"
	"github.com/Fabverse0/viastra/backend/internal/mcp"
	"github.com/Fabverse0/viastra/backend/internal/mcp/gate"
	"github.com/Fabverse0/viastra/backend/internal/notes"
	"github.com/Fabverse0/viastra/backend/internal/notifications"
	"github.com/Fabverse0/viastra/backend/internal/notionimport"
	"github.com/Fabverse0/viastra/backend/internal/platform/config"
	"github.com/Fabverse0/viastra/backend/internal/platform/database"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
	"github.com/Fabverse0/viastra/backend/internal/platform/jobs"
	"github.com/Fabverse0/viastra/backend/internal/platform/logging"
	"github.com/Fabverse0/viastra/backend/internal/platform/token"
	"github.com/Fabverse0/viastra/backend/internal/platform/webpush"
	"github.com/Fabverse0/viastra/backend/internal/reviews"
	"github.com/Fabverse0/viastra/backend/internal/search"
	"github.com/Fabverse0/viastra/backend/internal/summaries"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
	"github.com/Fabverse0/viastra/backend/internal/timeline"
)

const (
	shutdownTimeout  = 10 * time.Second
	poolCloseTimeout = 5 * time.Second
)

func main() {
	if err := run(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	logger := logging.New(os.Stdout, cfg.Env, cfg.LogLevel)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() {
		if !database.Close(pool, poolCloseTimeout) {
			logger.Warn("stopped while database connections were still in use")
		}
	}()

	router, err := newRouter(ctx, cfg, logger, pool, nil)
	if err != nil {
		return err
	}
	return serve(ctx, stop, cfg, logger, router)
}

// newRouter puts all modules together. ctx ends when the server stops. transport calls
// other services, and nil means the network.
func newRouter(ctx context.Context, cfg config.Config, logger *slog.Logger, pool *pgxpool.Pool, transport http.RoundTripper) (chi.Router, error) {
	// The database check is only for development, because a public one lets anybody
	// keep the free database awake until its monthly limit is used up.
	var health httpserver.Pinger
	if cfg.Env != "production" {
		health = pool
	}
	router, err := httpserver.NewRouter(logger, health, cfg.BaseURL)
	if err != nil {
		return nil, err
	}
	router.Get("/api/live", httpserver.LiveHandler(cfg.Version))
	authService := auth.NewService(pool, cfg.AllowedEmails)
	// This secret is always there and never leaves the server.
	tokens := token.NewIssuer(cfg.GoogleClientSecret)
	authService.UseTokens(tokens)
	authHandler := auth.NewHandler(
		authService,
		auth.NewGoogle(cfg.GoogleClientID, cfg.GoogleClientSecret, cfg.BaseURL),
		cfg.BaseURL,
		logger,
	)
	liveHandler := live.NewHandler(ctx, func(ctx context.Context) pgtype.UUID { return auth.CurrentUser(ctx).ID }, authHandler.SessionActive, logger)
	authHandler.UseSignedIn(liveHandler.Announce)
	liveHandler.Register(router, authHandler.RequireUser)
	authHandler.Register(router)
	areaService := areas.NewService(pool, goals.HasOpenGoals)
	areas.NewHandler(areaService, logger).Register(router, authHandler.RequireUser)
	goalService := goals.NewService(pool, areaService, tasks.CountMilestoneTasks, achievements.Sync)
	goals.NewHandler(goalService, logger).Register(router, authHandler.RequireUser)
	goalimport.NewHandler(goalimport.NewService(areaService), logger).Register(router, authHandler.RequireUser)
	achievementService := achievements.NewService(pool, areaService, time.Now)
	achievements.NewHandler(achievementService, logger).Register(router, authHandler.RequireUser)
	taskService := tasks.NewService(pool, areaService, time.Now)
	tasks.NewHandler(taskService, logger).Register(router, authHandler.RequireUser)
	calendarService := calendar.NewService(pool, areaService, authService.Location)
	calendar.NewHandler(calendarService, logger).Register(router, authHandler.RequireUser)
	noteService := notes.NewService(pool)
	notes.NewHandler(noteService, logger).Register(router, authHandler.RequireUser)
	manifestingService := manifesting.NewService(pool, areaService, time.Now)
	manifesting.NewHandler(manifestingService, logger).Register(router, authHandler.RequireUser)
	inboxService := inbox.NewService(pool, map[string]inbox.CreateFunc{
		inbox.TypeTask:         taskService.CreateInTx,
		inbox.TypeNote:         noteService.CreateInTx,
		inbox.TypeAchievement:  achievementService.CreateInTx,
		inbox.TypeWishlistItem: manifesting.CreateWishlistItemInTx,
	}, func(err error) bool {
		_, invalidTask := errors.AsType[tasks.ValidationError](err)
		return invalidTask || errors.Is(err, notes.ErrInvalidInput) ||
			errors.Is(err, achievements.ErrInvalidInput) || errors.Is(err, manifesting.ErrInvalidInput)
	})
	inbox.NewHandler(inboxService, logger).Register(router, authHandler.RequireUser)
	dailyLogService := dailylog.NewService(pool, time.Now)
	dailylog.NewHandler(dailyLogService, logger).Register(router, authHandler.RequireUser)
	timelineService := timeline.NewService(pool, goalService.MilestoneGoals)
	timeline.NewHandler(timelineService, logger).Register(router, authHandler.RequireUser, func(ctx context.Context) (pgtype.UUID, string) {
		user := auth.CurrentUser(ctx)
		return user.ID, user.TimeZone
	})
	reviewService := reviews.NewService(pool, time.Now, areaService, goalService, timelineService, dailyLogService, taskService, achievementService, manifestingService)
	reviews.NewHandler(reviewService, logger).Register(router, authHandler.RequireUser)
	summaryService := summaries.NewService(taskService, goalService, inboxService, manifestingService, reviewService)
	summaries.NewHandler(summaryService, time.Now, logger).Register(router, authHandler.RequireUser)
	searchService := search.NewService(pool, map[string]search.Source{
		search.TypeNote:         noteService.Search,
		search.TypeGoal:         goalService.Search,
		search.TypeMilestone:    goalService.SearchMilestones,
		search.TypeTask:         taskService.Search,
		search.TypeInboxItem:    inboxService.Search,
		search.TypeDailyLog:     dailyLogService.Search,
		search.TypeReview:       reviewService.Search,
		search.TypeAchievement:  achievementService.Search,
		search.TypeAffirmation:  manifestingService.SearchAffirmations,
		search.TypeVisionItem:   manifestingService.SearchVisionItems,
		search.TypeWishlistItem: manifestingService.SearchWishlist,
		search.TypeEvent:        calendarService.Search,
	})
	search.NewHandler(searchService, logger).Register(router, authHandler.RequireUser)
	linkService := links.NewService(pool, map[string]links.Lookup{
		links.TypeNote:         noteService.LookUp,
		links.TypeGoal:         goalService.LookUp,
		links.TypeMilestone:    goalService.LookUpMilestones,
		links.TypeTask:         taskService.LookUp,
		links.TypeDailyLog:     dailyLogService.LookUp,
		links.TypeReview:       reviewService.LookUp,
		links.TypeAchievement:  achievementService.LookUp,
		links.TypeVisionItem:   manifestingService.LookUpVisionItems,
		links.TypeWishlistItem: manifestingService.LookUpWishlist,
		links.TypeEvent:        calendarService.LookUp,
	})
	links.NewHandler(linkService, logger).Register(router, authHandler.RequireUser)
	notifications.NewHandler(notifications.NewService(pool), logger).Register(router, authHandler.RequireUser)
	pushClient := webpush.NewClient(cfg.PushKey, cfg.PushSubject, transport)
	push := notifications.NewPush(pool, pushClient, authService, summaryService, dailyLogService, manifestingService, time.Now, logger)
	notifications.NewPushHandler(push, authHandler.SessionID, logger).Register(router, authHandler.RequireUser)
	export.NewHandler(export.NewService(pool, export.Sources(goalService)), time.Now, logger).Register(router, authHandler.RequireUser)
	notionimport.NewHandler(notionimport.NewService(noteService, time.Now), logger).Register(router, authHandler.RequireUser)
	dataimport.NewHandler(dataimport.NewService(areaService, dataimport.Targets(), time.Now), logger).Register(router, authHandler.RequireUser)
	integrationService := integrations.NewService(pool, cfg.IntegrationKeys)
	integrations.NewHandler(integrationService, logger).Register(router, authHandler.RequireUser)
	syncer := integrations.NewSyncer(integrationService, authService.Users, time.Now, logger)
	githubService := github.NewService(pool, integrationService, transport, time.Now, liveHandler.Publish, logger)
	github.NewHandler(githubService, logger).Register(router, authHandler.RequireUser)
	wakatimeService := wakatime.NewService(pool, integrationService, transport, time.Now, liveHandler.Publish, logger)
	wakatime.NewHandler(wakatimeService, logger).Register(router, authHandler.RequireUser)
	obsidianService := obsidian.NewService(
		pool, integrationService, export.NewService(pool, export.MarkdownSources(goalService)).Markdown, transport, time.Now, logger,
	)
	obsidian.NewHandler(obsidianService, syncer, logger).Register(router, authHandler.RequireUser)
	aiService := mcp.NewService(
		pool, gate.New(pool, goalService), authService, areaService,
		mcp.Creators{Tasks: taskService, Notes: noteService, Achievements: achievementService}, time.Now, liveHandler.Changed,
	)
	aiService.UseTokens(tokens)
	mcp.NewHandler(aiService, logger).Register(router, authHandler.RequireUser)
	mcp.NewEndpoint(aiService, logger, cfg.MCPTrustedProxies...).Register(router)
	jobRunner := jobs.NewRunner(pool, logger,
		jobs.Job{Name: "send_notifications", Run: push.SendDue},
		jobs.Job{Name: "delete_expired_sessions", Run: authService.DeleteExpiredSessions},
		jobs.Job{Name: "reencrypt_integration_tokens", Run: integrationService.ReencryptTokens},
		jobs.Job{Name: "sync_github", Run: syncer.Job(githubService.Source())},
		jobs.Job{Name: "sync_wakatime", Run: syncer.Job(wakatimeService.Source())},
		jobs.Job{Name: "sync_obsidian", Run: syncer.Job(obsidianService.Source())},
		jobs.Job{Name: "delete_old_ai_activity", Run: aiService.DeleteOldActivity},
	)
	jobs.NewHandler(ctx, jobRunner, cfg.JobsToken).Register(router)
	return router, nil
}

// serve runs the server until ctx ends. stop restores default signal handling.
func serve(ctx context.Context, stop func(), cfg config.Config, logger *slog.Logger, router http.Handler) error {
	server := &http.Server{
		Addr:    cfg.HTTPAddr,
		Handler: router,
		// No WriteTimeout: it would cut off long-lived SSE responses.
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- server.ListenAndServe() }()
	logger.Info("server starting", "addr", cfg.HTTPAddr, "env", cfg.Env)

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve http: %w", err)
	case <-ctx.Done():
	}
	// Restore default signal handling, so a second Ctrl+C exits immediately.
	stop()

	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shut down http server: %w", err)
	}
	if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve http: %w", err)
	}
	logger.Info("shutdown complete")
	return nil
}
