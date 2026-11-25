package database

import (
	"context"

	"gorm.io/gorm"
)

type txKey struct{}

// WithTx menyelipkan transaksi ke dalam context.
func WithTx(ctx context.Context, tx *gorm.DB) context.Context {
	return context.WithValue(ctx, txKey{}, tx)
}

// Conn memilih koneksi yang benar: transaksi aktif kalau ada, kalau tidak koneksi biasa.
// Dengan ini interface repository tetap bersih (tanpa parameter *gorm.DB) tapi service
// tetap bisa menjalankan beberapa repository dalam satu transaksi.
func Conn(ctx context.Context, fallback *gorm.DB) *gorm.DB {
	if tx, ok := ctx.Value(txKey{}).(*gorm.DB); ok && tx != nil {
		return tx.WithContext(ctx)
	}
	return fallback.WithContext(ctx)
}

// TxManager menjalankan sekumpulan operasi dalam satu transaksi database.
type TxManager interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
}

type gormTxManager struct{ db *gorm.DB }

func NewTxManager(db *gorm.DB) TxManager { return &gormTxManager{db: db} }

func (m *gormTxManager) Do(ctx context.Context, fn func(ctx context.Context) error) error {
	// Transaksi bersarang dihindari: kalau sudah di dalam transaksi, pakai yang sedang berjalan.
	if tx, ok := ctx.Value(txKey{}).(*gorm.DB); ok && tx != nil {
		return fn(ctx)
	}
	return m.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(WithTx(ctx, tx))
	})
}
