# 04 — Appointment: kuota, nomor antrian, status

Modul ini inti sistem dan paling sering jadi bahan pertanyaan, karena di sinilah
*race condition* nyata.

## Keputusan

**Satu transaksi dengan baris jadwal dikunci.** Seluruh rangkaian — baca jadwal, cek
aktif, cek tanggal, cek duplikat, hitung kuota, ambil nomor antrian, simpan — berjalan di
dalam satu transaksi yang dibuka dengan:

```go
s.master.LockSchedule(ctx, scheduleID)   // SELECT ... FOR UPDATE
```

Transaksi kedua yang ingin slot yang sama akan menunggu di baris itu sampai transaksi
pertama commit. Jadi perhitungan kuota tidak pernah dilakukan dua kali di atas data yang
sama.

**Unique index sebagai jaring terakhir.**
`uq_appointments_slot_queue (schedule_id, appointment_date, queue_no)` dijamin database.
Kalau suatu hari ada jalur kode baru yang lupa mengunci, yang terjadi adalah error
constraint — bukan dua pasien dengan nomor antrian 7.

**Nomor antrian = `MAX(queue_no) + 1`, termasuk yang dibatalkan.** Booking yang dibatalkan
**tetap** dihitung saat mencari nomor tertinggi, supaya nomor tidak pernah dipakai ulang
(unique index tidak melihat status). Tapi untuk **kuota**, yang dihitung hanya booking
aktif (`status <> 'CANCELLED'`), supaya kuota kembali tersedia setelah ada yang membatalkan.
Dua aturan berbeda untuk dua pertanyaan berbeda.

**Idempotency key.** Klien mobile di sinyal jelek sering mengulang request yang sebetulnya
sudah sampai. Kalau `idempotencyKey` dikirim (body atau header `Idempotency-Key`), request
kedua mengembalikan **booking yang sama** dengan 201, bukan `DUPLICATE_BOOKING`. Dijaga
juga di database: partial unique index `(patient_id, idempotency_key)`.

**State machine sebagai data, bukan rangkaian `if`.**

```go
var transitions = map[Status][]Status{
    StatusBooked:     {StatusCheckedIn, StatusCancelled},
    StatusCheckedIn:  {StatusInProgress, StatusCancelled},
    StatusInProgress: {StatusDone},
    StatusDone:       {},
    StatusCancelled:  {},
}
```

Aturannya bisa dibaca sekali lihat saat review, dan bisa diuji dengan tabel kasus.
`MoveTo()` menolak transisi yang tidak terdaftar, status yang sama, dan status tak dikenal.

**Kode booking yang bisa dibacakan.** `MDK-20261125-3F2A-007`: prefix, tanggal, empat
karakter pertama UUID jadwal, nomor antrian tiga digit. Cukup unik antar poli dan tanggal,
tanpa membocorkan UUID penuh, dan masih bisa dibacakan lewat telepon.

**`DONE` butuh rekam medis.** Kunjungan tidak bisa ditutup kalau dokter belum menulis rekam
medis — dicek lewat interface `MedicalRecordChecker`.

## Alternatif yang ditolak

| Alternatif | Kenapa tidak dipakai |
| --- | --- |
| Hanya mengandalkan unique index (tanpa `FOR UPDATE`) | Bisa benar, tapi semua tabrakan jadi error constraint yang harus diterjemahkan ulang, dan kuota tetap bisa terlampaui karena `COUNT` dua transaksi bisa sama-sama membaca angka lama |
| Hanya `FOR UPDATE` tanpa unique index | Jalur kode baru yang lupa mengunci akan menghasilkan data rusak tanpa peringatan |
| Serializable isolation | Benar, tapi membuat transaksi lain ikut gagal dengan serialization error yang harus di-retry; mengunci satu baris jadwal jauh lebih terarah |
| Optimistic locking (kolom `version` di jadwal) | Perlu retry di sisi aplikasi; di titik paling panas (satu jadwal populer) justru paling banyak bentrok |
| Redis `INCR` untuk nomor antrian | Nomor antrian dan kuota jadi tersebar di dua sistem; kalau Redis hilang atau tidak sinkron, nomor bisa bentrok atau melompat. Sumber kebenaran harus satu |
| Nomor antrian dipakai ulang setelah dibatalkan | Melanggar unique index, dan membingungkan di ruang tunggu: dua orang pernah memegang "nomor 5" di hari yang sama |
| Status disimpan sebagai angka (0,1,2,3) | Query manual dan log jadi sulit dibaca; `'BOOKED'` langsung terbaca |
| Membolehkan pasien membatalkan setelah check-in | Pasien sudah di lokasi dan sudah masuk antrian; pembatalan di titik itu urusan petugas |

