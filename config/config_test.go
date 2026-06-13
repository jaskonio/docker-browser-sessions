package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/docker-navigator/docker-session/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const validJSON = `{
	"browsers": {
		"chrome": {
			"default": "120.0",
			"versions": {
				"120.0": {"image": "selenoid/chrome:120.0", "port": "4444"}
			}
		}
	},
	"playwright": {
		"1.60.0": {
			"image": "mcr.microsoft.com/playwright:v1.60.0-noble",
			"command": ["npx", "playwright@1.60.0", "run-server", "--port", "3000", "--host", "0.0.0.0"],
			"port": "3000"
		}
	}
}`

func writeTempConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "browsers.json")
	require.NoError(t, os.WriteFile(path, []byte(content), 0644))
	return path
}

func TestLoad_ValidJSON(t *testing.T) {
	cfg, err := config.Load(writeTempConfig(t, validJSON))
	require.NoError(t, err)
	assert.Contains(t, cfg.Browsers, "chrome")
	assert.Contains(t, cfg.Playwright, "1.60.0")
}

func TestLoad_MalformedJSON(t *testing.T) {
	_, err := config.Load(writeTempConfig(t, `{not valid`))
	assert.Error(t, err)
}

func TestLoad_FileNotFound(t *testing.T) {
	_, err := config.Load("/nonexistent/browsers.json")
	assert.Error(t, err)
}

func TestFindBrowser_ExactVersionFound(t *testing.T) {
	cfg, err := config.Load(writeTempConfig(t, validJSON))
	require.NoError(t, err)

	v, ok := cfg.FindBrowser("chrome", "120.0")
	assert.True(t, ok)
	assert.Equal(t, "selenoid/chrome:120.0", v.Image)
	assert.Equal(t, "4444", v.Port)
}

func TestFindBrowser_UnknownVersionReturnsFalse(t *testing.T) {
	cfg, err := config.Load(writeTempConfig(t, validJSON))
	require.NoError(t, err)

	_, ok := cfg.FindBrowser("chrome", "999.0")
	assert.False(t, ok)
}

func TestFindBrowser_UnknownBrowserReturnsFalse(t *testing.T) {
	cfg, err := config.Load(writeTempConfig(t, validJSON))
	require.NoError(t, err)

	_, ok := cfg.FindBrowser("firefox", "120.0")
	assert.False(t, ok)
}

func TestFindPlaywright_ExactVersionFound(t *testing.T) {
	cfg, err := config.Load(writeTempConfig(t, validJSON))
	require.NoError(t, err)

	v, ok := cfg.FindPlaywright("1.60.0")
	assert.True(t, ok)
	assert.Equal(t, "mcr.microsoft.com/playwright:v1.60.0-noble", v.Image)
	assert.Equal(t, "3000", v.Port)
}

func TestFindPlaywright_UnknownVersionReturnsFalse(t *testing.T) {
	cfg, err := config.Load(writeTempConfig(t, validJSON))
	require.NoError(t, err)

	_, ok := cfg.FindPlaywright("1.99.0")
	assert.False(t, ok)
}
