# 06 — Testing & DevOps

## Keputusan

**Dua lapis test dengan tugas berbeda.** Unit test menguji aturan bisnis dengan fake
repository in-memory, cepat (< 1 detik) dan tidak butuh infrastruktur. Test integrasi
menguji rantai lengkap — token, middleware, routing, transaksi, SQL — dengan PostgreSQL dan
Redis asli. Dipisah dengan build tag `//go:build integration`, jadi `go test ./...` tetap
cepat dan tetap bisa jalan di mesin tanpa database.

**Fake ditulis tangan, bukan hasil generator mock.** `fakeRepo` menyimpan data di slice dan
benar-benar meniru perilakunya (`MaxQueueNo` ikut menghitung yang dibatalkan, seperti query
aslinya). Hasilnya test berbunyi seperti skenario, bukan seperti daftar
`EXPECT().Times(1)` — dan tidak ada langkah `go generate` sebelum test bisa jalan.

**Jam sistem bisa diganti.** Service menyimpan `now func() time.Time` dan `WithClock()`
menggantinya; di unit test jam dipaku ke Rabu 25 November 2026 09:30 UTC. Tanpa ini, aturan
"tanggal sudah lewat" dan "kode bukan untuk hari ini" tidak bisa diuji dengan andal.

**Test konkurensi sungguhan.** Dua test menembak request serentak lewat goroutine:
10 pasien ke slot berkuota 1 (harus tepat 1 sukses) dan 8 pasien ke slot berkuota 8
(nomor 1..8 tanpa duplikat). Ini satu-satunya cara membuktikan penguncian baris bekerja.
Catatan teknis: `require`/`assert` hanya boleh dipanggil dari goroutine test utama, jadi
goroutine hanya mengumpulkan hasil dan pemeriksaannya dilakukan setelah semuanya selesai.

**Skema test dibuat ulang dari nol setiap run.** `TestMain` menjalankan
`DROP SCHEMA public CASCADE; CREATE SCHEMA public;` lalu migrasi — jadi test selalu berjalan
di atas skema yang persis sama dengan yang akan dibuat di server.

**Dockerfile multi-stage, binary statis, user non-root.** Tahap build memakai
`golang:1.24-alpine`; tahap runtime hanya `alpine` + ca-certificates + tzdata + binary.
`CGO_ENABLED=0` dan `-ldflags="-s -w"` membuat binary statis dan lebih kecil. Prosesnya
jalan sebagai user `medikita` (uid 10001), ada `HEALTHCHECK` ke `/healthz`.

**Compose dengan healthcheck, bukan `depends_on` biasa.** API baru start setelah
`pg_isready` dan `redis-cli ping` berhasil — bukan sekadar setelah containernya hidup.

**CI tiga tahap.** `quality` (format, vet, golangci-lint, unit test + race detector),
`integration` (dengan service PostgreSQL dan Redis, plus laporan coverage), `docker`
(build image, hanya kalau dua tahap sebelumnya lulus).

**Liveness dan readiness dipisah.** `/healthz` tidak menyentuh dependensi (proses hidup),
`/readyz` memeriksa PostgreSQL dan Redis lalu membalas 503 kalau database mati.

## Alternatif yang ditolak

| Alternatif | Kenapa tidak dipakai |
| --- | --- |
| mockery / gomock | Satu interface dipakai satu service; generator menambah langkah build dan test-nya jadi daftar ekspektasi, bukan skenario |
| SQLite in-memory untuk "test integrasi" | Tidak punya `SELECT ... FOR UPDATE` yang sama, tidak punya partial index, dan tidak punya `gen_random_uuid()` — justru fitur yang mau diuji |
| Testcontainers | Bagus, tapi butuh Docker di mesin pengembang dan menambah waktu start. GitHub Actions sudah menyediakan service container, dan di lokal cukup Postgres yang memang sudah terpasang |
| Satu database test per test | Lambat. Yang dipakai: satu skema bersih per run, dan setiap test membuat dokter, jadwal, serta pasiennya sendiri dengan email/NIK unik supaya tidak saling mengganggu |
| `sleep` untuk menunggu database di CI | Rapuh. Dipakai healthcheck + `--health-retries` |
| Image `golang` untuk runtime | ~800 MB dan membawa compiler ke produksi. Alpine + binary statis ~20 MB |
| `latest` sebagai tag image | Tidak bisa dilacak dan tidak bisa di-rollback; dipakai `VERSION` dari `git describe` |
| Coverage sebagai target angka | Mengejar persentase mendorong test yang menyentuh baris tanpa memeriksa perilaku. Yang saya kejar: setiap aturan bisnis punya test, dan jalur kritis punya test integrasi |

