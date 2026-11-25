package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const secret = "rahasia-jwt-medikita-minimal-32-karakter"

// setEnv memakai t.Setenv supaya nilainya otomatis dipulihkan setelah test selesai.
func setEnv(t *testing.T, kv map[string]string) {
	t.Helper()
	for k, v := range kv {
		t.Setenv(k, v)
	}
}

func TestLoadDefault(t *testing.T) {
	setEnv(t, map[string]string{"JWT_SECRET": secret})

	cfg, err := Load()
	require.NoError(t, err)

	assert.Equal(t, "medikita-api", cfg.App.Name)
	assert.Equal(t, "local", cfg.App.Env)
	assert.Equal(t, 8080, cfg.HTTP.Port)
	assert.Equal(t, 15*time.Second, cfg.HTTP.ReadTimeout)
	assert.Equal(t, 5432, cfg.Database.Port)
	assert.Equal(t, "disable", cfg.Database.SSLMode)
	assert.Equal(t, 6379, cfg.Redis.Port)
	assert.Equal(t, 15*time.Minute, cfg.JWT.AccessTTL)
	assert.Equal(t, 168*time.Hour, cfg.JWT.RefreshTTL)
	assert.True(t, cfg.Redis.Enabled)
	assert.False(t, cfg.App.IsProduction())
}

func TestEnvMenimpaDefault(t *testing.T) {
	setEnv(t, map[string]string{
		"JWT_SECRET":          secret,
		"APP_ENV":             "qa",
		"HTTP_PORT":           "9090",
		"DB_HOST":             "db.internal",
		"DB_PASSWORD":         "s3cret",
		"DB_NAME":             "medikita_qa",
		"REDIS_ENABLED":       "false",
		"JWT_ACCESS_TTL":      "5m",
		"DB_AUTO_MIGRATE":     "false",
		"HTTP_RATE_LIMIT_MAX": "30",
	})

	cfg, err := Load()
	require.NoError(t, err)

	assert.Equal(t, "qa", cfg.App.Env)
	assert.Equal(t, 9090, cfg.HTTP.Port)
	assert.Equal(t, "db.internal", cfg.Database.Host)
	assert.Equal(t, "medikita_qa", cfg.Database.Name)
	assert.False(t, cfg.Redis.Enabled)
	assert.False(t, cfg.Database.AutoMigrate)
	assert.Equal(t, 5*time.Minute, cfg.JWT.AccessTTL)
	assert.Equal(t, 30, cfg.HTTP.RateLimitMax)
}

func TestLoadFileEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.env")
	require.NoError(t, os.WriteFile(path, []byte(
		"JWT_SECRET="+secret+"\nAPP_ENV=dev\nDB_PASSWORD=dari-file\nHTTP_PORT=7070\n"), 0o600))

	cfg, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, "dev", cfg.App.Env)
	assert.Equal(t, "dari-file", cfg.Database.Password)
	assert.Equal(t, 7070, cfg.HTTP.Port)
}

func TestEnvMenangAtasFileEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.env")
	require.NoError(t, os.WriteFile(path, []byte(
		"JWT_SECRET="+secret+"\nAPP_ENV=dev\nDB_PASSWORD=dari-file\nHTTP_PORT=7070\n"), 0o600))

	// Di container, konfigurasi diatur lewat env; file .env hanya kenyamanan lokal.
	setEnv(t, map[string]string{"HTTP_PORT": "8181"})

	cfg, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, 8181, cfg.HTTP.Port)
}

func TestLoadFileEnvTidakAdaTetapJalan(t *testing.T) {
	setEnv(t, map[string]string{"JWT_SECRET": secret})
	cfg, err := Load(filepath.Join(t.TempDir(), "tidak-ada.env"))
	require.NoError(t, err, "file .env opsional")
	assert.Equal(t, 8080, cfg.HTTP.Port)
}

func TestValidateJWTSecret(t *testing.T) {
	setEnv(t, map[string]string{"JWT_SECRET": "pendek"})
	_, err := Load()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "JWT_SECRET")

	t.Setenv("JWT_SECRET", "")
	_, err = Load()
	require.Error(t, err, "aplikasi tidak boleh start tanpa JWT_SECRET")
}

func TestValidatePasswordWajibDiLuarLocal(t *testing.T) {
	setEnv(t, map[string]string{"JWT_SECRET": secret, "APP_ENV": "prod", "DB_PASSWORD": ""})
	_, err := Load()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "DB_PASSWORD")

	t.Setenv("DB_PASSWORD", "ada-isinya")
	cfg, err := Load()
	require.NoError(t, err)
	assert.True(t, cfg.App.IsProduction())
}

func TestValidatePort(t *testing.T) {
	setEnv(t, map[string]string{"JWT_SECRET": secret, "HTTP_PORT": "70000"})
	_, err := Load()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "HTTP_PORT")
}

func TestDSNDanAddr(t *testing.T) {
	db := DatabaseConfig{Host: "localhost", Port: 5432, User: "medikita",
		Password: "secret", Name: "medikita", SSLMode: "disable"}
	assert.Equal(t,
		"host=localhost port=5432 user=medikita password=secret dbname=medikita sslmode=disable TimeZone=UTC",
		db.DSN())

	assert.Equal(t, "localhost:6379", RedisConfig{Host: "localhost", Port: 6379}.Addr())
}
