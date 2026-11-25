// Package database menyiapkan koneksi PostgreSQL (GORM) dan Redis, plus runner migrasi SQL.
package database

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/aulansah/medikita-api/internal/config"
)

// NewPostgres membuka koneksi dan memastikan server benar-benar menjawab (ping),
// supaya container gagal cepat kalau DB belum siap.
func NewPostgres(cfg config.DatabaseConfig, appEnv string, log *zap.Logger) (*gorm.DB, error) {
	level := gormlogger.Warn
	if appEnv == "local" {
		level = gormlogger.Info
	}
	db, err := gorm.Open(postgres.Open(cfg.DSN()), &gorm.Config{
		Logger:                 gormlogger.New(zap.NewStdLog(log), gormlogger.Config{SlowThreshold: 300 * time.Millisecond, LogLevel: level, IgnoreRecordNotFoundError: true}),
		SkipDefaultTransaction: true, // transaksi diatur eksplisit di service yang butuh
		TranslateError:         true, // ubah error driver jadi gorm.ErrDuplicatedKey dkk
		NowFunc:                func() time.Time { return time.Now().UTC() },
	})
	if err != nil {
		return nil, fmt.Errorf("buka koneksi postgres: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(cfg.ConnMaxLifetime)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("ping postgres %s:%d: %w", cfg.Host, cfg.Port, err)
	}
	return db, nil
}

func ClosePostgres(db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}
