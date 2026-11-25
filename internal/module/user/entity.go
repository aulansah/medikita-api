// Package user menangani akun login (tabel users) yang dipakai semua role.
package user

import (
	"github.com/aulansah/medikita-api/internal/model"
	"github.com/aulansah/medikita-api/internal/security"
)

type User struct {
	model.Base
	Email        string        `gorm:"size:150;not null" json:"email"`
	PasswordHash string        `gorm:"size:100;not null" json:"-"`
	Role         security.Role `gorm:"size:20;not null" json:"role"`
	IsActive     bool          `gorm:"not null;default:true" json:"isActive"`
}

func (User) TableName() string { return "users" }

func New(email, passwordHash string, role security.Role) *User {
	return &User{Email: email, PasswordHash: passwordHash, Role: role, IsActive: true}
}
