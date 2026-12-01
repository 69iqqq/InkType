package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"inktype-backend/internal/ai"
	"inktype-backend/internal/config"
	"inktype-backend/internal/logger"
	"inktype-backend/internal/ocr"
	"inktype-backend/internal/pdf"
	"inktype-backend/internal/repository"
	"inktype-backend/internal/server"
	"inktype-backend/internal/storage"
	"inktype-backend/internal/worker"
)

func main() {
	cfg, err := config.LoadConfig()
	if err != nil {
		panic("failed to load config: " + err.Error())
	}

	loggerService := logger.NewLoggerService(cfg.Observability)
	defer loggerService.Shutdown()

	log := logger.NewLoggerWithService(cfg.Observability, loggerService)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Worker uses PostgreSQL job queue directly; no need to run the HTTP/Asynq email server here.
	srv, err := server.NewWithOptions(cfg, &log, loggerService, server.Options{
		EnableJobServer: false,
		EnableRedis:     false,
	})
	if err != nil {
		log.Fatal().Err(err).Msg("failed to initialize server resources")
	}

	repo := repository.New(srv.DB.Pool)

	store, err := storage.NewClientWithOptions(ctx, storage.Options{
		AccountID:       cfg.Storage.R2AccountID,
		AccessKeyID:     cfg.Storage.R2AccessKeyID,
		SecretAccessKey: cfg.Storage.R2SecretAccessKey,
		BucketName:      cfg.Storage.R2BucketName,
		LocalBaseDir:    cfg.Storage.LocalBaseDir,
		PublicBaseURL:   cfg.Server.PublicBaseURL,
		SigningSecret:   cfg.Auth.SecretKey,
	})
	if err != nil {
		log.Fatal().Err(err).Msg("failed to initialize storage client")
	}

	pdfRender := pdf.NewSystemRenderer(store)
	visionProvider, err := ai.NewGenAIVisionProviderWithConfig(ctx, ai.GenAIConfig{
		APIKey:  cfg.AI.APIKey,
		Models:  cfg.AI.Models,
		Timeout: time.Duration(cfg.AI.TimeoutSeconds) * time.Second,
	})
	if err != nil {
		log.Fatal().Err(err).Msg("failed to initialize GenAI Vision Provider")
	}
	ocrProvider := ocr.NewTesseractOCRProvider()

	w := worker.NewWorker(cfg, srv.DB.Pool, repo, store, pdfRender, visionProvider, ocrProvider, log)

	if err := w.Start(ctx); err != nil {
		log.Fatal().Err(err).Msg("failed to start worker")
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Info().Msg("shutting down worker...")
	cancel()
	w.Stop()

	if srv.DB != nil {
		_ = srv.DB.Close()
	}

	log.Info().Msg("worker stopped cleanly")
}
