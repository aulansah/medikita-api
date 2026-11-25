# 02 — Auth & security: bcrypt, JWT, middleware role

## Keputusan

**Password dengan bcrypt cost 12.** Cost 12 ≈ 200–300 ms per hash di mesin kelas server:
cukup lambat untuk membuat brute force mahal, masih nyaman untuk login. Cost disimpan di
dalam string hash, jadi hash lama tetap bisa diverifikasi saat cost dinaikkan nanti.

**JWT HS256 dengan dua jenis token.** Access token 15 menit, refresh token 7 hari.
Keduanya membawa klaim `typ` (`access` / `refresh`), dan `Parse(token, wantType)` menolak
token yang jenisnya tidak sesuai. Jadi refresh token tidak bisa dipakai memanggil endpoint
biasa, dan access token tidak bisa dipakai memperpanjang sesi.

**Verifikasi ketat saat parsing.** `jwt.WithValidMethods([]string{"HS256"})` plus pemeriksaan
`t.Method.(*jwt.SigningMethodHMAC)` menutup serangan `alg=none` dan `alg` diganti ke RSA.
Issuer dan masa berlaku juga diverifikasi, dan role di luar daftar (`PATIENT`, `DOCTOR`,
`ADMIN`) dianggap token tidak valid.

**Login tahan timing attack.** Kalau email tidak ditemukan, kode tetap menjalankan satu
`bcrypt.Compare` terhadap hash dummy, lalu mengembalikan pesan yang **identik** dengan kasus
password salah: "Email atau password salah". Jadi penyerang tidak bisa memakai selisih waktu
respons maupun isi pesan untuk memetakan email mana yang terdaftar.

**Role diperiksa di middleware, kepemilikan data diperiksa di service.**
`RequireRole(security.RoleAdmin)` menjawab "role ini boleh menyentuh endpoint ini?".
Pertanyaan "data ini milik dia?" dijawab service, karena butuh query:
`Get(appointment)` memeriksa pasien pemilik, dokter pemegang jadwal, atau admin.

**Registrasi dalam satu transaksi.** Baris `users` dan `patients` dibuat bersama; kalau
pembuatan profil gagal, akun login tidak tertinggal tanpa profil.

## Alternatif yang ditolak

| Alternatif | Kenapa tidak dipakai |
| --- | --- |
| Session + cookie di server | Klien utamanya app mobile (Flutter, Kotlin) dan nanti web admin; token stateless lebih mudah dipakai lintas platform dan tidak butuh penyimpanan sesi |
| Argon2id | Lebih kuat secara teori, tapi butuh penyetelan memori/paralelisme yang benar; bcrypt cost 12 sudah memadai, tersedia di pustaka standar `x/crypto`, dan hash-nya kompatibel dengan service Spring Boot di ekosistem Medikita |
| RS256 | Berguna kalau ada banyak service yang hanya perlu memverifikasi tanpa bisa menerbitkan. Di sini penerbit dan pemverifikasi adalah proses yang sama, jadi HS256 lebih sederhana dan tidak perlu mengelola pasangan kunci |
| Access token berumur panjang tanpa refresh | Token yang dicuri berlaku lama dan tidak bisa dicabut. 15 menit + refresh membatasi jendela penyalahgunaan |
| Satu jenis token untuk akses dan refresh | Refresh token biasanya disimpan lebih lama di perangkat; kalau jenisnya sama, token simpanan itu langsung bisa dipakai memanggil seluruh API |
| Daftar hak akses (permission) per endpoint | Hanya ada tiga role dengan batas yang jelas; tabel permission menambah kerumitan tanpa kebutuhan nyata. Bisa ditambahkan nanti tanpa mengubah handler |
| Memeriksa kepemilikan data di middleware | Perlu query ke database dan tahu konteks modul; middleware akan berubah jadi lapisan bisnis bayangan |

## Bug yang umum di area ini

1. **`alg=none`.** Pustaka JWT yang dipakai tanpa `WithValidMethods` bisa menerima token
   tanpa tanda tangan. Di sini ada test khusus (`TestParseMenolakAlgNone`) yang menyusun
   token `SigningMethodNone` dan memastikan ditolak.
2. **Pesan error yang membocorkan informasi.** "Email tidak terdaftar" dan "Password salah"
   adalah dua pesan berbeda yang memberi tahu penyerang email mana yang valid. Test
   integrasi membandingkan kedua pesan dan menuntut keduanya identik.
3. **Bandingan waktu yang membocorkan.** Membalas cepat untuk email tak terdaftar dan lambat
   untuk email terdaftar sama saja dengan membocorkan daftar email.
4. **Refresh token dipakai sebagai access token.** Kalau klaim `typ` tidak diperiksa, token
   berumur 7 hari bisa memanggil seluruh API.
5. **`Group("")` dengan middleware role.** Terjadi di project ini:
   `v1.Group("", authed, RequireRole(PATIENT))` membuat middleware pasien menempel ke
   seluruh `/api/v1`, sehingga semua endpoint dokter dan admin membalas 403. Kelihatan
   benar saat dibaca, dan hanya ketangkap test integrasi. Perbaikannya: role dipasang per
   rute.
