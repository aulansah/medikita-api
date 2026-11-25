package auth

import (
	"context"
	"errors"
	"strings"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/aulansah/medikita-api/internal/database"
	"github.com/aulansah/medikita-api/internal/httpx"
	"github.com/aulansah/medikita-api/internal/model"
	"github.com/aulansah/medikita-api/internal/module/master"
	"github.com/aulansah/medikita-api/internal/module/patient"
	"github.com/aulansah/medikita-api/internal/module/user"
	"github.com/aulansah/medikita-api/internal/security"
)

type Service struct {
	users    user.Repository
	patients patient.Repository
	master   master.Repository
	hasher   security.Hasher
	tokens   *security.TokenManager
	tx       database.TxManager
	log      *zap.Logger
}

func NewService(users user.Repository, patients patient.Repository, masterRepo master.Repository,
	hasher security.Hasher, tokens *security.TokenManager, tx database.TxManager, log *zap.Logger) *Service {
	return &Service{users: users, patients: patients, master: masterRepo,
		hasher: hasher, tokens: tokens, tx: tx, log: log}
}

// Register membuat akun pasien beserta profilnya dalam satu transaksi.
func (s *Service) Register(ctx context.Context, req RegisterRequest) (*TokenResponse, error) {
	birthDate, err := model.ParseDate(req.BirthDate)
	if err != nil {
		return nil, httpx.Validation(err.Error())
	}
	email := strings.TrimSpace(req.Email)

	var created *user.User
	err = s.tx.Do(ctx, func(ctx context.Context) error {
		exists, err := s.users.ExistsByEmail(ctx, email)
		if err != nil {
			return err
		}
		if exists {
			return httpx.New(httpx.CodeConflict, "Email sudah terdaftar")
		}
		nikUsed, err := s.patients.ExistsByNIK(ctx, req.NIK)
		if err != nil {
			return err
		}
		if nikUsed {
			return httpx.New(httpx.CodeConflict, "NIK sudah terdaftar")
		}
		hash, err := s.hasher.Hash(req.Password)
		if err != nil {
			return err
		}
		u := user.New(email, hash, security.RolePatient)
		if err := s.users.Create(ctx, u); err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return httpx.New(httpx.CodeConflict, "Email sudah terdaftar")
			}
			return err
		}
		p := &patient.Patient{
			UserID:    u.ID,
			NIK:       req.NIK,
			Name:      strings.TrimSpace(req.Name),
			BirthDate: birthDate,
			Gender:    patient.Gender(req.Gender),
			Phone:     strings.TrimSpace(req.Phone),
			Address:   strings.TrimSpace(req.Address),
		}
		if err := s.patients.Create(ctx, p); err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return httpx.New(httpx.CodeConflict, "NIK sudah terdaftar")
			}
			return err
		}
		created = u
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.issue(created)
}

// Login sengaja memberi pesan sama untuk email salah maupun password salah,
// supaya tidak bisa dipakai menebak email mana yang terdaftar.
func (s *Service) Login(ctx context.Context, req LoginRequest) (*TokenResponse, error) {
	const generic = "Email atau password salah"
	u, err := s.users.FindByEmail(ctx, req.Email)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			// Tetap jalankan bcrypt dengan hash dummy supaya waktu respons mirip.
			_ = s.hasher.Compare("$2a$12$GraMQdhdCpUtgCXbXIFBvOeo7jY1xgeGiLoc7gXsSUHztBUPVQT/a", req.Password)
			return nil, httpx.New(httpx.CodeUnauthorized, generic)
		}
		return nil, err
	}
	if err := s.hasher.Compare(u.PasswordHash, req.Password); err != nil {
		return nil, httpx.New(httpx.CodeUnauthorized, generic)
	}
	if !u.IsActive {
		return nil, httpx.New(httpx.CodeForbidden, "Akun ini sedang dinonaktifkan")
	}
	return s.issue(u)
}

// Refresh menukar refresh token dengan pasangan token baru (rotasi).
func (s *Service) Refresh(ctx context.Context, req RefreshRequest) (*TokenResponse, error) {
	claims, err := s.tokens.Parse(req.RefreshToken, security.TokenRefresh)
	if err != nil {
		return nil, httpx.New(httpx.CodeUnauthorized, "Refresh token tidak valid atau sudah kedaluwarsa")
	}
	u, err := s.users.FindByID(ctx, claims.UserID)
	if err != nil {
		return nil, httpx.New(httpx.CodeUnauthorized, "Akun tidak ditemukan")
	}
	if !u.IsActive {
		return nil, httpx.New(httpx.CodeForbidden, "Akun ini sedang dinonaktifkan")
	}
	return s.issue(u)
}

func (s *Service) issue(u *user.User) (*TokenResponse, error) {
	pair, err := s.tokens.Issue(u.ID, u.Role)
	if err != nil {
		return nil, httpx.Wrap(httpx.CodeInternal, "Gagal membuat token", err)
	}
	return &TokenResponse{
		AccessToken:  pair.AccessToken,
		RefreshToken: pair.RefreshToken,
		TokenType:    "Bearer",
		ExpiresIn:    pair.ExpiresIn,
		Role:         u.Role,
	}, nil
}

// Me menggabungkan data akun dengan profil sesuai role-nya.
func (s *Service) Me(ctx context.Context, claims security.Claims) (*MeResponse, error) {
	u, err := s.users.FindByID(ctx, claims.UserID)
	if err != nil {
		return nil, httpx.NotFound("User")
	}
	res := &MeResponse{UserID: u.ID, Email: u.Email, Role: u.Role}
	switch u.Role {
	case security.RolePatient:
		p, err := s.patients.FindByUserID(ctx, u.ID)
		if err != nil {
			return nil, httpx.NotFound("Profil pasien")
		}
		res.Name = p.Name
		res.PatientID = &p.ID
		res.NIK = p.NIK
		res.Phone = p.Phone
		res.BirthDate = p.BirthDateString()
		res.Address = p.Address
	case security.RoleDoctor:
		d, err := s.master.FindDoctorByUserID(ctx, u.ID)
		if err != nil {
			return nil, httpx.NotFound("Profil dokter")
		}
		res.Name = d.Name
		res.DoctorID = &d.ID
		if d.Polyclinic != nil {
			res.Polyclinic = d.Polyclinic.Name
		}
	case security.RoleAdmin:
		res.Name = "Administrator"
	}
	return res, nil
}

// UpdateProfile dipakai pasien untuk memperbarui kontaknya sendiri.
func (s *Service) UpdateProfile(ctx context.Context, claims security.Claims, req UpdateProfileRequest) (*MeResponse, error) {
	if claims.Role != security.RolePatient {
		return nil, httpx.Forbidden()
	}
	p, err := s.patients.FindByUserID(ctx, claims.UserID)
	if err != nil {
		return nil, httpx.NotFound("Profil pasien")
	}
	p.Name = strings.TrimSpace(req.Name)
	p.Phone = strings.TrimSpace(req.Phone)
	p.Address = strings.TrimSpace(req.Address)
	if err := s.patients.Update(ctx, p); err != nil {
		return nil, err
	}
	return s.Me(ctx, claims)
}
