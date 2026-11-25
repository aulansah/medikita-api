// Package migrations menyimpan file SQL migrasi sebagai embed, supaya binary tunggal
// bisa menjalankan migrasinya sendiri tanpa menyalin file apa pun ke server.
package migrations

import "embed"

//go:embed *.sql
var Files embed.FS

// Dir adalah folder di dalam embed.FS yang berisi file SQL.
const Dir = "."