6. **Role dibandingkan tanpa peduli huruf besar-kecil.** `"patient" == "PATIENT"` itu false;
   kalau role di database ditulis huruf kecil, pemeriksaan role lolos semua atau menolak
   semua. Di sini role adalah tipe `Role` dengan tiga konstanta dan divalidasi saat parsing
   token.
7. **Password lolos ke log atau response.** `User.PasswordHash` punya tag `json:"-"`, dan
   request login tidak pernah dicatat beserta body-nya.

## Soal-jawab

**1. Kenapa access token 15 menit? Tidak merepotkan klien?**

Tidak, karena ada refresh token dan klien otomatis memperpanjang di belakang layar. Logikanya:
token stateless tidak bisa dicabut sebelum kedaluwarsa, jadi umurnya adalah jendela
penyalahgunaan kalau token sampai bocor dari perangkat. 15 menit membuat jendela itu kecil,
sementara refresh token 7 hari membuat pengguna tidak perlu login ulang setiap hari.
Kalau nanti butuh pencabutan segera, yang perlu ditambah adalah daftar refresh token di
Redis — access token-nya tetap tidak perlu diubah.

**2. Bagaimana kamu memastikan tidak ada yang bisa menebak email terdaftar lewat endpoint
login?**

Dua hal. Pertama, pesannya sama: baik email tidak ada maupun password salah membalas 401
dengan "Email atau password salah". Kedua, waktunya mirip: kalau email tidak ditemukan, kode
tetap memanggil `bcrypt.Compare` terhadap hash dummy, jadi biaya CPU-nya sebanding dengan
kasus email ada. Tanpa itu, jalur "email tidak ada" selesai dalam satu query dan jauh lebih
cepat — selisih yang bisa diukur dari luar. Ada test integrasi yang membandingkan kedua
pesan.

**3. Di mana kamu memisahkan "role boleh" dan "data ini miliknya"?**

Role di middleware, kepemilikan di service. `RequireRole` hanya membaca klaim dari token dan
membandingkan dengan daftar role yang diizinkan — murah dan tidak menyentuh database.
Kepemilikan butuh query: untuk `GET /appointments/{id}`, service mengambil kunjungannya
dulu, lalu memeriksa — pasien harus pemilik baris itu, dokter harus pemegang jadwalnya,
admin bebas. Kalau pemeriksaan kepemilikan dipindah ke middleware, middleware-nya jadi
butuh repository dan praktis berubah jadi lapisan bisnis kedua.

**4. Ada bug nyata di middleware ini. Apa dan bagaimana ketemu?**

Saya menulis grup rute pasien sebagai `v1.Group("", authed, RequireRole(PATIENT))`, niatnya
"beberapa rute di bawah `/api/v1` yang hanya untuk pasien". Di Fiber, grup dengan prefix
kosong berarti middleware itu menempel ke seluruh `/api/v1`, jadi semua endpoint dokter dan
admin ikut diperiksa "harus PATIENT" dan membalas 403. Unit test tidak melihatnya karena
tidak menyentuh router. Yang menemukannya test integrasi: login admin berhasil, `/me`
berhasil, tapi setiap `/api/v1/admin/...` membalas 403 — kombinasi yang langsung menunjuk
ke middleware, bukan ke data. Perbaikannya: role dipasang per rute, dan sekarang ada test
yang memastikan admin bisa dan pasien tidak bisa.

**5. Kalau JWT_SECRET harus diganti di produksi, apa yang terjadi pada pengguna?**

Semua token yang sudah terbit jadi tidak valid, jadi semua pengguna terlempar ke login.
Itu konsekuensi yang disengaja dari HS256 dengan satu kunci: rotasi = logout massal. Kalau
rotasi tanpa gangguan jadi kebutuhan, caranya menambahkan `kid` di header token dan
menyimpan dua kunci aktif (kunci baru untuk menerbitkan, kunci lama masih diterima sampai
TTL habis). Belum saya kerjakan karena belum ada kebutuhannya, tapi perubahannya terbatas
di `security/jwt.go`.

**6. Kenapa bcrypt cost 12, bukan 10 (default) atau 14?**

Cost 10 kira-kira 60 ms, 12 sekitar 250 ms, 14 sekitar 1 detik di mesin yang sama. Cost 14
membuat login terasa lambat dan membuat endpoint login jadi sasaran mudah untuk menghabiskan
CPU server. Cost 10 terlalu murah untuk penyerang yang punya GPU. 12 adalah titik yang
umum dipakai sekarang. Karena cost tersimpan di dalam hash, menaikkannya nanti tidak
merusak hash lama: hash baru pakai cost baru, hash lama tetap terverifikasi, dan bisa
di-*rehash* saat pengguna login berikutnya.

**7. Password demo di file seed itu hash atau plaintext? Bagaimana memastikan tetap cocok?**

Hash bcrypt cost 12 dari `Demo12345!`, ditulis langsung di `0002_seed_demo.sql`. Risikonya:
suatu saat hash itu ikut berubah atau salah tempel, dan akun demo tidak bisa login padahal
README menjanjikan bisa. Karena itu ada unit test `TestHashSeedDemoCocok` yang menyalin hash
dari file seed dan memverifikasinya terhadap password yang tertulis di README — kalau salah
satunya diubah, test gagal.
