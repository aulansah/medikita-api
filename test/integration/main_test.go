//go:build integration

// Package integration menguji API lewat HTTP sungguhan dengan Postgres dan Redis asli.
// Dipisahkan dengan build tag supaya `go test ./...` tetap cepat dan tidak butuh infrastruktur.
//
// Jalankan: make test-integration   (atau go test -tags=integration ./test/integration/...)
package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/aulansah/medikita-api/internal/config"
	"github.com/aulansah/medikita-api/internal/database"
	"github.com/aulansah/medikita-api/internal/server"
	"github.com/aulansah/medikita-api/migrations"
)

const demoPassword = "Demo12345!"

var app *server.Server

// TestMain menyiapkan satu database bersih untuk seluruh paket: schema di-drop,
// migrasi dijalankan ulang, lalu server Fiber dirakit seperti di produksi.
func TestMain(m *testing.M) {
	setEnvDefaults(map[string]string{
		"APP_ENV":     "local",
		"JWT_SECRET":  "rahasia-jwt-integrasi-medikita-32-karakter",
		"DB_HOST":     "localhost",
		"DB_PORT":     "5432",
		"DB_USER":     "medikita",
		"DB_PASSWORD": "medikita",
		"DB_NAME":     "medikita_test",
		"REDIS_HOST":  "localhost",
		"REDIS_PORT":  "6379",
		// Rate limit dinaikkan: test konkurensi menembak belasan request sekaligus.
		"HTTP_RATE_LIMIT_MAX": "5000",
	})

	log := zap.NewNop()
	cfg, err := config.Load()
	must(err, "load config")

	db, err := database.NewPostgres(cfg.Database, cfg.App.Env, log)
	must(err, "connect postgres")

	must(db.Exec("DROP SCHEMA public CASCADE; CREATE SCHEMA public;").Error, "reset schema")
	must(database.NewMigrator(db, migrations.Files, migrations.Dir, log).Up(), "migrate")

	cache, err := database.NewRedis(cfg.Redis, log)
	must(err, "connect redis")
	must(cache.DeleteByPrefix(context.Background(), "master:"), "bersihkan cache")

	app = server.New(cfg, db, cache, log)

	code := m.Run()

	_ = cache.Close()
	_ = database.ClosePostgres(db)
	os.Exit(code)
}

func setEnvDefaults(kv map[string]string) {
	for k, v := range kv {
		if os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
}

func must(err error, what string) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "setup gagal (%s): %v\n", what, err)
		os.Exit(1)
	}
}

// ---------- helper HTTP ----------

type envelope struct {
	Success bool            `json:"success"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
	Errors  []struct {
		Field   string `json:"field"`
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"errors"`
	Meta *struct {
		Page       int   `json:"page"`
		Size       int   `json:"size"`
		TotalItems int64 `json:"totalItems"`
		TotalPages int   `json:"totalPages"`
	} `json:"meta"`
}

type result struct {
	Status int
	Body   envelope
	Raw    string
	Err    error
}

// code mengambil kode bisnis dari response gagal (dipakai assert di test).
func (r result) code() string {
	if len(r.Body.Errors) > 0 {
		return r.Body.Errors[0].Code
	}
	return ""
}

func (r result) into(t *testing.T, dst any) {
	t.Helper()
	require.NotEmpty(t, r.Body.Data, "data kosong, body: %s", r.Raw)
	require.NoError(t, json.Unmarshal(r.Body.Data, dst))
}

func do(t *testing.T, method, path, token string, body any) result {
	t.Helper()
	res := send(method, path, token, body)
	require.NoError(t, res.Err)
	return res
}

// send dipakai dari goroutine pada test konkurensi: tidak menyentuh *testing.T
// (require/assert hanya boleh dipanggil dari goroutine test utama).
func send(method, path, token string, body any) result {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return result{Err: err}
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	res, err := app.App.Test(req, 20000)
	if err != nil {
		return result{Err: err}
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return result{Err: err}
	}

	out := result{Status: res.StatusCode, Raw: string(raw)}
	if len(raw) > 0 && res.Header.Get("Content-Type") != "" {
		_ = json.Unmarshal(raw, &out.Body)
	}
	return out
}

// ---------- helper domain ----------

type tokenPair struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	Role         string `json:"role"`
	ExpiresIn    int64  `json:"expiresIn"`
}

func login(t *testing.T, email, password string) tokenPair {
	t.Helper()
	res := do(t, http.MethodPost, "/api/v1/auth/login", "", map[string]string{
		"email": email, "password": password,
	})
	require.Equal(t, http.StatusOK, res.Status, "login %s gagal: %s", email, res.Raw)
	var pair tokenPair
	res.into(t, &pair)
	require.NotEmpty(t, pair.AccessToken)
	return pair
}

// registerPatient mendaftarkan pasien baru dengan email dan NIK unik.
func registerPatient(t *testing.T, suffix string) (email string, pair tokenPair) {
	t.Helper()
	email = fmt.Sprintf("pasien-%s@test.id", suffix)
	res := do(t, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"email":     email,
		"password":  demoPassword,
		"name":      "Pasien " + suffix,
		"nik":       uniqueNIK(suffix),
		"birthDate": "1995-05-17",
		"gender":    "MALE",
		"phone":     "081200000000",
		"address":   "Jl. Test No. 1",
	})
	require.Equal(t, http.StatusCreated, res.Status, "register gagal: %s", res.Raw)
	res.into(t, &pair)
	return email, pair
}

var nikCounter = time.Now().UnixNano() % 1_000_000

func uniqueNIK(_ string) string {
	nikCounter++
	return fmt.Sprintf("32%014d", nikCounter)
}

func todayISO() string { return time.Now().Format("2006-01-02") }

// isoWeekdayToday mengubah hari ini ke penomoran ISO (Senin = 1 ... Minggu = 7).
func isoWeekdayToday() int {
	day := int(time.Now().Weekday())
	if day == 0 {
		return 7
	}
	return day
}
