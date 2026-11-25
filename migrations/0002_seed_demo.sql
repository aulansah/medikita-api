-- 0002: data demo supaya API langsung bisa dicoba (password semua akun: Demo12345!).
-- Idempotent: ON CONFLICT DO NOTHING, jadi aman dijalankan ulang di DEV/QA.

INSERT INTO users (email, password_hash, role) VALUES
    ('admin@demo.id',       '$2a$12$GraMQdhdCpUtgCXbXIFBvOeo7jY1xgeGiLoc7gXsSUHztBUPVQT/a', 'ADMIN'),
    ('dokter@demo.id',      '$2a$12$GraMQdhdCpUtgCXbXIFBvOeo7jY1xgeGiLoc7gXsSUHztBUPVQT/a', 'DOCTOR'),
    ('dokter.anak@demo.id', '$2a$12$GraMQdhdCpUtgCXbXIFBvOeo7jY1xgeGiLoc7gXsSUHztBUPVQT/a', 'DOCTOR'),
    ('dokter.gigi@demo.id', '$2a$12$GraMQdhdCpUtgCXbXIFBvOeo7jY1xgeGiLoc7gXsSUHztBUPVQT/a', 'DOCTOR'),
    ('pasien@demo.id',      '$2a$12$GraMQdhdCpUtgCXbXIFBvOeo7jY1xgeGiLoc7gXsSUHztBUPVQT/a', 'PATIENT')
ON CONFLICT DO NOTHING;

INSERT INTO polyclinics (code, name, description) VALUES
    ('POLI-UMUM', 'Poli Umum', 'Pemeriksaan umum dan rujukan awal'),
    ('POLI-ANAK', 'Poli Anak', 'Kesehatan anak dan imunisasi'),
    ('POLI-GIGI', 'Poli Gigi', 'Perawatan gigi dan mulut'),
    ('POLI-KAND', 'Poli Kandungan', 'Kehamilan dan kesehatan reproduksi')
ON CONFLICT DO NOTHING;

INSERT INTO doctors (user_id, polyclinic_id, name, specialization, str_number)
SELECT u.id, p.id, d.name, d.specialization, d.str
FROM (VALUES
    ('dokter@demo.id',      'POLI-UMUM', 'dr. Sari Wulandari',      'Dokter Umum',     'STR-DUMMY-0001'),
    ('dokter.anak@demo.id', 'POLI-ANAK', 'dr. Bima Pratama, Sp.A',  'Spesialis Anak',  'STR-DUMMY-0002'),
    ('dokter.gigi@demo.id', 'POLI-GIGI', 'drg. Nadia Putri',        'Dokter Gigi',     'STR-DUMMY-0003')
) AS d(email, poli, name, specialization, str)
JOIN users u ON u.email = d.email
JOIN polyclinics p ON p.code = d.poli
ON CONFLICT DO NOTHING;

-- dr. Sari: Senin-Sabtu 08:00-12:00 (kuota 20)
INSERT INTO doctor_schedules (doctor_id, day_of_week, start_time, end_time, quota)
SELECT d.id, dow, TIME '08:00', TIME '12:00', 20
FROM doctors d, generate_series(1, 6) AS dow
WHERE d.str_number = 'STR-DUMMY-0001'
ON CONFLICT DO NOTHING;

-- dr. Bima: Senin, Rabu, Jumat 14:00-17:00 (kuota 10)
INSERT INTO doctor_schedules (doctor_id, day_of_week, start_time, end_time, quota)
SELECT d.id, dow, TIME '14:00', TIME '17:00', 10
FROM doctors d, unnest(ARRAY[1, 3, 5]) AS dow
WHERE d.str_number = 'STR-DUMMY-0002'
ON CONFLICT DO NOTHING;

-- drg. Nadia: Selasa, Kamis 09:00-12:00 (kuota 8)
INSERT INTO doctor_schedules (doctor_id, day_of_week, start_time, end_time, quota)
SELECT d.id, dow, TIME '09:00', TIME '12:00', 8
FROM doctors d, unnest(ARRAY[2, 4]) AS dow
WHERE d.str_number = 'STR-DUMMY-0003'
ON CONFLICT DO NOTHING;

INSERT INTO patients (user_id, nik, name, birth_date, gender, phone, address)
SELECT u.id, '3276010101900001', 'Budi Santoso', DATE '1990-01-01', 'MALE', '081200000001', 'Depok, Jawa Barat'
FROM users u WHERE u.email = 'pasien@demo.id'
ON CONFLICT DO NOTHING;

INSERT INTO medicines (code, name, unit, stock) VALUES
    ('OBT-0001', 'Paracetamol 500 mg', 'tablet', 1000),
    ('OBT-0002', 'Amoxicillin 500 mg', 'kapsul', 500),
    ('OBT-0003', 'Ibuprofen 400 mg', 'tablet', 500),
    ('OBT-0004', 'Cetirizine 10 mg', 'tablet', 300),
    ('OBT-0005', 'Omeprazole 20 mg', 'kapsul', 300),
    ('OBT-0006', 'Antasida Doen', 'tablet', 400),
    ('OBT-0007', 'Ambroxol 30 mg', 'tablet', 300),
    ('OBT-0008', 'Vitamin B Complex', 'tablet', 600),
    ('OBT-0009', 'Oralit', 'sachet', 250),
    ('OBT-0010', 'Salbutamol 2 mg', 'tablet', 200)
ON CONFLICT DO NOTHING;
