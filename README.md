# Medikita API

REST API pendaftaran pasien rawat jalan: registrasi pasien, booking jadwal dokter,
nomor antrian, dan rekam medis. Ditulis dengan **Go 1.24 + Fiber + GORM + PostgreSQL + Redis**,
disusun sebagai *modular monolith* dengan clean architecture.

Project ini bagian dari ekosistem **Medikita** (app pasien Flutter, app dokter Kotlin,
web admin React). `medikita-api` adalah backend Go yang berdiri sendiri — bisa dijalankan
tanpa service lain, cukup PostgreSQL dan Redis.

```
Pasien buka app  →  pilih poli & dokter  →  lihat sisa kuota  →  booking
                 →  dapat kode MDK-20261125-3F2A-007 + nomor antrian
                 →  datang, petugas scan kode (check-in)
                 →  dokter periksa  →  tulis rekam medis + resep  →  selesai
```

---

## Daftar isi

- [Yang sudah jalan](#yang-sudah-jalan)
- [Teknologi](#teknologi)
- [Arsitektur](#arsitektur)
- [Struktur folder](#struktur-folder)
- [Skema database](#skema-database)
- [Cara menjalankan](#cara-menjalankan)
- [Dokumentasi API](#dokumentasi-api)
- [Alur penting](#alur-penting)
- [Konfigurasi](#konfigurasi)
- [Testing](#testing)
- [Keputusan teknis](#keputusan-teknis)
- [Troubleshooting](#troubleshooting)

---

## Yang sudah jalan

| Modul | Isi |
| --- | --- |
| `auth` | Registrasi pasien, login semua role, refresh token, profil sendiri |
| `user`, `patient` | Akun login dan data demografi pasien (NIK, tanggal lahir, kontak) |
| `master` | Poliklinik, dokter, jadwal praktik, obat; cache Redis + ketersediaan kuota |
| `appointment` | Booking dengan kunci baris, nomor antrian, check-in, state machine status, papan antrian |
| `medicalrecord` | Rekam medis per kunjungan dan resep obat |

Pelengkap: migrasi SQL berurutan dengan checksum, seed data demo, OpenAPI 3 + Swagger UI,
rate limit, request id, log terstruktur, graceful shutdown, Dockerfile multi-stage, GitHub Actions.

**Angka pengujian:** 88 unit test dan 22 test integrasi, semuanya hijau; coverage gabungan **69,6%**.

---

## Teknologi

| Bagian | Pilihan | Versi |
| --- | --- | --- |
| Bahasa | Go | 1.24 |
| HTTP framework | Fiber | v2.52 |
| ORM | GORM + driver pgx | v1.31 |
| Database | PostgreSQL | 16 |
| Cache | Redis (go-redis) | 7 / v9 |
| Auth | golang-jwt (HS256) + bcrypt | v5 |
| Konfigurasi | Viper | v1.21 |
| Validasi | go-playground/validator | v10 |
| Log | zap | v1.28 |
| Test | testify | v1.12 |

---

## Arsitektur

Satu binary, banyak modul. Tiap modul punya lapisan yang sama dan hanya boleh
dipanggil dari atas ke bawah:

```
          HTTP (Fiber)
               │
   ┌───────────▼───────────┐
   │        handler        │  baca request, validasi, bentuk response
   └───────────┬───────────┘
   ┌───────────▼───────────┐
   │   service (usecase)   │  aturan bisnis: kuota, state machine, hak akses
   └───────────┬───────────┘
   ┌───────────▼───────────┐
   │  repository (interface)│  kontrak akses data
   └───────────┬───────────┘
   ┌───────────▼───────────┐
   │   GORM  →  PostgreSQL │
   └───────────────────────┘
```

Ketergantungan antar modul dibalik dengan interface kecil, supaya tidak ada import cycle:

```
appointment ──needs──> MedicalRecordChecker ◄──implements── medicalrecord
master      ──needs──> BookingCounter       ◄──implements── appointment (repository)
```

`appointment` tidak mengimpor `medicalrecord`; ia hanya butuh jawaban
"apakah rekam medis kunjungan ini sudah ada?". Arah import tetap satu arah
(`medicalrecord` → `appointment`), jadi aman.

Transaksi dibawa lewat `context`, bukan lewat parameter:

```go
err := s.tx.Do(ctx, func(ctx context.Context) error {
    schedule, err := s.master.LockSchedule(ctx, req.ScheduleID) // SELECT ... FOR UPDATE
    ...
    return s.repo.Create(ctx, appt)
})
```

`database.Conn(ctx, fallback)` memilih koneksi transaksi kalau ada di context.
Hasilnya interface repository tetap bersih tanpa `*gorm.DB`, tapi beberapa repository
berbeda tetap bisa berjalan dalam satu transaksi.

---

## Struktur folder

```
medikita-api/
├── cmd/api/main.go              # entry point: load config → wiring → listen → graceful shutdown
├── internal/
│   ├── config/                  # Viper: default → file .env → env var
│   ├── logger/                  # zap (console warna di local, JSON di server)
│   ├── database/
│   │   ├── postgres.go          # koneksi + connection pool
│   │   ├── redis.go             # interface Cache + NoopCache
│   │   ├── migrate.go           # runner migrasi SQL + checksum
│   │   └── tx.go                # TxManager, transaksi lewat context
│   ├── httpx/                   # amplop response, AppError, validator, paginasi
│   ├── security/                # bcrypt + JWT (access & refresh)
│   ├── model/                   # Base (UUID, timestamps), ClockTime, helper tanggal
│   ├── middleware/              # Authenticate, RequireRole, ErrorHandler, RequestLogger
│   ├── module/
│   │   ├── user/                # entity + repository
│   │   ├── patient/             # entity + repository
│   │   ├── auth/                # dto, service, handler
│   │   ├── master/              # poliklinik, dokter, jadwal, obat (+cache)
│   │   ├── appointment/         # booking, antrian, status
│   │   └── medicalrecord/       # rekam medis + resep
│   └── server/                  # wiring semua modul, daftar rute, Swagger UI
├── migrations/
│   ├── 0001_init.sql            # 10 tabel + index
│   └── 0002_seed_demo.sql       # akun & data contoh
├── docs/
│   ├── openapi.yaml             # kontrak API (ditulis tangan, di-embed ke binary)
│   └── interview/               # bahan interview per modul
├── test/integration/            # test end-to-end dengan Postgres & Redis asli
├── Dockerfile  docker-compose.yml  Makefile  .env.example
└── .github/workflows/ci.yml
```

---

## Skema database

```mermaid
erDiagram
    users ||--o| patients : "profil"
    users ||--o| doctors : "profil"
    polyclinics ||--o{ doctors : "menaungi"
    doctors ||--o{ doctor_schedules : "punya"
    doctor_schedules ||--o{ appointments : "slot"
    patients ||--o{ appointments : "booking"
    appointments ||--o| medical_records : "hasil periksa"
    medical_records ||--o| prescriptions : "resep"
    prescriptions ||--o{ prescription_items : "butir obat"
    medicines ||--o{ prescription_items : "dipakai"

    users {
        uuid id PK
        varchar email UK
        varchar password_hash
        varchar role "PATIENT|DOCTOR|ADMIN"
        boolean is_active
    }
    patients {
        uuid id PK
        uuid user_id FK
        varchar nik UK "16 digit"
        varchar name
        date birth_date
        varchar gender
    }
    doctors {
        uuid id PK
        uuid user_id FK
        uuid polyclinic_id FK
        varchar name
        varchar specialization
        varchar str_number
        boolean is_active
    }
    doctor_schedules {
        uuid id PK
        uuid doctor_id FK
        int day_of_week "1=Senin..7=Minggu"
        time start_time
        time end_time
        int quota
        boolean is_active
    }
    appointments {
        uuid id PK
        varchar code UK "MDK-20261125-3F2A-007"
        uuid patient_id FK
        uuid schedule_id FK
        date appointment_date
        int queue_no
        varchar status
        varchar idempotency_key
    }
    medical_records {
        uuid id PK
        uuid appointment_id UK
        text anamnesis
        varchar diagnosis
        varchar icd10_code
    }
```

Yang penting di skema ini:

- **Primary key UUID** (`gen_random_uuid()` dari `pgcrypto`), bukan serial — id tidak bisa ditebak dan aman digabung antar environment.
- **Soft delete** (`deleted_at`) dengan **partial unique index** `WHERE deleted_at IS NULL`, supaya email/NIK yang sudah dihapus bisa dipakai lagi tanpa melanggar keunikan.
- `uq_appointments_slot_queue (schedule_id, appointment_date, queue_no)` — dua pasien tidak mungkin punya nomor antrian sama di satu slot, dijaga database, bukan hanya kode.
- `uq_appointments_patient_slot ... WHERE status <> 'CANCELLED'` — satu pasien satu booking per slot, tapi setelah dibatalkan boleh booking lagi.
- `uq_appointments_idempotency (patient_id, idempotency_key) WHERE idempotency_key IS NOT NULL` — request ulang dari klien yang sinyalnya jelek tidak menghasilkan dua booking.

---

## Cara menjalankan

### Pilihan A — Docker (paling cepat, tidak perlu install Go)

```bash
cp .env.example .env
# buka .env, ganti JWT_SECRET dengan nilai acak minimal 32 karakter:
#   openssl rand -base64 48
docker compose up -d --build
```

Cek:

```bash
curl http://localhost:8080/healthz
# {"success":true,"message":"Service hidup","data":{"status":"UP","service":"medikita-api","env":"local"}}
```

Buka dokumentasi interaktif: <http://localhost:8080/docs>

Matikan: `docker compose down` (tambahkan `-v` kalau mau sekaligus menghapus data database).

### Pilihan B — Go lokal

Prasyarat: Go 1.24+, PostgreSQL 16, Redis 7.

```bash
# 1. siapkan database
createdb -U postgres medikita
psql -U postgres -c "CREATE ROLE medikita LOGIN PASSWORD 'medikita';"
psql -U postgres -c "GRANT ALL ON DATABASE medikita TO medikita;"

# 2. siapkan konfigurasi
cp .env.example .env     # isi DB_PASSWORD dan JWT_SECRET

# 3. ambil dependensi
go mod download

# 4. jalankan (migrasi dan seed otomatis saat start)
make run
# atau: go run ./cmd/api -env .env
```

Output yang diharapkan:

```
INFO  menjalankan migrasi   {"file": "0001_init.sql"}
INFO  menjalankan migrasi   {"file": "0002_seed_demo.sql"}
INFO  medikita-api siap menerima request  {"addr": ":8080", "env": "local"}
```

Mau menjalankan migrasi saja tanpa menyalakan server:

```bash
make migrate     # go run ./cmd/api -env .env -migrate-only
```

Tanpa Redis? Set `REDIS_ENABLED=false`; aplikasi memakai cache kosong dan tetap jalan.

### Coba pakai (akun demo)

Tersedia kalau `DB_SEED_DEMO=true`. Password semuanya `Demo12345!`.

| Email | Role |
| --- | --- |
| `admin@demo.id` | ADMIN (petugas) |
| `dokter@demo.id` | DOCTOR (dr. Sari Dewi, Poli Anak, Sen–Sab 08:00–12:00, kuota 20) |
| `dokter.anak@demo.id` | DOCTOR (dr. Bima, Sen/Rab/Jum 14:00–17:00, kuota 10) |
| `dokter.gigi@demo.id` | DOCTOR (drg. Nadia, Sel/Kam 09:00–12:00, kuota 8) |
| `pasien@demo.id` | PATIENT (Budi Santoso) |

```bash
# login pasien
TOKEN=$(curl -s -X POST http://localhost:8080/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"pasien@demo.id","password":"Demo12345!"}' \
  | python3 -c 'import sys,json;print(json.load(sys.stdin)["data"]["accessToken"])')

# daftar dokter
curl -s http://localhost:8080/api/v1/doctors -H "Authorization: Bearer $TOKEN"

# sisa kuota jadwal seorang dokter hari ini
curl -s "http://localhost:8080/api/v1/doctors/<DOCTOR_ID>/schedules?date=$(date +%F)" \
  -H "Authorization: Bearer $TOKEN"

# booking
curl -s -X POST http://localhost:8080/api/v1/appointments \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d "{\"scheduleId\":\"<SCHEDULE_ID>\",\"date\":\"$(date +%F)\",\"complaint\":\"Demam 2 hari\"}"

# papan antrian
curl -s "http://localhost:8080/api/v1/schedules/<SCHEDULE_ID>/queue" \
  -H "Authorization: Bearer $TOKEN"
```

---

## Dokumentasi API

- Swagger UI: `GET /docs`
- Spesifikasi mentah: `GET /openapi.yaml` (sumbernya `docs/openapi.yaml`, di-*embed* ke binary)

Semua endpoint memakai amplop yang sama:

```json
{
  "success": true,
  "message": "Booking berhasil",
  "data": { "code": "MDK-20261125-3F2A-007", "queueNo": 7, "status": "BOOKED" },
  "meta": null
}
```

Saat gagal:

```json
{
  "success": false,
  "message": "Kuota jadwal ini sudah penuh",
  "errors": [{ "code": "QUOTA_FULL", "message": "Kuota jadwal ini sudah penuh" }]
}
```

Kode bisnis dan status HTTP-nya:

| Kode | HTTP | Arti |
| --- | --- | --- |
| `VALIDATION_ERROR` | 400 | Isian tidak valid (`errors[]` berisi per-field) |
| `UNAUTHORIZED` | 401 | Token tidak ada, kedaluwarsa, atau salah jenis |
| `FORBIDDEN` | 403 | Role tidak berhak, atau data milik orang lain |
| `NOT_FOUND` | 404 | Data tidak ditemukan |
| `CONFLICT` | 409 | Email/NIK ganda, jadwal bentrok, jadwal tutup |
| `QUOTA_FULL` | 409 | Kuota slot habis |
| `DUPLICATE_BOOKING` | 409 | Sudah punya booking aktif di slot yang sama |
| `INVALID_STATUS_TRANSITION` | 409 | Perpindahan status tidak diizinkan |
| `SCHEDULE_DATE_MISMATCH` | 422 | Dokter tidak praktik pada hari itu / kode bukan untuk hari ini |
| `DATE_IN_PAST` | 422 | Tanggal kunjungan sudah lewat |
| `TOO_MANY_REQUESTS` | 429 | Melewati rate limit |
| `INTERNAL_ERROR` | 500 | Bug; detail hanya masuk log, tidak dikirim ke klien |

### Ringkasan endpoint

| Method | Path | Role |
| --- | --- | --- |
| GET | `/healthz`, `/readyz` | publik |
| POST | `/api/v1/auth/register` | publik |
| POST | `/api/v1/auth/login`, `/api/v1/auth/refresh` | publik |
| GET/PUT | `/api/v1/me` | login (PUT: pasien) |
| GET | `/api/v1/polyclinics`, `/api/v1/doctors`, `/api/v1/doctors/{id}` | login |
| GET | `/api/v1/doctors/{id}/schedules?date=` | login |
| GET | `/api/v1/schedules/{id}/queue?date=` | login |
| POST | `/api/v1/appointments` | PATIENT |
| GET | `/api/v1/appointments/me` | PATIENT |
| PATCH | `/api/v1/appointments/{id}/cancel` | PATIENT |
| GET | `/api/v1/appointments/{id}` | pemilik / dokternya / ADMIN |
| GET | `/api/v1/doctor/appointments?date=` | DOCTOR |
| PATCH | `/api/v1/doctor/appointments/{id}/status` | DOCTOR |
| POST | `/api/v1/doctor/appointments/{id}/medical-record` | DOCTOR |
| POST | `/api/v1/doctor/appointments/{id}/prescription` | DOCTOR |
| GET | `/api/v1/medical-records/{id}` | pemilik / dokternya / ADMIN |
| GET | `/api/v1/medicines?q=` | DOCTOR, ADMIN |
| GET | `/api/v1/admin/appointments?date=&doctorId=` | ADMIN |
| POST | `/api/v1/admin/check-in` | ADMIN |
| GET/POST/PUT/DELETE | `/api/v1/admin/doctors[/{id}]` | ADMIN |
| GET/POST/PUT/DELETE | `/api/v1/admin/schedules[/{id}]` | ADMIN |

---

## Alur penting

### Autentikasi

```mermaid
sequenceDiagram
    participant App
    participant API
    participant DB
    App->>API: POST /auth/login {email, password}
    API->>DB: cari user by lower(email)
    alt email tidak ada
        API->>API: bcrypt.Compare terhadap hash dummy
        API-->>App: 401 "Email atau password salah"
    else email ada
        API->>API: bcrypt.Compare(hash, password)
        alt cocok
            API-->>App: 200 accessToken (15m) + refreshToken (7 hari)
        else tidak cocok
            API-->>App: 401 "Email atau password salah"
        end
    end
    App->>API: GET /me (Bearer accessToken)
    API-->>App: 200 profil sesuai role
```

Email tak terdaftar tetap melewati satu `bcrypt.Compare` dan membalas pesan yang sama,
jadi selisih waktu respons tidak bisa dipakai menebak email mana yang terdaftar.
Access token dan refresh token dibedakan lewat klaim `typ`, jadi refresh token tidak
bisa dipakai memanggil endpoint biasa dan sebaliknya.

### Booking tanpa tabrakan nomor antrian

```mermaid
sequenceDiagram
    participant A as Pasien A
    participant B as Pasien B
    participant API
    participant PG as PostgreSQL
    A->>API: POST /appointments (slot X)
    B->>API: POST /appointments (slot X)
    API->>PG: BEGIN (A)
    API->>PG: SELECT ... FOR UPDATE jadwal X
    Note over PG: baris jadwal X terkunci
    API->>PG: BEGIN (B)
    API->>PG: SELECT ... FOR UPDATE jadwal X
    Note over PG: transaksi B menunggu
    API->>PG: hitung kuota, MAX(queue_no) → 1
    API->>PG: INSERT antrian no 1
    API->>PG: COMMIT (A)
    Note over PG: kunci dilepas, B lanjut
    API->>PG: hitung kuota, MAX(queue_no) → 2
    API->>PG: INSERT antrian no 2 (atau 409 QUOTA_FULL)
    API->>PG: COMMIT (B)
```

Tiga lapis pertahanan: penguncian baris jadwal (`FOR UPDATE`), unique index
`(schedule_id, appointment_date, queue_no)` di database, dan pemeriksaan duplikat per pasien.
Test `TestBookingSerentakKuotaSatu` menembak 10 request serentak ke slot berkuota 1 —
hasilnya tepat 1 sukses, 9 `QUOTA_FULL`.

### Status kunjungan

```mermaid
stateDiagram-v2
    [*] --> BOOKED: pasien booking
    BOOKED --> CHECKED_IN: petugas scan kode
    BOOKED --> CANCELLED: pasien batalkan sendiri
    CHECKED_IN --> IN_PROGRESS: dokter mulai periksa
    CHECKED_IN --> CANCELLED: petugas batalkan
    IN_PROGRESS --> DONE: rekam medis sudah ditulis
    DONE --> [*]
    CANCELLED --> [*]
```

Aturannya ditulis sebagai data (`map[Status][]Status`), bukan rangkaian `if`,
jadi mudah dibaca saat review dan mudah dites. `DONE` ditolak kalau rekam medis
kunjungan itu belum ada.

---

## Konfigurasi

Urutan prioritas: **environment variable → file `.env` → default**. Daftar lengkapnya
ada di [`.env.example`](.env.example); yang paling sering diubah:

| Variabel | Default | Catatan |
| --- | --- | --- |
| `APP_ENV` | `local` | `local` \| `dev` \| `qa` \| `prod`; selain `local` wajib `DB_PASSWORD` |
| `HTTP_PORT` | `8080` | |
| `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME` | localhost:5432 / medikita | |
| `DB_AUTO_MIGRATE` | `true` | `false` kalau migrasi dijalankan sebagai job terpisah |
| `DB_SEED_DEMO` | `true` | **matikan di produksi** |
| `REDIS_ENABLED` | `true` | `false` = jalan tanpa cache |
| `JWT_SECRET` | *(kosong)* | **wajib, minimal 32 karakter**; aplikasi menolak start kalau kurang |
| `JWT_ACCESS_TTL` / `JWT_REFRESH_TTL` | `15m` / `168h` | |
| `HTTP_RATE_LIMIT_MAX` / `_WINDOW` | `120` / `1m` | per IP |

Konfigurasi berbahaya ditolak **saat start**, bukan saat request pertama: secret pendek,
password database kosong di luar `local`, dan port di luar rentang.

---

## Testing

```bash
make test               # unit test + race detector, tanpa database
make test-integration   # end-to-end, butuh PostgreSQL + Redis hidup
make test-all           # dua-duanya
make cover              # laporan coverage gabungan → coverage.html
make lint               # golangci-lint
```

Hasil terakhir di mesin pengembangan:

```
ok  internal/config                   88 unit test, semua lulus
ok  internal/httpx
ok  internal/model
ok  internal/module/appointment
ok  internal/security
ok  test/integration                  22 test integrasi, 15,8s
total coverage (unit + integrasi)     69,6%
```

**Unit test** memakai fake repository in-memory yang ditulis tangan (bukan generator mock),
dan jam sistem yang dipaku lewat `WithClock`, jadi aturan "tanggal sudah lewat" bisa diuji
tanpa menunggu hari berganti.

**Test integrasi** (`-tags=integration`) membuat skema dari nol, menjalankan migrasi,
lalu menembak API lewat `app.Test()` — termasuk dua test konkurensi yang membuktikan
penguncian baris jadwal benar-benar bekerja:

```bash
# siapkan database test
createdb -U medikita medikita_test
make test-integration
```

Tiga bug ditemukan oleh test ini dan sudah diperbaiki: `Group("")` dengan middleware role
yang ternyata menempel ke seluruh `/api/v1`, urutan rute `/appointments/me` vs
`/appointments/:id`, dan path `embed.FS` yang tidak boleh berawalan `./`.

---

## Keputusan teknis

**1. Modular monolith, bukan microservice.** Satu binary, satu database, modul dipisah
per domain dengan batas yang jelas. Sebuah rumah sakit dengan puluhan dokter tidak butuh
service terpisah, tapi tetap butuh kode yang tidak saling tumpang tindih. Kalau nanti satu
modul perlu dipisah, batasnya sudah ada.

**2. Fiber, bukan net/http polos atau Gin.** Fiber memberi router, middleware siap pakai
(request id, recover, compress, CORS, rate limit), dan API yang ringkas. Konsekuensinya:
Fiber memakai `fasthttp`, jadi tidak semua library `net/http` bisa dipakai langsung —
trade-off yang diterima karena yang dibutuhkan sudah tersedia.

**3. GORM dengan SQL mentah di tempat yang kritis.** GORM menghemat banyak kode CRUD,
tapi untuk kuota dan nomor antrian dipakai `clause.Locking{Strength: "UPDATE"}` dan
`MAX(queue_no)` eksplisit — bagian yang menentukan benar atau tidaknya sistem tidak
diserahkan ke abstraksi.

**4. Migrasi SQL sendiri, bukan AutoMigrate.** `AutoMigrate` tidak bisa membuat partial
unique index dan tidak punya riwayat. Runner sendiri (±80 baris) menjalankan file SQL
berurutan, mencatat di `schema_migrations`, dan **menolak file yang sudah dijalankan tapi
isinya berubah** — perubahan skema harus jadi file baru, seperti Flyway.

**5. OpenAPI ditulis tangan, bukan digenerate dari anotasi.** Kontrak yang ditulis lebih
dulu memaksa memikirkan bentuk response sebelum menulis handler, bebas dari *clutter*
komentar `// @Summary ...` di kode, dan bisa dibaca klien mobile sebelum backend selesai.
Risikonya spesifikasi bisa tertinggal dari kode, jadi test integrasi memverifikasi
`/openapi.yaml` tetap tersaji dan status response yang penting sesuai.

**6. Error bisnis sebagai tipe, bukan string.** `httpx.AppError` membawa kode bisnis,
pesan siap tampil, dan error asli. Satu `ErrorHandler` memetakan kode → status HTTP;
error yang bukan `AppError` dianggap bug: masuk log lengkap dengan request id, tapi
klien hanya menerima `INTERNAL_ERROR` tanpa detail internal.

**7. Cache dibungkus interface.** `database.Cache` punya dua implementasi: Redis dan
`NoopCache`. Dengan begitu `REDIS_ENABLED=false` bukan jalur kode berbeda, hanya
implementasi berbeda — unit test pun tidak perlu Redis.

Bahan interview per modul (keputusan, alternatif yang ditolak, bug yang umum, dan
soal-jawab) ada di [`docs/interview/`](docs/interview/).

---

## Troubleshooting

| Gejala | Penyebab | Solusi |
| --- | --- | --- |
| `JWT_SECRET wajib diisi minimal 32 karakter` | Secret kosong atau terlalu pendek | `openssl rand -base64 48`, masukkan ke `.env` |
| `DB_PASSWORD wajib diisi di environment dev` | `APP_ENV` bukan `local` tapi password kosong | Isi `DB_PASSWORD`, atau set `APP_ENV=local` |
| `connect: connection refused` saat start | PostgreSQL/Redis belum hidup | `docker compose up -d postgres redis`, atau nyalakan service lokal |
| `migrasi 0001_init.sql sudah dijalankan tapi isinya berubah` | File migrasi lama diedit | Kembalikan file itu, taruh perubahan di file migrasi baru |
| 401 padahal baru login | Access token kedaluwarsa (15 menit) | Panggil `POST /auth/refresh` |
| 403 di endpoint `/admin/...` | Login dengan akun pasien/dokter | Pakai `admin@demo.id` |
| 409 `DUPLICATE_BOOKING` | Sudah ada booking aktif di slot yang sama | Batalkan yang lama, atau pilih slot lain |
| 422 `SCHEDULE_DATE_MISMATCH` | Tanggal tidak sesuai hari praktik dokter | Cek `dayOfWeek` jadwal (1=Senin … 7=Minggu) |
| Sisa kuota tampak tidak berubah | Cache belum dibersihkan | Data acuan membersihkan cache otomatis; cek `REDIS_ENABLED` dan log |
| Test integrasi gagal `database "medikita_test" does not exist` | Database test belum dibuat | `createdb -U medikita medikita_test` |

---

## Lisensi

MIT. Dibuat oleh [Auldy Ansah](https://github.com/aulansah) sebagai bagian dari portofolio Medikita.