## Bug yang umum di area ini

1. **`require`/`assert` dipanggil dari goroutine.** `t.FailNow()` hanya sah dari goroutine
   test utama; dari goroutine lain perilakunya tidak terdefinisi dan kegagalannya bisa
   hilang. Di sini goroutine memakai helper `send()` yang tidak menyentuh `*testing.T`.
2. **Test yang bergantung pada data test lain.** Membuat urutan jadi penting dan
   `-run` satu test jadi gagal. Tiap test di sini menyiapkan datanya sendiri.
3. **Test yang bergantung pada hari dijalankan.** Jadwal dibuat untuk `dayOfWeek` hari ini
   yang dihitung saat runtime, jadi test lulus hari apa pun — dan unit test memakai jam
   yang dipaku.
4. **Rate limiter memblokir test sendiri.** Test konkurensi menembak belasan request dari
   satu IP. Di test, `HTTP_RATE_LIMIT_MAX` dinaikkan; kalau tidak, kegagalannya 429 dan
   terlihat seperti bug aplikasi.
5. **Test lulus tapi aplikasi tidak jalan.** Terjadi di project ini: tiga bug (middleware
   role menempel ke seluruh `/api/v1`, urutan rute `/appointments/me`, path `embed.FS`)
   tidak mungkin tertangkap unit test karena semuanya di lapisan perakitan.
6. **Migrasi tidak teruji.** Kalau test memakai `AutoMigrate` sementara produksi memakai
   file SQL, dua skema bisa berbeda tanpa ada yang tahu. Di sini test integrasi menjalankan
   file migrasi yang sama.
7. **Secret ikut ke image.** Dicegah `.dockerignore` yang mengecualikan `.env`, dan compose
   yang menolak start kalau `JWT_SECRET` belum diisi (`${JWT_SECRET:?...}`).
8. **Container jalan sebagai root.** Default kalau tidak diatur; di sini ada `USER medikita`.

## Soal-jawab

**1. Apa bedanya unit test dan test integrasi di project ini, dan apa yang kamu uji di
masing-masing?**

Unit test menguji keputusan: state machine, aturan kuota, pembentukan kode booking,
verifikasi JWT, parsing jam. Semuanya memakai fake repository in-memory dan jam yang dipaku,
jadi selesai di bawah satu detik dan bisa jalan di mana saja. Test integrasi menguji rantai:
request HTTP sungguhan lewat `app.Test()`, token asli, middleware asli, transaksi asli ke
PostgreSQL, dan Redis asli. Yang saya uji di sana adalah hal-hal yang hanya ada di rantai
itu — routing, hak akses end-to-end, isi SQL, dan perilaku di bawah konkurensi. Pembagiannya
praktis: kalau sebuah bug bisa tertangkap tanpa database, tempatnya di unit test.

**2. Bagaimana kamu membuktikan penguncian baris jadwal benar-benar bekerja?**

Dengan test yang akan gagal kalau penguncian dilepas. `TestBookingSerentakKuotaSatu`
membuat jadwal berkuota 1 dan sepuluh pasien, lalu menembakkan sepuluh request booking dari
sepuluh goroutine yang dilepas bersamaan dengan satu `WaitGroup`. Yang diperiksa: tepat satu
201 dan sembilan 409 `QUOTA_FULL`, lalu papan antrian dipastikan hanya berisi satu nomor.
Ada pasangannya, `TestNomorAntrianBerurutan`: delapan pasien di slot berkuota delapan,
dan semuanya harus berhasil dengan nomor 1 sampai 8 tanpa duplikat. Kalau `FOR UPDATE`
dihapus, test pertama akan sesekali memberi dua sukses dan yang kedua akan memberi nomor
kembar — jadi testnya memang menguji mekanismenya, bukan cuma jalurnya.

**3. Kenapa tidak pakai SQLite untuk test integrasi supaya tidak perlu Postgres?**

