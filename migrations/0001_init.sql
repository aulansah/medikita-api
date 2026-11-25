-- 0001: skema awal Medikita API.
-- Aturan: file migrasi yang sudah jalan TIDAK boleh diubah (checksum dicek runner). Perubahan = file baru.

CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email         VARCHAR(150) NOT NULL,
    password_hash VARCHAR(100) NOT NULL,
    role          VARCHAR(20)  NOT NULL,
    is_active     BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at    TIMESTAMPTZ,
    CONSTRAINT ck_users_role CHECK (role IN ('PATIENT', 'DOCTOR', 'ADMIN'))
);
-- Unique parsial: email boleh dipakai ulang setelah akun lama di-soft delete.
CREATE UNIQUE INDEX uq_users_email ON users (lower(email)) WHERE deleted_at IS NULL;
CREATE INDEX ix_users_deleted_at ON users (deleted_at);

CREATE TABLE patients (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID         NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    nik        VARCHAR(16)  NOT NULL,
    name       VARCHAR(100) NOT NULL,
    birth_date DATE         NOT NULL,
    gender     VARCHAR(10)  NOT NULL,
    phone      VARCHAR(20)  NOT NULL,
    address    TEXT,
    created_at TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT ck_patients_gender CHECK (gender IN ('MALE', 'FEMALE')),
    CONSTRAINT ck_patients_nik CHECK (nik ~ '^[0-9]{16}$')
);
CREATE UNIQUE INDEX uq_patients_user ON patients (user_id) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX uq_patients_nik ON patients (nik) WHERE deleted_at IS NULL;

CREATE TABLE polyclinics (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code        VARCHAR(20)  NOT NULL,
    name        VARCHAR(100) NOT NULL,
    description TEXT,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at  TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_polyclinics_code ON polyclinics (code) WHERE deleted_at IS NULL;

CREATE TABLE doctors (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        UUID         NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    polyclinic_id  UUID         NOT NULL REFERENCES polyclinics (id),
    name           VARCHAR(100) NOT NULL,
    specialization VARCHAR(100) NOT NULL,
    str_number     VARCHAR(50),
    is_active      BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at     TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_doctors_user ON doctors (user_id) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX uq_doctors_str ON doctors (str_number) WHERE str_number IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX ix_doctors_polyclinic ON doctors (polyclinic_id) WHERE deleted_at IS NULL;

CREATE TABLE doctor_schedules (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    doctor_id   UUID        NOT NULL REFERENCES doctors (id) ON DELETE CASCADE,
    day_of_week SMALLINT    NOT NULL,
    start_time  TIME        NOT NULL,
    end_time    TIME        NOT NULL,
    quota       INTEGER     NOT NULL,
    is_active   BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at  TIMESTAMPTZ,
    CONSTRAINT ck_schedules_day CHECK (day_of_week BETWEEN 1 AND 7),
    CONSTRAINT ck_schedules_time CHECK (end_time > start_time),
    CONSTRAINT ck_schedules_quota CHECK (quota > 0)
);
CREATE INDEX ix_schedules_doctor_day ON doctor_schedules (doctor_id, day_of_week) WHERE deleted_at IS NULL;

CREATE TABLE medicines (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code       VARCHAR(20)  NOT NULL,
    name       VARCHAR(150) NOT NULL,
    unit       VARCHAR(30)  NOT NULL,
    stock      INTEGER      NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT ck_medicines_stock CHECK (stock >= 0)
);
CREATE UNIQUE INDEX uq_medicines_code ON medicines (code) WHERE deleted_at IS NULL;
CREATE INDEX ix_medicines_name ON medicines (lower(name));

CREATE TABLE appointments (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code             VARCHAR(40) NOT NULL,
    patient_id       UUID        NOT NULL REFERENCES patients (id),
    schedule_id      UUID        NOT NULL REFERENCES doctor_schedules (id),
    appointment_date DATE        NOT NULL,
    queue_no         INTEGER     NOT NULL,
    status           VARCHAR(20) NOT NULL DEFAULT 'BOOKED',
    complaint        TEXT,
    idempotency_key  VARCHAR(80),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at       TIMESTAMPTZ,
    CONSTRAINT ck_appointments_status CHECK (status IN ('BOOKED', 'CHECKED_IN', 'IN_PROGRESS', 'DONE', 'CANCELLED')),
    CONSTRAINT ck_appointments_queue_no CHECK (queue_no > 0)
);
CREATE UNIQUE INDEX uq_appointments_code ON appointments (code);
-- Nomor antrian unik per slot, termasuk yang dibatalkan, supaya nomor tidak pernah dipakai ulang.
CREATE UNIQUE INDEX uq_appointments_queue ON appointments (schedule_id, appointment_date, queue_no);
-- Satu pasien satu booking aktif per slot; setelah batal boleh booking lagi.
CREATE UNIQUE INDEX uq_appointments_patient_slot ON appointments (patient_id, schedule_id, appointment_date)
    WHERE status <> 'CANCELLED' AND deleted_at IS NULL;
-- Pengaman request ganda dari klien (retry jaringan): kunci idempotency unik per pasien.
CREATE UNIQUE INDEX uq_appointments_idempotency ON appointments (patient_id, idempotency_key)
    WHERE idempotency_key IS NOT NULL;
CREATE INDEX ix_appointments_slot_date ON appointments (schedule_id, appointment_date);
CREATE INDEX ix_appointments_patient ON appointments (patient_id, appointment_date DESC);

CREATE TABLE medical_records (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    appointment_id UUID         NOT NULL REFERENCES appointments (id) ON DELETE CASCADE,
    anamnesis      TEXT,
    diagnosis      VARCHAR(255) NOT NULL,
    icd10_code     VARCHAR(10),
    notes          TEXT,
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at     TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_medical_records_appointment ON medical_records (appointment_id) WHERE deleted_at IS NULL;

CREATE TABLE prescriptions (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    medical_record_id UUID        NOT NULL REFERENCES medical_records (id) ON DELETE CASCADE,
    notes             TEXT,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at        TIMESTAMPTZ
);
CREATE UNIQUE INDEX uq_prescriptions_record ON prescriptions (medical_record_id) WHERE deleted_at IS NULL;

CREATE TABLE prescription_items (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    prescription_id UUID         NOT NULL REFERENCES prescriptions (id) ON DELETE CASCADE,
    medicine_id     UUID         NOT NULL REFERENCES medicines (id),
    dosage          VARCHAR(100) NOT NULL,
    quantity        INTEGER      NOT NULL,
    instructions    VARCHAR(255),
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deleted_at      TIMESTAMPTZ,
    CONSTRAINT ck_prescription_items_qty CHECK (quantity > 0)
);
CREATE INDEX ix_prescription_items_prescription ON prescription_items (prescription_id);
