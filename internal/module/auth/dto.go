// Package auth menangani registrasi pasien, login, refresh token, dan profil user yang login.
package auth

import (
	"github.com/google/uuid"

	"github.com/aulansah/medikita-api/internal/security"
)

type RegisterRequest struct {
	Email     string `json:"email" validate:"required,email,max=150"`
	Password  string `json:"password" validate:"required,min=8,max=72"`
	Name      string `json:"name" validate:"required,max=100"`
	NIK       string `json:"nik" validate:"required,len=16,numeric"`
	BirthDate string `json:"birthDate" validate:"required,isodate"`
	Gender    string `json:"gender" validate:"required,oneof=MALE FEMALE"`
	Phone     string `json:"phone" validate:"required,min=8,max=20"`
	Address   string `json:"address" validate:"omitempty,max=255"`
}

type LoginRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refreshToken" validate:"required"`
}

type TokenResponse struct {
	AccessToken  string        `json:"accessToken"`
	RefreshToken string        `json:"refreshToken"`
	TokenType    string        `json:"tokenType"`
	ExpiresIn    int64         `json:"expiresIn"`
	Role         security.Role `json:"role"`
}

type MeResponse struct {
	UserID     uuid.UUID     `json:"userId"`
	Email      string        `json:"email"`
	Role       security.Role `json:"role"`
	Name       string        `json:"name"`
	PatientID  *uuid.UUID    `json:"patientId,omitempty"`
	DoctorID   *uuid.UUID    `json:"doctorId,omitempty"`
	NIK        string        `json:"nik,omitempty"`
	Phone      string        `json:"phone,omitempty"`
	BirthDate  string        `json:"birthDate,omitempty"`
	Address    string        `json:"address,omitempty"`
	Polyclinic string        `json:"polyclinic,omitempty"`
}

type UpdateProfileRequest struct {
	Name    string `json:"name" validate:"required,max=100"`
	Phone   string `json:"phone" validate:"required,min=8,max=20"`
	Address string `json:"address" validate:"omitempty,max=255"`
}
