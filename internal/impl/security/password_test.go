package security_test

import (
	"testing"

	"github.com/alexedwards/argon2id"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nikimonax/go-smart-meets/internal/impl/security"
)

// fastArgon2Params keeps the hashing fast in tests; the real service
// uses the defaults.
func fastArgon2Params() *argon2id.Params {
	return &argon2id.Params{
		Memory:      8 * 1024,
		Iterations:  1,
		Parallelism: 1,
		SaltLength:  16,
		KeyLength:   32,
	}
}

func TestArgon2dPasswordHashing(t *testing.T) {
	t.Parallel()

	hashing := security.NewArgon2dPasswordHashing(fastArgon2Params())

	hash, err := hashing.CalculateHash("secret")

	require.NoError(t, err)
	assert.NotEqual(t, "secret", hash)
	assert.Contains(t, hash, "$argon2id$")

	t.Run("verify accepts the right password", func(t *testing.T) {
		t.Parallel()

		match, err := hashing.Verify("secret", hash)

		require.NoError(t, err)
		assert.True(t, match)
	})

	t.Run("verify rejects a wrong password", func(t *testing.T) {
		t.Parallel()

		match, err := hashing.Verify("not-the-secret", hash)

		require.NoError(t, err)
		assert.False(t, match)
	})
}

func TestNewArgon2dPasswordHashingDefaults(t *testing.T) {
	t.Parallel()

	// nil params must fall back to the library defaults; only check a
	// round trip to keep the slow default parameters out of the hot path
	hashing := security.NewArgon2dPasswordHashing(nil)

	hash, err := hashing.CalculateHash("secret")
	require.NoError(t, err)

	match, err := hashing.Verify("secret", hash)
	require.NoError(t, err)
	assert.True(t, match)
}

func TestWagslanePasswordValidation(t *testing.T) {
	t.Parallel()

	validator := security.NewWagslanePasswordValidation(nil)

	t.Run("strong password passes", func(t *testing.T) {
		t.Parallel()

		assert.NoError(t, validator.CheckStrength("correct horse battery staple"))
	})

	t.Run("weak password is rejected", func(t *testing.T) {
		t.Parallel()

		assert.Error(t, validator.CheckStrength("abc"))
	})
}

func TestPasswordSecurityImpl(t *testing.T) {
	t.Parallel()

	impl := security.NewPasswordSecurity(
		security.NewArgon2dPasswordHashing(fastArgon2Params()),
		security.NewWagslanePasswordValidation(nil),
	)

	hash, err := impl.CalculateHash("correct horse battery staple")
	require.NoError(t, err)

	match, err := impl.Verify("correct horse battery staple", hash)
	require.NoError(t, err)
	assert.True(t, match)

	assert.Error(t, impl.CheckStrength("abc"))
}