## Bug yang umum di area ini

1. **Kuota terlampaui saat booking serentak.** Dua transaksi membaca `COUNT = 19` dari kuota
   20, keduanya lolos, hasilnya 21. Inilah yang dicegah `FOR UPDATE`, dan diuji dengan 10
   request serentak ke slot berkuota 1.
2. **Nomor antrian kembar.** `MAX(queue_no)+1` tanpa penguncian menghasilkan dua nomor
   identik. Diuji: 8 booking serentak harus menghasilkan nomor 1..8 tanpa duplikat.
3. **Mengunci baris di luar transaksi.** `SELECT ... FOR UPDATE` tanpa transaksi langsung
   melepas kuncinya setelah query selesai — jadi terlihat aman padahal tidak melindungi
   apa pun. Komentar di `LockSchedule` menegaskan: wajib dipanggil di dalam transaksi.
4. **Membandingkan tanggal beserta jam.** `date.Before(time.Now())` membuat booking untuk
   hari ini ditolak setelah lewat tengah malam pertama. Di sini perbandingannya dengan
   `today()` yang sudah dipotong ke jam 00:00 UTC, dan ada test yang memastikan booking
   hari ini masih diterima jam 09:30.
5. **Penomoran hari yang salah.** Go memakai Minggu = 0; sistem ini memakai ISO (Senin = 1 …
   Minggu = 7). Lupa konversi membuat jadwal bergeser satu hari — bug yang baru terasa saat
   pasien datang di hari yang salah.
6. **Retry klien menghasilkan dua booking.** Tanpa idempotency key, satu ketukan tombol di
   sinyal jelek bisa jadi dua nomor antrian untuk orang yang sama.
7. **Check-in dua kali.** Tanpa state machine, status bisa ditimpa dan antrian jadi kacau.
   `MoveTo` menolak `CHECKED_IN → CHECKED_IN`.
8. **Kode booking hari lain diterima di kiosk.** `CheckInByCode` memeriksa tanggal kunjungan
   harus hari ini, dan pesannya menyebutkan tanggal aslinya.
9. **Query N+1 saat menampilkan antrian.** Daftar 20 kunjungan memicu 60 query tambahan
   untuk pasien, jadwal, dan dokter. Dicegah dengan `Preload` berantai di `withRelations`.

## Soal-jawab

**1. Dua pasien menekan tombol booking pada detik yang sama di slot dengan sisa kuota 1.
Jelaskan apa yang terjadi.**

Keduanya masuk ke `Book()` dan masing-masing membuka transaksi. Langkah pertama di dalam
transaksi adalah `SELECT ... FOR UPDATE` pada baris jadwal. Yang menang mendapat kunci baris
itu; yang kedua menunggu di query itu — bukan gagal, hanya menunggu. Yang pertama menghitung
booking aktif (0), lolos kuota, mengambil `MAX(queue_no)+1` = 1, menyimpan, lalu commit.
Kunci dilepas, transaksi kedua lanjut, menghitung ulang booking aktif — sekarang 1 — dan
karena kuota 1, dia keluar dengan `QUOTA_FULL` (409). Kuncinya: yang kedua menghitung **setelah**
yang pertama commit, jadi tidak pernah ada dua perhitungan di atas data yang sama. Ini
diuji: 10 goroutine menembak bersamaan, hasilnya tepat 1 sukses dan 9 `QUOTA_FULL`.

**2. Kalau sudah ada unique index, kenapa masih perlu `FOR UPDATE`?**

Unique index menjaga nomor antrian tidak kembar, tapi tidak bisa menjaga kuota. Kuota adalah
aturan "jumlah baris aktif di slot ini tidak boleh lebih dari 20" — tidak ada constraint
yang bisa menyatakan itu di PostgreSQL tanpa trigger. Jadi `FOR UPDATE` yang membuat
perhitungan kuota aman, dan unique index yang jadi jaring terakhir untuk nomor antrian.
Keduanya menjawab hal berbeda, dan saya mau dua lapis: kalau nanti ada jalur kode baru
yang lupa mengunci, akibatnya error constraint yang kelihatan di log, bukan data rusak
yang diam-diam.

**3. Kenapa booking yang dibatalkan tetap dihitung saat mencari nomor antrian, tapi tidak
dihitung untuk kuota?**

