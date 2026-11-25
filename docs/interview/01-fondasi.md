# 01 — Fondasi: struktur, konfigurasi, migrasi, transaksi

## Keputusan

**Modular monolith dengan clean architecture.** Satu binary, satu database, modul dipisah
per domain (`auth`, `master`, `appointment`, `medicalrecord`) dan tiap modul punya empat
lapisan: `entity` → `repository` (interface + implementasi GORM) → `service` → `handler`.
Ketergantungan hanya ke bawah; handler tidak pernah menyentuh GORM, repository tidak pernah
tahu HTTP.

**Dependency injection manual di `server.New`.** Semua perakitan terlihat di satu fungsi:
`repo := ...NewGormRepository(db)` lalu `svc := NewService(repo, ...)` lalu
`handler := NewHandler(svc)`. Tidak ada framework DI dan tidak ada *code generation*.

**Konfigurasi: default → file `.env` → environment variable.** Environment variable selalu
menang, supaya container cukup diatur lewat env dan file `.env` tetap nyaman untuk lokal.
Konfigurasi berbahaya ditolak **saat start**: `JWT_SECRET` kurang dari 32 karakter,
`DB_PASSWORD` kosong di luar `APP_ENV=local`, port di luar rentang.

**Migrasi SQL sendiri, bukan `AutoMigrate`.** File `migrations/*.sql` dijalankan berurutan,
dicatat di tabel `schema_migrations` bersama checksum SHA-256. File yang sudah dijalankan
tapi isinya berubah akan membuat aplikasi berhenti dengan pesan jelas — perubahan skema
harus jadi file baru. File SQL ikut di-*embed* ke binary (`//go:embed *.sql`), jadi deploy
cukup satu file.

**Transaksi dibawa lewat `context`.**

```go
err := s.tx.Do(ctx, func(ctx context.Context) error {
    schedule, err := s.master.LockSchedule(ctx, id)   // pakai transaksi
    ...
    return s.repo.Create(ctx, appt)                   // transaksi yang sama
})
```

`database.Conn(ctx, fallback)` memilih koneksi transaksi kalau ada di context, kalau tidak
koneksi biasa. Interface repository tetap bersih tanpa parameter `*gorm.DB`, tapi beberapa
repository berbeda bisa berjalan dalam satu transaksi.

## Alternatif yang ditolak

| Alternatif | Kenapa tidak dipakai |
| --- | --- |
| Microservice sejak awal | Satu rumah sakit tidak butuh; biaya operasional (deployment, tracing, konsistensi data) jauh lebih besar dari manfaatnya. Batas modul sudah disiapkan kalau nanti perlu dipisah |
| Struktur flat (`handlers/`, `models/`, `services/`) | Pada 6 modul, folder `services/` akan berisi semua service dari semua domain; mencari kode jadi lintas folder. Pembagian per domain membuat satu fitur ada di satu tempat |
| Framework DI (wire, dig) | Wiring di project ini hanya ±20 baris. Generator menambah langkah build dan menyulitkan *stack trace* saat debugging |
| `AutoMigrate` GORM | Tidak bisa membuat partial unique index (`WHERE deleted_at IS NULL`), tidak punya riwayat, dan tidak bisa diaudit. Skema produksi tidak boleh "kira-kira sesuai struct" |
| golang-migrate / Flyway | Bagus, tapi menambah binary/JVM di image. Runner sendiri cukup ±80 baris dan tetap memakai pola Flyway (versi + checksum) |
| `*gorm.DB` sebagai parameter di tiap method repository | Membocorkan detail ORM ke interface; semua pemanggil jadi harus tahu soal transaksi, dan test ganda jadi lebih rumit |
| Transaksi di lapisan handler | Handler jadi tahu soal database; aturan bisnis yang menentukan batas transaksi ada di service, jadi di situ tempatnya |

## Bug yang umum di area ini

1. **File `.env` dibaca tapi diabaikan.** Terjadi di project ini: Viper membaca `.env`
   dengan key `JWT_SECRET`, tapi kode mengambil `v.GetString("jwt.secret")` — dua ruang
   nama yang tidak pernah bertemu, jadi flag `-env` seolah tidak berefek. Perbaikannya:
   pembaca `.env` sendiri yang memetakan `JWT_SECRET` → `jwt.secret`, dan hanya dipakai
   kalau env var dengan nama sama tidak diset.
2. **`embed.FS` dan path `./`.** `ReadDir(".")` berhasil tapi `ReadFile("./0001_init.sql")`
   gagal, karena `embed.FS` hanya menerima path yang sudah bersih. Akibatnya migrasi gagal
   total di environment bersih. Perbaikannya `path.Join`.
3. **Transaksi tidak benar-benar satu transaksi.** Kalau repository memakai `s.db` langsung
   alih-alih koneksi dari context, operasi berjalan di luar transaksi dan rollback tidak
   mengembalikan apa pun. Karena itu semua repository di sini wajib lewat `r.conn(ctx)`.
4. **Transaksi bersarang.** `Transaction()` di dalam `Transaction()` membuat savepoint yang
   tidak diinginkan. `TxManager.Do` memeriksa context: kalau sudah di dalam transaksi,
   fungsi dijalankan apa adanya.
5. **Connection pool tanpa batas.** Tanpa `SetMaxOpenConns`, lonjakan trafik membuka ratusan
   koneksi dan PostgreSQL menolak koneksi baru (`too many clients`). Di sini dibatasi 20
   terbuka / 5 idle / umur 30 menit.
