package hash_test

import (
	"testing"

	"acquisition_backend/internal/pkg/hash"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func TestHashPassword(t *testing.T) {
	plain := "MySecretPassword123!"
	hashed, err := hash.Password(plain)
	require.NoError(t, err)
	assert.NotEmpty(t, hashed)
	assert.NotEqual(t, plain, hashed)
}

func TestComparePassword_Success(t *testing.T) {
	plain := "MySecretPassword123!"
	hashed, _ := hash.Password(plain)
	assert.True(t, hash.ComparePassword(hashed, plain))
}

func TestComparePassword_WrongPassword(t *testing.T) {
	hashed, _ := hash.Password("correct")
	assert.False(t, hash.ComparePassword(hashed, "wrong"))
}

func TestHashIsDeterministic(t *testing.T) {
	plain := "same-password"
	h1, _ := hash.Password(plain)
	h2, _ := hash.Password(plain)
	assert.Equal(t, h1, h2)
}

func TestIsMD5(t *testing.T) {
	md5Hash, _ := hash.Password("test")
	assert.True(t, hash.IsMD5(md5Hash))
	assert.False(t, hash.IsMD5("short"))
	assert.False(t, hash.IsMD5("$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"))
}

func TestComparePassword_BcryptBackwardCompat(t *testing.T) {
	plain := "LegacyPassword1!"
	bcryptHash, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	require.NoError(t, err)
	assert.True(t, hash.ComparePassword(string(bcryptHash), plain))
	assert.False(t, hash.ComparePassword(string(bcryptHash), "wrong"))
}
