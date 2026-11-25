// Package config memuat konfigurasi aplikasi dari environment variable (dan file .env opsional).
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/spf13/viper"
)

type Config struct {
	App      AppConfig
	HTTP     HTTPConfig
	Database DatabaseConfig
	Redis    RedisConfig
	JWT      JWTConfig
}

type AppConfig struct {
	Name     string
	Env      string // local | dev | qa | prod
	LogLevel string
	TimeZone string
}

type HTTPConfig struct {
	Port            int
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	ShutdownTimeout time.Duration
	BodyLimitBytes  int
	RateLimitMax    int
	RateLimitWindow time.Duration
}

type DatabaseConfig struct {
	Host            string
	Port            int
	User            string
	Password        string
	Name            string
	SSLMode         string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
	AutoMigrate     bool
	SeedDemo        bool
}

type RedisConfig struct {
	Host     string
	Port     int
	Password string
	DB       int
	TTL      time.Duration
	Enabled  bool
}

type JWTConfig struct {
	Secret     string
	Issuer     string
	AccessTTL  time.Duration
	RefreshTTL time.Duration
}

// DSN mengembalikan connection string PostgreSQL untuk pgx/GORM.
func (d DatabaseConfig) DSN() string {
	return fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s TimeZone=UTC",
		d.Host, d.Port, d.User, d.Password, d.Name, d.SSLMode)
}

func (r RedisConfig) Addr() string {
	return fmt.Sprintf("%s:%d", r.Host, r.Port)
}

func (a AppConfig) IsProduction() bool { return a.Env == "prod" }

// Load membaca konfigurasi: default -> file .env (kalau ada) -> environment variable.
// Environment variable selalu menang, supaya container cukup diatur lewat env.
func Load(paths ...string) (*Config, error) {
	v := viper.New()
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	defaults := map[string]any{
		"app.name":               "medikita-api",
		"app.env":                "local",
		"app.log_level":          "info",
		"app.timezone":           "Asia/Jakarta",
		"http.port":              8080,
		"http.read_timeout":      "15s",
		"http.write_timeout":     "20s",
		"http.shutdown_timeout":  "10s",
		"http.body_limit_bytes":  1 << 20,
		"http.rate_limit_max":    120,
		"http.rate_limit_window": "1m",
		"db.host":                "localhost",
		"db.port":                5432,
		"db.user":                "medikita",
		"db.password":            "",
		"db.name":                "medikita",
		"db.sslmode":             "disable",
		"db.max_open_conns":      20,
		"db.max_idle_conns":      5,
		"db.conn_max_lifetime":   "30m",
		"db.auto_migrate":        true,
		"db.seed_demo":           true,
		"redis.host":             "localhost",
		"redis.port":             6379,
		"redis.password":         "",
		"redis.db":               0,
		"redis.ttl":              "5m",
		"redis.enabled":          true,
		"jwt.secret":             "",
		"jwt.issuer":             "medikita-api",
		"jwt.access_ttl":         "15m",
		"jwt.refresh_ttl":        "168h",
	}
	// File .env opsional, dibaca lebih dulu supaya nilainya bisa dipakai sebagai
	// default yang tetap bisa ditimpa environment variable.
	fileVals := map[string]string{}
	if len(paths) > 0 && strings.TrimSpace(paths[0]) != "" {
		loaded, err := readEnvFile(paths[0])
		if err != nil {
			return nil, err
		}
		fileVals = loaded
	}

	for key, value := range defaults {
		envName := envNameOf(key)
		v.SetDefault(key, value)
		// AutomaticEnv tidak menemukan key yang hanya ada di default, jadi diikat manual.
		if err := v.BindEnv(key, envName); err != nil {
			return nil, err
		}
		// Isi dari file hanya dipakai kalau env var dengan nama sama tidak diset.
		if fileVal, ok := fileVals[envName]; ok && os.Getenv(envName) == "" {
			v.Set(key, fileVal)
		}
	}

	cfg := &Config{
		App: AppConfig{
			Name:     v.GetString("app.name"),
			Env:      v.GetString("app.env"),
			LogLevel: v.GetString("app.log_level"),
			TimeZone: v.GetString("app.timezone"),
		},
		HTTP: HTTPConfig{
			Port:            v.GetInt("http.port"),
			ReadTimeout:     v.GetDuration("http.read_timeout"),
			WriteTimeout:    v.GetDuration("http.write_timeout"),
			ShutdownTimeout: v.GetDuration("http.shutdown_timeout"),
			BodyLimitBytes:  v.GetInt("http.body_limit_bytes"),
			RateLimitMax:    v.GetInt("http.rate_limit_max"),
			RateLimitWindow: v.GetDuration("http.rate_limit_window"),
		},
		Database: DatabaseConfig{
			Host:            v.GetString("db.host"),
			Port:            v.GetInt("db.port"),
			User:            v.GetString("db.user"),
			Password:        v.GetString("db.password"),
			Name:            v.GetString("db.name"),
			SSLMode:         v.GetString("db.sslmode"),
			MaxOpenConns:    v.GetInt("db.max_open_conns"),
			MaxIdleConns:    v.GetInt("db.max_idle_conns"),
			ConnMaxLifetime: v.GetDuration("db.conn_max_lifetime"),
			AutoMigrate:     v.GetBool("db.auto_migrate"),
			SeedDemo:        v.GetBool("db.seed_demo"),
		},
		Redis: RedisConfig{
			Host:     v.GetString("redis.host"),
			Port:     v.GetInt("redis.port"),
			Password: v.GetString("redis.password"),
			DB:       v.GetInt("redis.db"),
			TTL:      v.GetDuration("redis.ttl"),
			Enabled:  v.GetBool("redis.enabled"),
		},
		JWT: JWTConfig{
			Secret:     v.GetString("jwt.secret"),
			Issuer:     v.GetString("jwt.issuer"),
			AccessTTL:  v.GetDuration("jwt.access_ttl"),
			RefreshTTL: v.GetDuration("jwt.refresh_ttl"),
		},
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// validate menolak konfigurasi yang berbahaya sejak start, bukan saat request pertama masuk.
func (c *Config) validate() error {
	if len(c.JWT.Secret) < 32 {
		return fmt.Errorf("JWT_SECRET wajib diisi minimal 32 karakter (sekarang %d)", len(c.JWT.Secret))
	}
	if c.Database.Password == "" && c.App.Env != "local" {
		return fmt.Errorf("DB_PASSWORD wajib diisi di environment %s", c.App.Env)
	}
	if c.HTTP.Port <= 0 || c.HTTP.Port > 65535 {
		return fmt.Errorf("HTTP_PORT tidak valid: %d", c.HTTP.Port)
	}
	return nil
}

func envNameOf(key string) string {
	return strings.ToUpper(strings.ReplaceAll(key, ".", "_"))
}

// readEnvFile membaca file bergaya .env (KEY=VALUE). Ditulis sendiri karena kebutuhannya
// sederhana: satu dependensi lagi tidak sebanding dengan 30 baris kode ini.
func readEnvFile(path string) (map[string]string, error) {
	out := map[string]string{}
	content, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return out, nil // file .env tidak wajib ada
		}
		return nil, fmt.Errorf("baca %s: %w", path, err)
	}
	for _, raw := range strings.Split(string(content), "\n") {
		line := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "export "))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			value = value[1 : len(value)-1]
		}
		if key != "" {
			out[key] = value
		}
	}
	return out, nil
}
