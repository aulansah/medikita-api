# 05 — Medical record & resep

## Keputusan

**Satu kunjungan satu rekam medis.** `medical_records.appointment_id` punya unique index.
Rekam medis adalah hasil dari satu pemeriksaan, bukan daftar catatan.

**Rekam medis hanya bisa ditulis saat `IN_PROGRESS`.** Dokter harus memulai pemeriksaan
dulu. Ini membuat urutan di app dokter sama dengan urutan di ruangan: pasien masuk →
status jadi `IN_PROGRESS` → dokter menulis → kunjungan ditutup.

**Resep terpisah dari rekam medis.** `prescriptions` (satu per rekam medis) dan
`prescription_items` (butir obat). Tidak semua kunjungan menghasilkan resep, dan butir obat
perlu baris sendiri supaya bisa dihubungkan ke `medicines` untuk pengecekan dan pelaporan.

**Obat dirujuk lewat id, bukan diketik ulang.** Item resep menyimpan `medicine_id`;
nama dan satuan diambil dari tabel `medicines`. Service memvalidasi semua id yang dikirim
benar-benar ada sebelum menyimpan — kalau ada satu yang tidak dikenal, seluruh resep ditolak.

**Dependency inversion ke `appointment`.** Modul `medicalrecord` mengimpor `appointment`
(untuk memeriksa status dan kepemilikan), dan sebaliknya `appointment` hanya memegang
interface `MedicalRecordChecker` yang diimplementasikan oleh `medicalrecord.Service`.
Arah import tetap satu arah.

**Hak akses dihitung dari relasi, bukan dari role saja.** `GET /medical-records/{id}`
dibuka untuk: pasien pemilik kunjungan, dokter pemegang jadwal kunjungan itu, dan admin.
Dokter lain — walaupun role-nya `DOCTOR` — ditolak 403.

**Kolom teks medis disimpan sebagai `TEXT`, dengan batas di validasi.** `anamnesis` dan
`notes` dibatasi 2000 karakter di validator, `diagnosis` 255. Batasnya di aplikasi supaya
pesan errornya jelas dan bisa diubah tanpa migrasi.

## Alternatif yang ditolak

| Alternatif | Kenapa tidak dipakai |
| --- | --- |
| Banyak rekam medis per kunjungan | Membuat pertanyaan "apa diagnosis kunjungan ini?" jadi ambigu. Kalau butuh revisi, yang tepat adalah versi/audit trail, bukan baris baru tanpa aturan |
| Resep sebagai kolom JSON di `medical_records` | Tidak bisa di-join ke `medicines`, tidak bisa dipakai menghitung pemakaian obat, dan salah ketik nama obat tidak terdeteksi |
| Nama obat diketik bebas oleh dokter | Satu obat akan punya lima ejaan; pelaporan dan stok jadi tidak mungkin |
| Rekam medis boleh ditulis kapan saja (status apa pun) | Menghilangkan hubungan antara catatan dan pemeriksaan yang benar-benar terjadi |
| Rekam medis bisa diubah bebas setelah dibuat | Data medis butuh jejak. Untuk sekarang penulisan hanya sekali; kalau perubahan diperlukan, yang benar adalah tabel riwayat perubahan, bukan `UPDATE` di tempat |
| Hak akses dokter berdasarkan poliklinik | Terlalu longgar: semua dokter satu poli bisa membaca rekam medis pasien yang bukan pasiennya. Dasarnya kepemilikan jadwal kunjungan |

## Bug yang umum di area ini

1. **Rekam medis ganda untuk satu kunjungan.** Kalau hanya diperiksa di aplikasi, dua
   request serentak bisa lolos keduanya. Dijaga unique index di `appointment_id`.
2. **Dokter lain membaca rekam medis pasien yang bukan pasiennya.** Terjadi kalau
   pemeriksaan hanya `RequireRole(DOCTOR)`. Di sini service membandingkan dokter pada
   jadwal kunjungan dengan dokter yang login.
3. **Pasien membaca rekam medis orang lain dengan menebak UUID.** Tetap 403 karena
   pemeriksaan kepemilikan dilakukan setelah data diambil; UUID yang tidak bisa ditebak
   hanya lapisan tambahan, bukan pengaman utama.
4. **Resep dengan `medicineId` yang tidak ada.** Tanpa validasi, foreign key akan gagal
   dengan pesan database yang tidak bisa dibaca klien. Service memeriksa dulu dan membalas
   404/400 yang jelas.
5. **Kunjungan ditutup tanpa rekam medis.** Dicegah dari sisi `appointment` lewat
   `MedicalRecordChecker`.
6. **Import cycle `appointment` ⇄ `medicalrecord`.** Jebakan paling umum saat dua modul
   saling butuh. Diselesaikan dengan interface kecil di sisi yang membutuhkan.
7. **Jumlah obat nol atau negatif.** Divalidasi `min=1,max=1000`; tanpa itu, resep "0 tablet"
   lolos dan membingungkan apotek.

