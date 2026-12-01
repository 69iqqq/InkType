package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/go-playground/validator/v10"
	_ "github.com/joho/godotenv/autoload"
	"github.com/knadh/koanf/providers/env"
	"github.com/knadh/koanf/v2"
)

type Config struct {
	Primary       Primary              `koanf:"primary" validate:"required"`
	Server        ServerConfig         `koanf:"server" validate:"required"`
	Database      DatabaseConfig       `koanf:"database" validate:"required"`
	Auth          AuthConfig           `koanf:"auth" validate:"required"`
	Redis         RedisConfig          `koanf:"redis"`
	Integration   IntegrationConfig    `koanf:"integration"`
	Observability *ObservabilityConfig `koanf:"observability"`
	Storage       StorageConfig        `koanf:"storage" validate:"required"`
	Worker        WorkerConfig         `koanf:"worker"`
	AI            AIConfig             `koanf:"ai"`
}

type Primary struct {
	Env string `koanf:"env" validate:"required"`
}

type ServerConfig struct {
	Port               string   `koanf:"port" validate:"required"`
	PublicBaseURL      string   `koanf:"public_base_url"`
	ReadTimeout        int      `koanf:"read_timeout" validate:"required,min=1"`
	WriteTimeout       int      `koanf:"write_timeout" validate:"required,min=1"`
	IdleTimeout        int      `koanf:"idle_timeout" validate:"required,min=1"`
	MaxUploadSizeMB    int64    `koanf:"max_upload_size_mb"`
	CORSAllowedOrigins []string `koanf:"cors_allowed_origins" validate:"required"`
}

type DatabaseConfig struct {
	Host            string `koanf:"host" validate:"required"`
	Port            int    `koanf:"port" validate:"required"`
	User            string `koanf:"user" validate:"required"`
	Password        string `koanf:"password"`
	Name            string `koanf:"name" validate:"required"`
	SSLMode         string `koanf:"ssl_mode" validate:"required"`
	MaxOpenConns    int    `koanf:"max_open_conns" validate:"required,min=1"`
	MaxIdleConns    int    `koanf:"max_idle_conns" validate:"required,min=0"`
	ConnMaxLifetime int    `koanf:"conn_max_lifetime" validate:"required,min=1"`
	ConnMaxIdleTime int    `koanf:"conn_max_idle_time" validate:"required,min=1"`
}

type RedisConfig struct {
	Address string `koanf:"address"`
}

type IntegrationConfig struct {
	ResendAPIKey string `koanf:"resend_api_key"`
}

type AuthConfig struct {
	SecretKey string `koanf:"secret_key" validate:"required"`
}

type StorageConfig struct {
	R2AccountID       string `koanf:"r2_account_id" validate:"required"`
	R2AccessKeyID     string `koanf:"r2_access_key_id"`
	R2SecretAccessKey string `koanf:"r2_secret_access_key"`
	R2BucketName      string `koanf:"r2_bucket_name"`
	LocalBaseDir      string `koanf:"local_base_dir"`
}

type WorkerConfig struct {
	Concurrency         int `koanf:"concurrency"`
	PollIntervalSeconds int `koanf:"poll_interval_seconds"`
	LeaseSeconds        int `koanf:"lease_seconds"`
	MaxAttempts         int `koanf:"max_attempts"`
	MaxPages            int `koanf:"max_pages"`
}

type AIConfig struct {
	APIKey         string   `koanf:"api_key"`
	Models         []string `koanf:"models"`
	TimeoutSeconds int      `koanf:"timeout_seconds"`
}

func LoadConfig() (*Config, error) {
	k := koanf.New(".")

	err := k.Load(env.Provider("INKTYPE_", ".", func(s string) string {
		s = strings.TrimPrefix(s, "INKTYPE_")
		s = strings.ToLower(s)
		return strings.ReplaceAll(s, "__", ".")
	}), nil)
	if err != nil {
		return nil, fmt.Errorf("could not load initial env variables: %w", err)
	}

	mainConfig := &Config{}

	if err := k.Unmarshal("", mainConfig); err != nil {
		return nil, fmt.Errorf("could not unmarshal main config: %w", err)
	}

	applyDefaults(mainConfig)

	validate := validator.New()
	if err := validate.Struct(mainConfig); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	// Validate R2 credentials when not using local storage
	if mainConfig.Storage.R2AccountID != "local" {
		if mainConfig.Storage.R2AccessKeyID == "" ||
			mainConfig.Storage.R2SecretAccessKey == "" ||
			mainConfig.Storage.R2BucketName == "" {
			return nil, fmt.Errorf("storage validation failed: R2 credentials and bucket name are required unless r2_account_id=local")
		}
	}

	// Validate observability config
	if err := mainConfig.Observability.Validate(); err != nil {
		return nil, fmt.Errorf("invalid observability config: %w", err)
	}

	return mainConfig, nil
}

func applyDefaults(cfg *Config) {
	if cfg.Server.PublicBaseURL == "" {
		port := cfg.Server.Port
		if port == "" {
			port = "8080"
		}
		cfg.Server.PublicBaseURL = "http://localhost:" + port
	}
	cfg.Server.PublicBaseURL = strings.TrimRight(cfg.Server.PublicBaseURL, "/")

	if cfg.Server.MaxUploadSizeMB <= 0 {
		cfg.Server.MaxUploadSizeMB = 50
	}

	if cfg.Storage.LocalBaseDir == "" {
		cfg.Storage.LocalBaseDir = "./uploads"
	}

	if cfg.Worker.Concurrency <= 0 {
		cfg.Worker.Concurrency = 5
	}
	if cfg.Worker.PollIntervalSeconds <= 0 {
		cfg.Worker.PollIntervalSeconds = 2
	}
	if cfg.Worker.LeaseSeconds <= 0 {
		cfg.Worker.LeaseSeconds = 180
	}
	if cfg.Worker.MaxAttempts <= 0 {
		cfg.Worker.MaxAttempts = 3
	}
	if cfg.Worker.MaxPages <= 0 {
		cfg.Worker.MaxPages = 50
	}

	if cfg.AI.APIKey == "" {
		cfg.AI.APIKey = os.Getenv("GEMINI_API_KEY")
	}
	if len(cfg.AI.Models) == 0 {
		cfg.AI.Models = []string{
			"gemini-2.5-flash",
			"gemini-3.5-flash-lite",
			"gemini-flash-lite-latest",
			"gemini-3.5-flash",
		}
	}
	if cfg.AI.TimeoutSeconds <= 0 {
		cfg.AI.TimeoutSeconds = 90
	}

	if cfg.Observability == nil {
		cfg.Observability = DefaultObservabilityConfig()
	}
	cfg.Observability.Environment = cfg.Primary.Env
}
