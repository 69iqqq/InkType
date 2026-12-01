package service

import (
	"context"
	"fmt"
	"time"

	"inktype-backend/internal/lib/job"
	"inktype-backend/internal/repository"
	"inktype-backend/internal/server"
	"inktype-backend/internal/storage"
)

type Services struct {
	Auth         *AuthService
	Job          *job.JobService
	DocumentRepo repository.Querier
	Storage      *storage.Client
}

func NewServices(s *server.Server) (*Services, error) {
	authService := NewAuthService(s)

	repo := repository.New(s.DB.Pool)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	store, err := storage.NewClientWithOptions(ctx, storage.Options{
		AccountID:       s.Config.Storage.R2AccountID,
		AccessKeyID:     s.Config.Storage.R2AccessKeyID,
		SecretAccessKey: s.Config.Storage.R2SecretAccessKey,
		BucketName:      s.Config.Storage.R2BucketName,
		LocalBaseDir:    s.Config.Storage.LocalBaseDir,
		PublicBaseURL:   s.Config.Server.PublicBaseURL,
		SigningSecret:   s.Config.Auth.SecretKey,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to initialize storage client: %w", err)
	}

	return &Services{
		Job:          s.Job,
		Auth:         authService,
		DocumentRepo: repo,
		Storage:      store,
	}, nil
}