Karena yang mau diuji justru hal-hal yang tidak ada di SQLite: `SELECT ... FOR UPDATE`
dengan perilaku yang sama, partial unique index (`WHERE deleted_at IS NULL`,
`WHERE status <> 'CANCELLED'`), dan `gen_random_uuid()` dari `pgcrypto`. Test yang lulus di
SQLite lalu gagal di Postgres lebih buruk daripada tidak ada test, karena memberi rasa aman
yang salah. Biayanya: butuh Postgres hidup — di lokal satu `docker compose up -d postgres`,
di CI satu blok `services:`.

**4. Test-test itu menemukan bug nyata? Yang mana?**

Empat. Pertama, `v1.Group("", authed, RequireRole(PATIENT))` — grup dengan prefix kosong
membuat middleware pasien menempel ke seluruh `/api/v1`, jadi semua endpoint dokter dan
admin membalas 403. Kedua, urutan rute: `/appointments/:appointmentId` didaftarkan sebelum
`/appointments/me`, jadi `GET /appointments/me` tertangkap sebagai `:appointmentId` dan
gagal karena "me" bukan UUID. Ketiga, `embed.FS` menolak path `./0001_init.sql`, jadi
migrasi gagal total di database bersih. Keempat, `switch err` di middleware auth yang tidak
tahan error terbungkus — itu dari golangci-lint, bukan test. Semuanya di lapisan perakitan,
dan tidak satu pun bisa tertangkap unit test.

**5. Jelaskan Dockerfile-nya.**

Dua tahap. Tahap build: `golang:1.24-alpine`, salin `go.mod`/`go.sum` lebih dulu lalu
`go mod download` — supaya layer dependensi dipakai ulang selama dependensinya tidak berubah
— baru salin kode dan build dengan `CGO_ENABLED=0`, `-trimpath`, dan
`-ldflags="-s -w -X main.version=..."`. Tahap runtime: `alpine` polos ditambah
ca-certificates (untuk TLS), tzdata (supaya `Asia/Jakarta` dikenali), curl (untuk
healthcheck), lalu binary-nya saja. Hasilnya sekitar 20 MB, tanpa compiler dan tanpa source
code di dalam image. Prosesnya jalan sebagai user `medikita` uid 10001, bukan root, dan ada
`HEALTHCHECK` yang memukul `/healthz`.

**6. Kenapa `/healthz` dan `/readyz` dipisah?**

Karena orkestrator memakai keduanya untuk dua keputusan berbeda. Liveness menjawab "proses
ini masih hidup atau perlu di-restart?" — jadi `/healthz` tidak menyentuh database;
kalau dia memeriksa database dan database sedang down, Kubernetes akan me-restart aplikasi
yang sebetulnya sehat, berulang-ulang, dan memperburuk keadaan. Readiness menjawab "boleh
dikirimi trafik?" — jadi `/readyz` memeriksa PostgreSQL dan Redis, dan membalas 503 kalau
database mati sehingga pod dikeluarkan dari load balancer sampai pulih. Catatan kecil:
Redis yang mati tidak membuat `/readyz` gagal, karena aplikasinya masih benar tanpa cache.

**7. Apa yang dijalankan CI, dan kenapa urutannya begitu?**

Tiga job. `quality` paling dulu dan paling murah: cek `gofmt`, `go vet`, golangci-lint, lalu
unit test dengan `-race`. `integration` jalan paralel dengan service container Postgres dan
Redis, menjalankan test integrasi plus laporan coverage gabungan yang diunggah sebagai
artifact. `docker` jalan terakhir dengan `needs: [quality, integration]` — tidak ada
gunanya membangun image dari kode yang testnya merah. Ada juga `concurrency` dengan
`cancel-in-progress`, jadi push baru ke branch yang sama membatalkan run sebelumnya dan
runner tidak menumpuk.

**8. Coverage-nya 69,6%. Kenapa tidak 90%?**

Karena 30% yang tidak tertutup itu sebagian besar jalur error infrastruktur: cabang
"kalau koneksi database gagal", "kalau serialisasi JSON gagal", handler log, dan wiring di
`main`. Untuk menutupnya saya harus menyuntikkan kegagalan di lapisan yang dangkal, dan
test semacam itu cenderung menguji bahwa kode memanggil fungsi tertentu, bukan bahwa
perilakunya benar. Yang saya pastikan tertutup: semua aturan bisnis di `appointment`,
seluruh verifikasi token, validasi, dan alur lengkap dari booking sampai rekam medis lewat
HTTP. Angka 69,6% itu hasil, bukan target — kalau saya mengejar angkanya, yang bertambah
adalah test yang menyentuh baris tanpa memeriksa apa pun.
