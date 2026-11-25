# 03 — Master data & cache Redis

## Keputusan

**Satu modul untuk semua data acuan.** Poliklinik, dokter, jadwal praktik, dan obat ada di
`internal/module/master`. Keempatnya jarang berubah, dibaca sangat sering, dan dikelola oleh
satu peran yang sama (admin), jadi memecahnya jadi empat modul hanya menambah berkas tanpa
menambah kejelasan.

**Cache Redis di balik interface.** `database.Cache` punya enam method
(`GetJSON`, `SetJSON`, `Delete`, `DeleteByPrefix`, `Ping`, `Close`) dengan dua implementasi:
Redis dan `NoopCache` yang selalu *miss*. `REDIS_ENABLED=false` bukan jalur kode berbeda,
hanya implementasi berbeda — jadi aplikasi tetap benar tanpa Redis, dan unit test tidak
butuh Redis.

**Yang di-cache hanya data acuan, bukan antrian.** Daftar poliklinik dan dokter di-cache
dengan TTL 5 menit. Papan antrian dan sisa kuota **tidak pernah** diambil dari cache, karena
angkanya berubah setiap booking dan salah satu detik saja bisa berarti kuota terlihat masih
ada padahal sudah penuh.

**Invalidasi berbasis prefix.** Semua key memakai awalan `master:`. Setiap perubahan data
acuan (tambah/ubah/nonaktifkan dokter atau jadwal) memanggil `DeleteByPrefix(ctx, "master:")`.
Lebih kasar daripada menghapus key tertentu, tapi mustahil salah: tidak ada kemungkinan satu
key luput dan menyajikan data basi. Data acuan berubah beberapa kali sehari, jadi
menghangatkan ulang cache tidak jadi masalah.

**`DeleteByPrefix` memakai `SCAN`, bukan `KEYS`.** `KEYS` memblokir Redis selama pemindaian;
`SCAN` berjalan bertahap dengan kursor.

**Tipe `model.ClockTime` untuk jam praktik.** Jam praktik adalah jam dinding tanpa tanggal.
`time.Time` akan membawa tanggal dan zona waktu yang tidak ada artinya di sini dan bisa
bergeser saat konversi. `ClockTime` mengimplementasikan `driver.Valuer`/`sql.Scanner` (ke
kolom `TIME`) dan `json.Marshaler` (ke string `"HH:mm"`).

**Jadwal bentrok ditolak.** Sebelum menyimpan jadwal, service memeriksa apakah ada jadwal
lain dokter yang sama di hari yang sama dengan rentang jam bertumpuk. Dua jadwal yang
bertumpuk berarti satu dokter diharapkan ada di dua tempat.

## Alternatif yang ditolak

| Alternatif | Kenapa tidak dipakai |
| --- | --- |
| Cache in-memory (`sync.Map`, ristretto) | Begitu API dijalankan lebih dari satu replika, tiap replika punya cache sendiri dan invalidasinya tidak saling terlihat |
| Cache-aside per key dengan invalidasi selektif | Harus mengingat semua key yang terpengaruh setiap kali data berubah (daftar dokter, daftar per poliklinik, detail dokter, jadwal...). Satu key yang luput = data basi yang sulit dilacak |
| `KEYS master:*` | Operasi O(N) yang memblokir seluruh Redis; berbahaya begitu jumlah key bertambah |
| Cache untuk sisa kuota / papan antrian | Datanya berubah tiap booking; cache basi di sini berarti pasien melihat kuota yang sebetulnya sudah habis |
| Menyimpan jam praktik sebagai `varchar` | Tidak bisa dibandingkan dan diurutkan dengan benar di SQL ("9:00" > "10:00" secara leksikografis) |
| Menyimpan jam praktik sebagai `time.Time` | Membawa tanggal dan zona waktu yang tidak relevan; rawan bergeser saat ganti zona |
| Hard delete dokter/jadwal | Riwayat kunjungan menunjuk ke jadwal; menghapusnya merusak riwayat. Dipakai `isActive=false` plus soft delete |

## Bug yang umum di area ini

1. **Cache basi setelah data diubah.** Admin mengubah jadwal, tapi app pasien masih melihat
   jadwal lama sampai TTL habis. Di sini dicegah dengan menghapus seluruh prefix `master:`
   setiap operasi tulis, dan test integrasi memeriksa sisa kuota ikut berubah setelah
   booking.
2. **`KEYS` di produksi.** Terlihat baik di laptop dengan 20 key, membekukan Redis di
   produksi dengan ratusan ribu key.
3. **Cache menyimpan error atau hasil kosong.** Kalau query gagal lalu hasil kosongnya
   di-cache, kesalahan sesaat jadi bertahan 5 menit. Di sini hanya hasil sukses yang
   ditulis ke cache.
4. **Jam dibaca dari Postgres sebagai `08:00:00` lalu gagal di-parse `15:04`.**
   `ParseClock` memotong detik lebih dulu, dan ada test untuk kedua bentuk.
