package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/januarsyah901/pocong-patrol/internal/config"
	"github.com/januarsyah901/pocong-patrol/internal/db"
	"github.com/januarsyah901/pocong-patrol/internal/db/sqlc"
	"github.com/januarsyah901/pocong-patrol/internal/extractor"
	"github.com/januarsyah901/pocong-patrol/internal/geocoder"
	"github.com/januarsyah901/pocong-patrol/internal/httpapi"
	"github.com/januarsyah901/pocong-patrol/internal/media"
	"github.com/januarsyah901/pocong-patrol/internal/pipeline"
	"github.com/januarsyah901/pocong-patrol/internal/whatsapp"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, logger); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	pool, err := connectDatabase(ctx, cfg.DatabaseURL, logger)
	if err != nil {
		return err
	}
	defer pool.Close()
	startup, cancelStartup := context.WithTimeout(ctx, 30*time.Second)
	applied, err := db.Migrate(startup, pool)
	cancelStartup()
	if err != nil {
		return err
	}
	logger.Info("database migrations complete", "applied", applied)

	var client whatsapp.WhatsAppClient = whatsapp.DryRunClient{Logger: logger, FixtureDirectory: media.UploadDirectory + "/.dry-run"}
	if !cfg.WhatsAppDryRun {
		client = whatsapp.NewGraphClient(cfg.WhatsAppPhoneNumberID, cfg.WhatsAppAccessToken)
	}
	server := &http.Server{
		Addr:              ":" + strconv.Itoa(cfg.Port),
		Handler:           httpapi.NewRouter(pool, logger, cfg, client),
		ReadHeaderTimeout: 5 * time.Second,
	}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return err
	}
	workersCtx, stopWorkers := context.WithCancel(ctx)
	defer stopWorkers()
	geo := geocoder.NewNominatim(sqlc.New(pool), cfg.PilotBBox, os.Getenv("NOMINATIM_USER_AGENT"))
	processor := pipeline.NewProcessor(client, cfg.ReplyEncKey, extractor.NewHTTPJSONExtractor(cfg.LLMDisabled),
		geo, media.LocalStore{Directory: media.UploadDirectory}, cfg.PilotBBox, logger)
	workersDone := make(chan struct{})
	go func() {
		defer close(workersDone)
		pipeline.RunWorkers(workersCtx, pool, processor, logger)
	}()

	sweeperDone := make(chan struct{})
	go func() {
		defer close(sweeperDone)
		processor.RunExpirySweeper(workersCtx, pool)
	}()

	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(listener) }()
	logger.Info("HTTP server listening", "address", listener.Addr().String())

	select {
	case <-ctx.Done():
	case err = <-serveErr:
	}
	stopWorkers()
	shutdown, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	shutdownErr := server.Shutdown(shutdown)
	if shutdownErr != nil {
		_ = server.Close()
	}
	<-workersDone
	<-sweeperDone
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	return errors.Join(err, shutdownErr)
}

func connectDatabase(ctx context.Context, databaseURL string, logger *slog.Logger) (*pgxpool.Pool, error) {
	const maxAttempts = 10
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		attemptCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		pool, err := db.Open(attemptCtx, databaseURL)
		cancel()
		if err == nil {
			return pool, nil
		}
		lastErr = err
		logger.Warn("database connection attempt failed", "attempt", attempt, "error", err)
		if attempt == maxAttempts {
			break
		}

		timer := time.NewTimer(time.Second)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		}
	}
	return nil, lastErr
}
