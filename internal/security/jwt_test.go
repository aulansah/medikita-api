package security

import (
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testSecret = "rahasia-jwt-medikita-minimal-32-karakter"

func newManager(now time.Time) *TokenManager {
	return NewTokenManager(testSecret, "medikita-api", 15*time.Minute, 24*time.Hour).
		WithClock(func() time.Time { return now })
}

func TestIssueDanParse(t *testing.T) {
	now := time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC)
	m := newManager(now)
	userID := uuid.New()

	pair, err := m.Issue(userID, RoleDoctor)
	require.NoError(t, err)
	assert.Equal(t, int64(900), pair.ExpiresIn)
	assert.NotEqual(t, pair.AccessToken, pair.RefreshToken)

	claims, err := m.Parse(pair.AccessToken, TokenAccess)
	require.NoError(t, err)
	assert.Equal(t, userID, claims.UserID)
	assert.Equal(t, RoleDoctor, claims.Role)
	assert.Equal(t, TokenAccess, claims.TokenType)
	assert.Equal(t, userID.String(), claims.Subject)
	assert.Equal(t, "medikita-api", claims.Issuer)

	refreshClaims, err := m.Parse(pair.RefreshToken, TokenRefresh)
	require.NoError(t, err)
	assert.Equal(t, TokenRefresh, refreshClaims.TokenType)
}

func TestParseMenolakJenisTokenYangSalah(t *testing.T) {
	m := newManager(time.Now())
	pair, err := m.Issue(uuid.New(), RolePatient)
	require.NoError(t, err)

	_, err = m.Parse(pair.RefreshToken, TokenAccess)
	assert.ErrorIs(t, err, ErrWrongType, "refresh token tidak boleh dipakai sebagai access token")

	_, err = m.Parse(pair.AccessToken, TokenRefresh)
	assert.ErrorIs(t, err, ErrWrongType)
}

func TestParseTokenKedaluwarsa(t *testing.T) {
	now := time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC)
	m := newManager(now)
	pair, err := m.Issue(uuid.New(), RolePatient)
	require.NoError(t, err)

	// Masih berlaku pada menit ke-14.
	m.WithClock(func() time.Time { return now.Add(14 * time.Minute) })
	_, err = m.Parse(pair.AccessToken, TokenAccess)
	require.NoError(t, err)

	// Lewat 15 menit: kedaluwarsa, dan errornya dibedakan supaya klien tahu harus refresh.
	m.WithClock(func() time.Time { return now.Add(16 * time.Minute) })
	_, err = m.Parse(pair.AccessToken, TokenAccess)
	assert.ErrorIs(t, err, ErrTokenExpired)
}

func TestParseMenolakSecretLain(t *testing.T) {
	m := newManager(time.Now())
	pair, err := m.Issue(uuid.New(), RoleAdmin)
	require.NoError(t, err)

	other := NewTokenManager("secret-lain-yang-panjang-sekali-sekali", "medikita-api",
		time.Minute, time.Hour)
	_, err = other.Parse(pair.AccessToken, TokenAccess)
	assert.ErrorIs(t, err, ErrTokenInvalid)
}

func TestParseMenolakIssuerLain(t *testing.T) {
	m := newManager(time.Now())
	pair, err := m.Issue(uuid.New(), RoleAdmin)
	require.NoError(t, err)

	other := NewTokenManager(testSecret, "aplikasi-lain", time.Minute, time.Hour)
	_, err = other.Parse(pair.AccessToken, TokenAccess)
	assert.ErrorIs(t, err, ErrTokenInvalid, "token dari issuer lain harus ditolak")
}

// TestParseMenolakAlgNone menutup celah klasik JWT: token tanpa tanda tangan.
func TestParseMenolakAlgNone(t *testing.T) {
	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   uuid.NewString(),
			Issuer:    "medikita-api",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
		UserID: uuid.New(), Role: RoleAdmin, TokenType: TokenAccess,
	}
	unsigned, err := jwt.NewWithClaims(jwt.SigningMethodNone, claims).
		SignedString(jwt.UnsafeAllowNoneSignatureType)
	require.NoError(t, err)

	m := newManager(time.Now())
	_, err = m.Parse(unsigned, TokenAccess)
	assert.ErrorIs(t, err, ErrTokenInvalid)
}

func TestParseMenolakTokenRusak(t *testing.T) {
	m := newManager(time.Now())
	pair, err := m.Issue(uuid.New(), RolePatient)
	require.NoError(t, err)

	parts := strings.Split(pair.AccessToken, ".")
	require.Len(t, parts, 3)
	tampered := parts[0] + "." + parts[1] + ".xxxx"

	for _, token := range []string{"", "bukan-token", tampered} {
		_, err := m.Parse(token, TokenAccess)
		assert.ErrorIs(t, err, ErrTokenInvalid, "token %q harus ditolak", token)
	}
}

func TestParseMenolakRoleTidakDikenal(t *testing.T) {
	now := time.Now()
	m := newManager(now)
	token, err := m.sign(uuid.New(), Role("SUPERUSER"), TokenAccess, time.Hour)
	require.NoError(t, err)

	_, err = m.Parse(token, TokenAccess)
	assert.ErrorIs(t, err, ErrTokenInvalid, "role di luar daftar tidak boleh lolos")
}

func TestRoleValid(t *testing.T) {
	assert.True(t, RolePatient.Valid())
	assert.True(t, RoleDoctor.Valid())
	assert.True(t, RoleAdmin.Valid())
	assert.False(t, Role("").Valid())
	assert.False(t, Role("patient").Valid(), "perbandingan role bersifat case sensitive")
}