Karena dua pertanyaannya beda. Nomor antrian soal keunikan: unique index-nya
`(schedule_id, appointment_date, queue_no)` tidak melihat status, jadi kalau nomor 5
dipakai ulang setelah dibatalkan, insert-nya gagal — dan di ruang tunggu, dua orang pernah
memegang nomor 5 di hari yang sama itu membingungkan. Kuota soal kapasitas: pasien yang
membatalkan tidak akan datang, jadi tempatnya harus kembali tersedia. Karena itu
`MaxQueueNo` menghitung semua baris, sementara `CountActiveBySlot` memfilter
`status <> 'CANCELLED'`. Ada test untuk keduanya, termasuk yang memastikan booking setelah
pembatalan mendapat nomor 2, bukan 1.

**4. Untuk apa idempotency key, dan bagaimana implementasinya?**

Untuk kasus yang sangat nyata di app mobile: pasien menekan "Booking", request terkirim,
server memprosesnya, tapi responsnya tidak sampai karena sinyal hilang. Klien menganggap
gagal dan mengulang. Tanpa penjaga, pasien itu dapat dua nomor antrian — atau, karena ada
aturan satu booking per slot, dapat 409 yang membingungkan padahal bookingnya sudah jadi.
Jadi klien mengirim kunci yang sama untuk percobaan ulang, dan server memeriksanya lebih
dulu: kalau sudah ada booking dengan `(patient_id, idempotency_key)` itu, booking itu yang
dikembalikan dengan 201. Dijaga juga di database lewat partial unique index, jadi dua
request yang benar-benar serentak tidak bisa lolos keduanya. Test integrasi mengirim request
yang identik dua kali dan memastikan `id`-nya sama dan hanya satu baris yang terbuat.

**5. Kenapa state machine ditulis sebagai map, bukan `if-else` di service?**

Karena aturannya jadi bisa dibaca sebagai satu daftar, bukan tersebar di beberapa fungsi.
Saat review, satu `map[Status][]Status` menjawab semua pertanyaan "dari status X boleh ke
mana?". Dan testnya jadi tabel kasus: sepuluh baris yang masing-masing menyebut "dari",
"ke", dan pesan error yang diharapkan — termasuk kasus yang mudah lupa seperti
`DONE → CANCELLED` dan `CHECKED_IN → CHECKED_IN`. Satu hal lagi yang saya jaga: kalau
transisi ditolak, status di objeknya tidak berubah sama sekali, dan itu ikut diperiksa di
test.

**6. Kenapa `DONE` butuh rekam medis, dan bagaimana `appointment` tahu soal rekam medis
tanpa mengimpor modulnya?**

Aturannya dari sisi rumah sakit: kunjungan yang ditutup tanpa rekam medis berarti ada
pemeriksaan yang tidak terdokumentasi. Soal importnya: modul `appointment` mendefinisikan
interface satu method, `MedicalRecordChecker` dengan `ExistsByAppointment(ctx, id)`, dan
`medicalrecord.Service` yang mengimplementasikannya. Wiring di `server.New` menyuntikkan
service rekam medis sebagai checker. Jadi arah importnya tetap satu arah —
`medicalrecord` mengimpor `appointment`, tidak sebaliknya — dan tidak ada import cycle.
Keuntungan lainnya: di unit test, checker itu digantikan struct `fakeRecords{has: bool}`,
jadi aturan "DONE butuh rekam medis" bisa diuji dua arah tanpa menyentuh modul rekam medis.

**7. Bagaimana papan antrian dihitung, dan kenapa tidak di-cache?**

`QueueBoard` mengambil semua kunjungan satu slot pada satu tanggal, mengabaikan yang
dibatalkan, lalu merangkum: nomor dengan status `IN_PROGRESS` jadi `nowServing`, yang
`BOOKED`/`CHECKED_IN` masuk `waiting`, yang `DONE` dihitung. Tidak di-cache karena ini data
yang paling cepat berubah dan paling terlihat: layar ruang tunggu yang basi 30 detik membuat
pasien melewatkan panggilannya. Kalau nanti bebannya besar, arah yang saya pilih bukan
cache dengan TTL, tapi mengirim perubahan lewat SSE/WebSocket saat statusnya berubah —
pembacaannya jadi sekali, lalu diperbarui oleh event.

**8. Kenapa jam sistem bisa diganti di test?**

Karena service menyimpan `now func() time.Time`, dan `WithClock()` menggantinya. Aturan
seperti "tanggal sudah lewat" dan "kode ini bukan untuk hari ini" tidak mungkin diuji
dengan andal kalau bergantung pada `time.Now()` asli — testnya akan berperilaku berbeda
tergantung hari apa dijalankan, dan kasus tepi tengah malam tidak akan pernah teruji.
Di unit test, jam dipaku ke Rabu 25 November 2026 09:30 UTC, jadi "hari ini", "besok", dan
"minggu lalu" punya arti yang tetap.
