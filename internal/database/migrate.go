package database

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"path"
	"sort"
	"strings"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// Migrator menjalankan file SQL di folder migrations secara berurutan, sekali saja,
// dan mencatatnya di tabel schema_migrations (pola Flyway, tanpa dependency tambahan).
type Migrator struct {
	db    *gorm.DB
	files embed.FS
	dir   string
	log   *zap.Logger
}

func NewMigrator(db *gorm.DB, files embed.FS, dir string, log *zap.Logger) *Migrator {
	return &Migrator{db: db, files: files, dir: dir, log: log}
}

const createMigrationsTable = `
CREATE TABLE IF NOT EXISTS schema_migrations (
	version    VARCHAR(100) PRIMARY KEY,
	checksum   VARCHAR(64)  NOT NULL,
	applied_at TIMESTAMPTZ  NOT NULL DEFAULT now()
)`

type migrationRow struct {
	Version  string
	Checksum string
}

func (m *Migrator) Up() error {
	if err := m.db.Exec(createMigrationsTable).Error; err != nil {
		return fmt.Errorf("buat tabel schema_migrations: %w", err)
	}
	entries, err := m.files.ReadDir(m.dir)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	var appliedRows []migrationRow
	if err := m.db.Table("schema_migrations").Find(&appliedRows).Error; err != nil {
		return err
	}
	applied := make(map[string]string, len(appliedRows))
	for _, r := range appliedRows {
		applied[r.Version] = r.Checksum
	}

	for _, name := range names {
		content, err := m.files.ReadFile(path.Join(m.dir, name))
		if err != nil {
			return err
		}
		sum := sha256.Sum256(content)
		checksum := hex.EncodeToString(sum[:])
		if old, ok := applied[name]; ok {
			// File yang sudah jalan tidak boleh diubah: perubahan skema = file baru.
			if old != checksum {
				return fmt.Errorf("migrasi %s sudah dijalankan tapi isinya berubah (checksum beda); buat file migrasi baru", name)
			}
			continue
		}
		m.log.Info("menjalankan migrasi", zap.String("file", name))
		err = m.db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Exec(string(content)).Error; err != nil {
				return err
			}
			return tx.Exec("INSERT INTO schema_migrations (version, checksum) VALUES (?, ?)", name, checksum).Error
		})
		if err != nil {
			return fmt.Errorf("migrasi %s gagal: %w", name, err)
		}
	}
	return nil
}
