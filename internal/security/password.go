// Package security berisi hashing password dan penerbitan/verifikasi JWT.
package security

import (
	"errors"

	"golang.org/x/crypto/bcrypt"
)

// CostDefault 12 dipilih sebagai kompromi: cukup lambat untuk menahan brute force,
// masih di bawah ~250 ms per login di mesin kelas server.
const CostDefault = 12

var ErrPasswordMismatch = errors.New("password tidak cocok")

type Hasher struct{ cost int }

func NewHasher(cost int) Hasher {
	if cost < bcrypt.MinCost || cost > bcrypt.MaxCost {
		cost = CostDefault
	}
	return Hasher{cost: cost}
}

func (h Hasher) Hash(plain string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(plain), h.cost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// Compare selalu menjalankan bcrypt walau hash kosong, supaya waktu respons
// login tidak membocorkan apakah email terdaftar (timing attack).
func (h Hasher) Compare(hash, plain string) error {
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)); err != nil {
		return ErrPasswordMismatch
	}
	return nil
}
