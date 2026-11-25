package security

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func TestHashDanCompare(t *testing.T) {
	// Cost rendah khusus test supaya cepat; produksi memakai CostDefault.
	h := NewHasher(bcrypt.MinCost)

	hash, err := h.Hash("Demo12345!")
	require.NoError(t, err)
	assert.NotEqual(t, "Demo12345!", hash)
	assert.True(t, strings.HasPrefix(hash, "$2"), "hash harus format bcrypt, dapat %q", hash)

	require.NoError(t, h.Compare(hash, "Demo12345!"))
	assert.ErrorIs(t, h.Compare(hash, "Demo12345"), ErrPasswordMismatch)
	assert.ErrorIs(t, h.Compare(hash, "demo12345!"), ErrPasswordMismatch, "password case sensitive")
	assert.ErrorIs(t, h.Compare(hash, ""), ErrPasswordMismatch)
}

func TestHashSelaluBerbeda(t *testing.T) {
	h := NewHasher(bcrypt.MinCost)
	a, err := h.Hash("samasama")
	require.NoError(t, err)
	b, err := h.Hash("samasama")
	require.NoError(t, err)

	assert.NotEqual(t, a, b, "salt acak membuat dua hash berbeda untuk password yang sama")
	require.NoError(t, h.Compare(a, "samasama"))
	require.NoError(t, h.Compare(b, "samasama"))
}

func TestCompareHashRusak(t *testing.T) {
	h := NewHasher(bcrypt.MinCost)
	assert.Error(t, h.Compare("bukan-hash-bcrypt", "apa-saja"))
}

// TestHashSeedDemoCocok menjaga agar hash di migrations/0002_seed_demo.sql tetap
// bisa dipakai login dengan password demo yang didokumentasikan di README.
func TestHashSeedDemoCocok(t *testing.T) {
	const seedHash = "$2a$12$GraMQdhdCpUtgCXbXIFBvOeo7jY1xgeGiLoc7gXsSUHztBUPVQT/a"
	h := NewHasher(CostDefault)
	require.NoError(t, h.Compare(seedHash, "Demo12345!"))
	assert.ErrorIs(t, h.Compare(seedHash, "Demo12345"), ErrPasswordMismatch)
}

func TestCostDefault(t *testing.T) {
	assert.GreaterOrEqual(t, CostDefault, 12, "cost minimal 12 agar brute force mahal")
	h := NewHasher(0) // cost di luar rentang jatuh ke CostDefault
	hash, err := h.Hash("Demo12345!")
	require.NoError(t, err)
	cost, err := bcrypt.Cost([]byte(hash))
	require.NoError(t, err)
	assert.Equal(t, CostDefault, cost, "cost tidak valid harus jatuh ke CostDefault")
}
