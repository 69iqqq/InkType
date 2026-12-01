package main

import (
	"context"
	"os"
	"time"

	"inktype-backend/internal/config"
	"inktype-backend/internal/database"
	"inktype-backend/internal/logger"
)

func main() {
	cfg, err := config.LoadConfig()
	if err != nil {
		panic("failed to load config: " + err.Error())
	}

	loggerService := logger.NewLoggerService(cfg.Observability)
	defer loggerService.Shutdown()

	log := logger.NewLoggerWithService(cfg.Observability, loggerService)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := database.Migrate(ctx, &log, cfg); err != nil {
		log.Error().Err(err).Msg("database migration failed")
		os.Exit(1)
	}

	db, err := database.New(cfg, &log, loggerService)
	if err != nil {
		log.Error().Err(err).Msg("database pool connection failed")
		os.Exit(1)
	}
	defer db.Close()

	log.Info().Msg("Neon PostgreSQL connection and migrations verified successfully")
}