6. **Secret default yang ikut ke produksi.** Kalau `JWT_SECRET` punya nilai default yang
   "aman-aman saja", suatu hari akan terpakai di server. Di sini defaultnya kosong dan
   aplikasi menolak start.

## Soal-jawab

**1. Kenapa monolith, bukan microservice?**

Beban kerjanya satu alur: pasien booking, petugas check-in, dokter periksa. Semua menyentuh
data yang sama dan butuh konsistensi langsung — nomor antrian tidak boleh kembar. Dengan
microservice, satu transaksi lintas service berubah jadi saga, dan masalah yang tadinya
dijamin database jadi harus dijamin kode. Jadi saya pilih satu binary dengan batas modul
yang tegas: tiap modul punya repository dan service sendiri, dan ketergantungan antar modul
hanya lewat interface kecil. Kalau nanti satu bagian benar-benar perlu diskalakan sendiri,
batasnya sudah ada dan pemisahan jadi pekerjaan memindahkan folder, bukan membongkar ulang.

**2. Bagaimana cara service memakai beberapa repository dalam satu transaksi tanpa
membocorkan `*gorm.DB` ke interface?**

Transaksinya dititipkan ke `context`. `TxManager.Do` membuka transaksi, menyimpan `*gorm.DB`
transaksi itu ke context, lalu menjalankan fungsi yang kita berikan. Setiap repository
memulai query dengan `database.Conn(ctx, r.db)` — kalau context berisi transaksi, itu yang
dipakai; kalau tidak, koneksi biasa. Jadi `Book()` bisa memanggil `master.LockSchedule`,
`appointment.ExistsActive`, dan `appointment.Create` dalam satu transaksi, sementara
interface ketiga repository itu sama sekali tidak menyebut GORM. Harganya: ada
ketergantungan implisit pada context, jadi saya tulis itu di komentar `tx.go` supaya tidak
jadi sihir bagi orang berikutnya.

**3. Kenapa tidak pakai `AutoMigrate` saja, kan lebih cepat?**

Karena skema di sini mengandalkan hal-hal yang tidak bisa dihasilkan dari struct. Contohnya
partial unique index: email unik hanya untuk baris yang `deleted_at IS NULL`, dan satu pasien
hanya boleh punya satu booking aktif per slot — `WHERE status <> 'CANCELLED'`. `AutoMigrate`
juga tidak punya riwayat: tidak ada cara tahu versi skema di server QA. Dengan file SQL
bernomor plus tabel `schema_migrations`, saya bisa membaca apa yang sudah jalan, dan runner
menolak kalau ada file lama yang diedit — jadi tidak ada "di laptop saya jalan" karena
seseorang mengubah migrasi yang sudah ter-apply.

**4. Apa yang terjadi kalau saya mengubah `0001_init.sql` setelah ter-apply?**

Aplikasi berhenti dengan pesan "migrasi 0001_init.sql sudah dijalankan tapi isinya berubah
(checksum beda); buat file migrasi baru". Checksum SHA-256 dari file disimpan saat migrasi
dijalankan dan dibandingkan setiap start. Itu sengaja: dua environment dengan nama migrasi
sama tapi isi berbeda adalah salah satu sumber bug yang paling sulit dilacak.

**5. Kenapa validasi konfigurasi dijalankan saat start, bukan saat dipakai?**

Supaya kegagalannya terjadi di tempat yang paling murah. Kalau `JWT_SECRET` kosong dan baru
ketahuan saat ada orang login, aplikasi sudah dinyatakan "sehat" oleh orkestrator dan trafik
sudah masuk. Dengan validasi di `Load()`, container gagal start, rollout berhenti, dan
versi lama tetap melayani. Yang divalidasi: panjang secret minimal 32 karakter, password
database wajib ada di luar `local`, dan port harus 1–65535.

**6. Bagaimana aplikasi ini berhenti dengan rapi saat di-restart?**

`main` menjalankan `Listen()` di goroutine terpisah lalu menunggu `SIGINT`/`SIGTERM`. Saat
sinyal datang, `Shutdown(ctx)` dipanggil dengan timeout `HTTP_SHUTDOWN_TIMEOUT` (default 10
detik): Fiber berhenti menerima koneksi baru dan menunggu request yang sedang jalan selesai.
Setelah itu koneksi Redis dan PostgreSQL ditutup. Tanpa ini, `docker compose down` atau
rolling update bisa memutus request booking di tengah transaksi.

**7. Kalau saya mau menambah modul baru, misalnya pembayaran, apa yang harus dikerjakan?**

Buat `internal/module/payment/` dengan lima file seperti modul lain: `entity.go`,
`repository.go` (interface + implementasi GORM), `dto.go`, `service.go`, `handler.go`. Lalu
tambah file migrasi baru `0003_payment.sql`, daftarkan wiring-nya di `server.New`, dan
rutenya di `routes.go`. Kalau modul pembayaran butuh data kunjungan, dia boleh mengimpor
`appointment`; kalau sebaliknya `appointment` yang butuh tahu status bayar, saya tidak
membalik import, tapi mendefinisikan interface kecil di `appointment` dan modul pembayaran
yang mengimplementasikannya — pola yang sama seperti `MedicalRecordChecker`.
