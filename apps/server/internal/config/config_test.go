package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func load(values map[string]string) (Config, error) {
	return Load(func(name string) string { return values[name] })
}

func TestProductionRefusesUnsafeSettings(t *testing.T) {
	_, err := load(map[string]string{"DATABASE_URL": "postgres://x", "DEV_LOGIN": "true"})
	require.Error(t, err)
	assert.ErrorContains(t, err, "DEV_LOGIN")
	assert.ErrorContains(t, err, "GOOGLE_CLIENT_ID")
	assert.ErrorContains(t, err, "WEB_ORIGINS")
}

func TestAllowedEmails(t *testing.T) {
	values := map[string]string{"DATABASE_URL": "postgres://x", "APP_ENV": "development"}
	cfg, err := load(values)
	require.NoError(t, err)
	assert.Empty(t, cfg.AllowedEmails)

	values["ALLOWED_EMAILS"] = " a@example.test, b@example.test ,"
	cfg, err = load(values)
	require.NoError(t, err)
	assert.Equal(t, []string{"a@example.test", "b@example.test"}, cfg.AllowedEmails)
}

func TestAIIsOffWithoutAKey(t *testing.T) {
	cfg, err := load(map[string]string{"DATABASE_URL": "postgres://x", "APP_ENV": "development", "AI_MODEL": "m"})
	require.NoError(t, err)
	assert.False(t, cfg.AI.Enabled)
	assert.False(t, cfg.Production)
}
