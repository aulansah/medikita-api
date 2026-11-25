# PROGRESS — medikita-api

Status: **selesai dan bisa dijalankan**. Terakhir diperbarui 25 November 2026.

Verifikasi terakhir di mesin pengembangan:

```
go build ./...                           OK
go vet ./...                             OK
golangci-lint run                        0 issues
go test -race ./...                      88 test, semua lulus
go test -tags=integration ./test/...     22 test, semua lulus (15,8s)
coverage gabungan (unit + integrasi)     69,6%
docker compose config                    valid
```

## Fondasi

- [x] `go.mod` modul `github.com/aulansah/medikita-api` (Go 1.24), 11 dependensi langsung
- [x] Konfigurasi Viper: default → file `.env` → environment variable, divalidasi saat start
- [x] Logger zap (console berwarna di `local`, JSON di server)
- [x] Koneksi PostgreSQL + connection pool, `TranslateError`, waktu UTC
- [x] Cache Redis dibungkus interface `Cache` + `NoopCache` (`REDIS_ENABLED=false`)
- [x] Runner migrasi SQL berurutan dengan checksum SHA-256 di `schema_migrations`
- [x] `TxManager` — transaksi dibawa lewat `context`, interface repository tetap bersih
- [x] `httpx`: amplop response, `AppError` + kode bisnis, validator berpesan Indonesia, paginasi
- [x] `security`: bcrypt cost 12, JWT HS256 dengan klaim `typ` (access vs refresh)
- [x] `model`: `Base` (UUID + timestamps + soft delete), `ClockTime` untuk kolom TIME
- [x] Middleware: `Authenticate`, `RequireRole`, `ErrorHandler`, `RequestLogger`, request id, recover, compress, CORS, rate limit
- [x] Wiring manual di `server.New` + daftar rute terkelompok per role
- [x] `main.go`: flag `-env` dan `-migrate-only`, graceful shutdown pada SIGINT/SIGTERM

## Database

- [x] `0001_init.sql` — 10 tabel, UUID primary key, partial unique index `WHERE deleted_at IS NULL`
- [x] `0002_seed_demo.sql` — 5 akun demo, 4 poliklinik, 3 dokter + jadwal, 1 pasien, 10 obat
- [x] Unique index pengaman: `(schedule_id, appointment_date, queue_no)`, satu booking aktif per pasien per slot, kunci idempotency

## Modul

- [x] `user` — entity + repository (cari by `lower(email)`)
- [x] `patient` — entity + repository, `Age()`, cek NIK ganda
- [x] `auth` — register (user + pasien satu transaksi), login tahan timing attack, refresh rotation, `/me`, ubah profil
- [x] `master` — poliklinik, dokter, jadwal (cek bentrok jam), obat; cache Redis + invalidasi per prefix; ketersediaan kuota per tanggal
- [x] `appointment` — booking dengan `SELECT ... FOR UPDATE`, nomor antrian, idempotency, state machine status, cancel, check-in by kode, papan antrian
- [x] `medicalrecord` — rekam medis per kunjungan (wajib status `IN_PROGRESS`) + resep obat

## Test

- [x] Unit: state machine & `BuildCode`, aturan booking dengan fake repository, JWT (kedaluwarsa, salah secret/issuer/jenis, `alg=none`), bcrypt, `ClockTime`, validator, paginasi, konfigurasi
- [x] Integrasi: alur lengkap booking → check-in → periksa → rekam medis → resep → selesai
- [x] Integrasi: 10 request serentak ke slot berkuota 1 → tepat 1 sukses, 9 `QUOTA_FULL`
- [x] Integrasi: 8 booking serentak → nomor antrian 1..8 tanpa duplikat
- [x] Integrasi: hak akses per role, idempotency, jadwal bentrok, tanggal lewat, dokter nonaktif

## DevOps & dokumen

- [x] `Dockerfile` multi-stage (binary statis, user non-root, HEALTHCHECK)
- [x] `docker-compose.yml` — api + postgres + redis dengan healthcheck dan `depends_on: service_healthy`
- [x] `Makefile` (`run`, `test`, `test-integration`, `cover`, `lint`, `up`, `down`, `migrate`)
- [x] `.env.example`, `.gitignore`, `.dockerignore`, `.golangci.yml`
- [x] GitHub Actions: lint + unit test, test integrasi dengan service Postgres/Redis, build image
- [x] `docs/openapi.yaml` (27 path, 20 schema) di-embed ke binary; Swagger UI di `/docs`
- [x] `README.md` — arsitektur, ERD, alur, endpoint, konfigurasi, testing, troubleshooting
- [x] `docs/interview/` — bahan interview per modul

## Bug yang ditemukan test dan sudah diperbaiki

| Bug | Akibat | Perbaikan |
| --- | --- | --- |
| `v1.Group("", authed, RequireRole(PATIENT))` | Middleware pasien menempel ke seluruh `/api/v1`; semua endpoint dokter & admin membalas 403 | Role dipasang per rute, bukan lewat group berawalan kosong |
| `/appointments/:appointmentId` didaftarkan sebelum `/appointments/me` | `GET /appointments/me` tertangkap rute `:appointmentId` → UUID tidak valid | Rute statis didaftarkan lebih dulu |
| `m.files.ReadFile(m.dir + "/" + name)` | `embed.FS` menolak path berawalan `./`; migrasi gagal total | Pakai `path.Join` |
| File `.env` dibaca Viper dengan key `JWT_SECRET`, tapi dicari sebagai `jwt.secret` | Isi `.env` diabaikan diam-diam; `-env` tidak berefek | Pembaca `.env` sendiri, dipetakan ke key Viper; env var tetap menang |
| `switch err { case ... }` di middleware auth | Error yang dibungkus tidak terdeteksi | `errors.Is` |

## Belum dikerjakan (ide lanjutan)

- [ ] Notifikasi pengingat kunjungan (butuh service terpisah atau cron)
- [ ] Riwayat perubahan status (audit trail) per kunjungan
- [ ] Laporan kunjungan per poliklinik untuk admin
- [ ] Metrics Prometheus + tracing OpenTelemetry
- [ ] Deploy ke server DEV (reuse workflow Medikita yang sudah ada)