## Soal-jawab

**1. Kenapa `appointment` dan `medicalrecord` tidak saling impor, padahal keduanya saling
butuh?**

Karena yang dibutuhkan masing-masing berbeda besarnya. `medicalrecord` butuh banyak hal dari
`appointment`: entity kunjungan, statusnya, jadwal dan dokternya — jadi dia mengimpor
`appointment` secara normal. Sebaliknya `appointment` hanya butuh satu jawaban dari
`medicalrecord`: "kunjungan ini sudah ada rekam medisnya?". Untuk satu pertanyaan sekecil
itu, tidak perlu mengimpor seluruh modul — cukup interface satu method
(`MedicalRecordChecker`) yang didefinisikan **di sisi yang membutuhkan**, lalu
`medicalrecord.Service` kebetulan sudah memenuhinya. Wiring menyambungkan keduanya di
`server.New`. Hasilnya: tidak ada import cycle, dan di unit test `appointment` saya bisa
menukar checker itu dengan fake yang jawabannya bisa diatur.

**2. Siapa saja yang boleh membaca satu rekam medis?**

Tiga pihak: pasien pemiliknya, dokter yang memegang jadwal kunjungan itu, dan admin. Yang
penting dari daftar itu adalah apa yang **tidak** ada: dokter lain. Role `DOCTOR` saja tidak
cukup, karena itu akan berarti setiap dokter bisa membaca rekam medis siapa saja. Jadi
pemeriksaannya relasional: ambil rekam medisnya, telusuri ke kunjungan, lalu ke jadwal, lalu
bandingkan `doctor_id` dengan profil dokter yang login. Kalau tidak cocok, 403.

**3. Kenapa resep dipisah dari rekam medis, tidak disimpan sebagai JSON saja?**

Karena butir obat punya hubungan ke data lain. Dengan tabel terpisah, `prescription_items`
punya foreign key ke `medicines`, jadi obat yang tidak ada di master tidak mungkin masuk,
nama obat selalu konsisten, dan saya bisa menjawab pertanyaan seperti "obat apa yang paling
banyak diresepkan bulan ini" dengan satu query. Kalau disimpan sebagai JSON, semua itu jadi
pekerjaan di aplikasi, dan salah ketik nama obat tidak akan pernah terdeteksi.

**4. Apa yang terjadi kalau dokter mengirim resep dengan satu `medicineId` yang salah?**

Seluruh resep ditolak, tidak ada yang tersimpan sebagian. Service mengambil semua obat
berdasarkan id yang dikirim lebih dulu, lalu membandingkan jumlahnya dengan jumlah item;
kalau ada yang tidak ditemukan, keluar dengan error sebelum menulis apa pun. Penyimpanan
resep dan butirnya juga berjalan dalam satu transaksi, jadi tidak mungkin ada resep tanpa
butir obat.

**5. Kenapa rekam medis tidak bisa diubah setelah dibuat?**

Karena data medis butuh jejak, dan `UPDATE` di tempat menghapus jejak itu. Untuk cakupan
sekarang, yang saya pilih adalah aturan paling sederhana yang tidak merusak: satu kunjungan,
satu rekam medis, ditulis sekali saat status `IN_PROGRESS`. Kalau kebutuhan koreksi muncul —
dan di sistem nyata itu pasti muncul — yang benar bukan membuka `UPDATE`, tapi menambah
tabel riwayat perubahan berisi siapa mengubah, kapan, dan nilai sebelumnya. Itu saya tulis
di PROGRESS sebagai pekerjaan lanjutan, bukan saya setengah-setengahkan sekarang.

**6. Kenapa penulisan rekam medis dibatasi pada status `IN_PROGRESS`?**

Supaya catatan selalu merujuk pemeriksaan yang benar-benar terjadi. Kalau boleh ditulis saat
`BOOKED`, dokter bisa mengisi diagnosis untuk pasien yang belum datang. Kalau boleh setelah
`DONE`, kunjungan bisa ditutup dulu lalu diisi belakangan — dan aturan "tutup kunjungan
butuh rekam medis" jadi tidak ada artinya. Jadi dua aturan ini sepasang:
rekam medis hanya saat `IN_PROGRESS`, dan `DONE` hanya kalau rekam medis sudah ada.

**7. Bagaimana kamu menguji aturan hak akses ini?**

Di test integrasi, dengan tiga akun dan data nyata: satu pasien booking dan diperiksa sampai
rekam medisnya terbit, lalu rekam medis itu dicoba dibaca oleh pemiliknya (200), oleh pasien
lain (403), dan oleh admin (200). Untuk sisi dokter, ada test terpisah yang membuat dokter
kedua dan memastikan dia tidak bisa mengubah status kunjungan yang bukan di jadwalnya.
Aturan akses adalah hal yang tidak cukup diuji dengan unit test saja, karena yang mau
dipastikan justru rantainya: token → middleware → service → query.
