package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidateConfig(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		cfg := Config{}
		cfg.initDefaults()
		cfg.Toph.Token = "keyboardcat"
		cfg.Toph.ContestID = "6502f105025832238e865526"

		err := validateConfig(cfg)
		assert.NoError(t, err)
	})

	t.Run("missing token", func(t *testing.T) {
		cfg := Config{}
		cfg.initDefaults()
		cfg.Toph.ContestID = "6502f105025832238e865526"

		err := validateConfig(cfg)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "missing token")
	})

	t.Run("missing contest ID", func(t *testing.T) {
		cfg := Config{}
		cfg.initDefaults()
		cfg.Toph.Token = "keyboardcat"

		err := validateConfig(cfg)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "missing contest ID")
	})

	t.Run("missing all", func(t *testing.T) {
		cfg := Config{}

		err := validateConfig(cfg)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "missing Toph base URL")
		assert.Contains(t, err.Error(), "missing token")
		assert.Contains(t, err.Error(), "missing contest ID")
	})

	t.Run("invalid contest ID", func(t *testing.T) {
		cfg := Config{}
		cfg.initDefaults()
		cfg.Toph.Token = "keyboardcat"
		cfg.Toph.ContestID = "not-a-valid-id"

		err := validateConfig(cfg)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "invalid contest ID")
	})

	t.Run("contest ID too short", func(t *testing.T) {
		cfg := Config{}
		cfg.initDefaults()
		cfg.Toph.Token = "keyboardcat"
		cfg.Toph.ContestID = "6502f105"

		err := validateConfig(cfg)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "invalid contest ID")
	})

	t.Run("contest ID uppercase rejected", func(t *testing.T) {
		cfg := Config{}
		cfg.initDefaults()
		cfg.Toph.Token = "keyboardcat"
		cfg.Toph.ContestID = "6502F105025832238E865526"

		err := validateConfig(cfg)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "invalid contest ID")
	})

	t.Run("HTTP base URL rejected", func(t *testing.T) {
		cfg := Config{}
		cfg.initDefaults()
		cfg.Toph.BaseURL = "http://toph.co"
		cfg.Toph.Token = "keyboardcat"
		cfg.Toph.ContestID = "6502f105025832238e865526"

		err := validateConfig(cfg)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "Toph base URL must use HTTPS")
	})

	t.Run("HTTP allowed for .localhost", func(t *testing.T) {
		cfg := Config{}
		cfg.initDefaults()
		cfg.Toph.BaseURL = "http://toph.localhost"
		cfg.Toph.Token = "keyboardcat"
		cfg.Toph.ContestID = "6502f105025832238e865526"

		err := validateConfig(cfg)
		assert.NoError(t, err)
	})

	t.Run("HTTP rejected for .local", func(t *testing.T) {
		cfg := Config{}
		cfg.initDefaults()
		cfg.Toph.BaseURL = "http://toph.local"
		cfg.Toph.Token = "keyboardcat"
		cfg.Toph.ContestID = "6502f105025832238e865526"

		err := validateConfig(cfg)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "Toph base URL must use HTTPS")
	})

	t.Run("HTTPS base URL accepted", func(t *testing.T) {
		cfg := Config{}
		cfg.initDefaults()
		cfg.Toph.BaseURL = "https://toph.co"
		cfg.Toph.Token = "keyboardcat"
		cfg.Toph.ContestID = "6502f105025832238e865526"

		err := validateConfig(cfg)
		assert.NoError(t, err)
	})
}

func TestParseConfig(t *testing.T) {
	// useConfig points parseConfig at a file holding content, or at a missing file when content is empty.
	useConfig := func(t *testing.T, content string) {
		name := filepath.Join(t.TempDir(), "printd-config.toml")
		if content != "" {
			assert.NoError(t, os.WriteFile(name, []byte(content), 0o644))
		}
		old := flagConfig
		flagConfig = name
		t.Cleanup(func() { flagConfig = old })
	}

	t.Run("missing file", func(t *testing.T) {
		useConfig(t, "")

		_, err := parseConfig()
		assert.ErrorIs(t, err, fs.ErrNotExist)
	})

	t.Run("invalid TOML", func(t *testing.T) {
		useConfig(t, "[Toph\n")

		_, err := parseConfig()
		assert.Error(t, err)
		assert.NotErrorIs(t, err, fs.ErrNotExist)
	})

	t.Run("keeps defaults", func(t *testing.T) {
		useConfig(t, "[Printd]\nFontSize = 11\n\n[Toph]\nContestID = \"6502f105025832238e865526\"\n")

		cfg, err := parseConfig()
		assert.NoError(t, err)
		assert.Equal(t, 11, cfg.Printd.FontSize)
		assert.Equal(t, "6502f105025832238e865526", cfg.Toph.ContestID)
		assert.Equal(t, 4, cfg.Printd.TabSize, "unset fields keep their defaults")
		assert.Equal(t, "https://toph.co", cfg.Toph.BaseURL, "unset fields keep their defaults")
	})

	t.Run("token from environment", func(t *testing.T) {
		useConfig(t, "[Toph]\nContestID = \"6502f105025832238e865526\"\n")
		t.Setenv("PRINTD_TOPH_TOKEN", "fromenv")

		cfg, err := parseConfig()
		assert.NoError(t, err)
		assert.Equal(t, "fromenv", cfg.Toph.Token)
	})

	t.Run("token in file wins over environment", func(t *testing.T) {
		useConfig(t, "[Toph]\nToken = \"fromfile\"\n")
		t.Setenv("PRINTD_TOPH_TOKEN", "fromenv")

		cfg, err := parseConfig()
		assert.NoError(t, err)
		assert.Equal(t, "fromfile", cfg.Toph.Token)
	})
}