5. **Pemeriksaan bentrok jadwal yang salah di tepi.** Jadwal 08:00–10:00 dan 10:00–11:00
   **tidak** bentrok (ujung bertemu), tapi 09:00–11:00 bentrok. Kondisi yang benar
   `start < existing_end AND end > existing_start`; kalau memakai `<=`/`>=`, jadwal yang
   bersambungan ikut ditolak. Ada test integrasi untuk keduanya.
6. **Jam selesai lebih awal dari jam mulai.** Lolos validasi format (keduanya `HH:mm` sah),
   jadi harus diperiksa sendiri di service.
7. **Menonaktifkan dokter tapi jadwalnya masih bisa dibooking.** Karena itu `Book()`
   memeriksa `schedule.IsActive` **dan** `doctor.IsActive`; ada test integrasi yang
   menonaktifkan dokter lalu memastikan booking ditolak 409.

## Soal-jawab

**1. Apa yang kamu cache dan apa yang tidak? Kenapa?**

Yang di-cache: daftar poliklinik, daftar dokter, detail dokter, daftar jadwal — data yang
dibaca di hampir setiap pembukaan app tapi berubah paling beberapa kali sehari. Yang tidak
di-cache: sisa kuota, papan antrian, dan apa pun yang berasal dari tabel `appointments`.
Alasannya risiko asimetris: menyajikan nama dokter yang basi lima menit tidak berbahaya,
tapi menyajikan "sisa kuota 3" padahal sudah penuh membuat pasien booking lalu ditolak,
dan papan antrian yang basi membuat pasien melewatkan panggilannya.

**2. Bagaimana cara kamu menjaga cache tidak basi?**

Semua key diberi awalan `master:`, dan setiap operasi tulis data acuan memanggil
`DeleteByPrefix(ctx, "master:")`. Jadi saya tidak perlu mengingat key mana yang terpengaruh
oleh perubahan apa. Itu memang kasar — menonaktifkan satu jadwal menghapus juga cache
daftar poliklinik — tapi data ini berubah beberapa kali sehari dan menghangatkan ulang
hanya satu query. Trade-off yang saya ambil: ketepatan lebih mahal nilainya daripada
efisiensi di sini.

**3. Kalau Redis mati, apa yang terjadi pada aplikasi?**

API tetap jalan. Pembacaan cache yang gagal diperlakukan sebagai *miss* lalu jatuh ke
database, dan kegagalan menulis cache dicatat di log tapi tidak membuat request gagal.
Endpoint `/readyz` melaporkan `cache: DOWN` supaya terlihat di monitoring, tapi statusnya
tetap siap selama database hidup — karena fungsi medis tidak bergantung pada cache. Dan
untuk environment yang memang tidak memakai Redis, `REDIS_ENABLED=false` menukar
implementasinya dengan `NoopCache`.

**4. Kenapa `ClockTime` dibuat sendiri, bukan pakai `time.Time` saja?**

Karena jam praktik itu jam dinding, bukan titik waktu. "08:00" artinya delapan pagi di
rumah sakit itu, tidak tergantung tanggal dan tidak perlu zona waktu. Kalau disimpan sebagai
`time.Time`, saya terpaksa menempelkan tanggal palsu (biasanya 1 Januari tahun 1) dan
berisiko nilainya bergeser saat konversi zona — bug yang menyebalkan karena baru muncul di
server dengan `TZ` berbeda. `ClockTime` hanya menyimpan jam dan menit, lalu mengurus sendiri
dua hal: ke database jadi `"08:00:00"` untuk kolom `TIME`, dan ke JSON jadi `"08:00"` supaya
klien tidak perlu memformat.

**5. Bagaimana kamu mendeteksi dua jadwal yang bentrok?**

Dengan query: ada tidaknya jadwal lain dokter yang sama, di hari yang sama, dengan
`start_time < :end AND end_time > :start`, dan saat mengubah jadwal, baris yang sedang
diubah dikecualikan. Tanda `<` dan `>` penting: jadwal 08:00–10:00 dan 10:00–11:00 harus
boleh karena ujungnya bertemu, bukan bertumpuk. Kalau saya memakai `<=`, jadwal pagi dan
jadwal siang yang bersambungan ikut tertolak. Dua kasus itu ada di test integrasi.

**6. Kenapa dokter dinonaktifkan, bukan dihapus?**

Karena riwayat kunjungan menunjuk ke jadwal, dan jadwal menunjuk ke dokter. Menghapus
barisnya akan merusak rekam medis lama, dan rekam medis justru data yang paling tidak boleh
hilang. Jadi `DELETE /admin/doctors/{id}` mengubah `isActive=false`: jadwalnya tidak bisa
dibooking lagi, dokternya tidak muncul di daftar publik, tapi semua kunjungan dan rekam
medis sebelumnya tetap utuh dan tetap bisa dibaca.

**7. Kenapa daftar dokter dipaginasi padahal cuma ada tiga dokter?**

Karena bentuk responsnya yang menentukan kontrak dengan klien, dan mengubah daftar polos
jadi berhalaman belakangan berarti merusak app yang sudah rilis. Di sini `page` default 1,
`size` default 20 dan **dibatasi maksimal 100** — itu bagian yang paling penting: tanpa
batas atas, satu request `?size=1000000` cukup untuk membuat server menarik seluruh tabel
ke memori.
