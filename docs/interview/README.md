# Bahan interview — medikita-api

Catatan ini untuk dibaca sebelum interview: tiap file berisi **keputusan** yang diambil di
satu modul, **alternatif** yang ditolak beserta alasannya, **bug yang umum** di area itu
(termasuk yang benar-benar terjadi di project ini), dan **soal-jawab** yang biasa ditanyakan.

Jawaban contoh ditulis seperti yang sebaiknya diucapkan: langsung ke keputusan, lalu alasan,
lalu konsekuensinya. Bukan definisi textbook.

| File | Isi |
| --- | --- |
| [01-fondasi.md](01-fondasi.md) | Struktur project, konfigurasi, migrasi, transaksi lewat context |
| [02-auth-security.md](02-auth-security.md) | bcrypt, JWT access/refresh, timing attack, middleware role |
| [03-master-cache.md](03-master-cache.md) | Data acuan, cache Redis dan invalidasinya, kolom TIME |
| [04-appointment.md](04-appointment.md) | Kuota, nomor antrian, race condition, state machine, idempotency |
| [05-medical-record.md](05-medical-record.md) | Rekam medis, dependency inversion antar modul, hak akses data medis |
| [06-testing-devops.md](06-testing-devops.md) | Unit vs integrasi, test konkurensi, Docker, CI |

## Tiga hal yang paling sering ditanya

1. **"Dua pasien klik booking bersamaan, kenapa nomornya tidak kembar?"**
   → [04-appointment.md](04-appointment.md). Jawaban singkat: baris jadwal dikunci
   `SELECT ... FOR UPDATE` di dalam satu transaksi, dan database punya unique index
   `(schedule_id, appointment_date, queue_no)` sebagai jaring terakhir.

2. **"Kenapa monolith, bukan microservice?"**
   → [01-fondasi.md](01-fondasi.md). Satu rumah sakit dengan puluhan dokter tidak butuh
   service terpisah; yang dibutuhkan batas modul yang jelas, dan itu sudah ada.

3. **"Bagaimana kamu tahu kodenya benar?"**
   → [06-testing-devops.md](06-testing-devops.md). 88 unit test + 22 test integrasi dengan
   Postgres & Redis asli, termasuk dua test konkurensi; empat bug nyata ditemukan test ini.
