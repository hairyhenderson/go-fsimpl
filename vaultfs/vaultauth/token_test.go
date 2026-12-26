package vaultauth

import (
	"context"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/hairyhenderson/go-fsimpl/internal/tests/fakevault"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupCLIConfig points $VAULT_CONFIG_PATH at a new Vault CLI config file with
// the given content, so that the user's own config can't interfere.
func setupCLIConfig(t *testing.T, content string) {
	t.Helper()

	cfg := filepath.Join(t.TempDir(), "config.hcl")
	require.NoError(t, os.WriteFile(cfg, []byte(content), 0o600))

	t.Setenv("VAULT_CONFIG_PATH", cfg)
}

// setupTokenHelper configures a fake external token helper that runs the given
// shell script.
func setupTokenHelper(t *testing.T, script string) {
	t.Helper()

	if runtime.GOOS == "windows" {
		t.Skip("shell script token helpers are not supported on Windows")
	}

	helper := filepath.Join(t.TempDir(), "helper.sh")
	//nolint:gosec // G306: the helper needs to be executable
	require.NoError(t, os.WriteFile(helper, []byte("#!/bin/sh\n"+script+"\n"), 0o700))

	setupCLIConfig(t, `token_helper = "`+helper+`"`)
}

// tokenFileFS returns a filesystem with "filetoken" in $HOME/.vault-token
func tokenFileFS(t *testing.T) fs.FS {
	t.Helper()

	homedir, err := os.UserHomeDir()
	require.NoError(t, err)

	p := path.Join(homedir, ".vault-token")
	p = strings.TrimPrefix(p, "/")

	return fstest.MapFS{p: &fstest.MapFile{Data: []byte("filetoken")}}
}

func TestTokenLogin(t *testing.T) {
	v := fakevault.Server(t)
	ctx := t.Context()

	setupCLIConfig(t, "")

	// use env var if none provided
	t.Setenv("VAULT_TOKEN", "foo")

	m := NewTokenAuth("")
	s, err := m.Login(ctx, v)
	require.NoError(t, err)
	assert.Equal(t, "foo", s.Auth.ClientToken)

	// use provided token, ignore env var
	m = NewTokenAuth("bar")
	s, err = m.Login(ctx, v)
	require.NoError(t, err)
	assert.Equal(t, "bar", s.Auth.ClientToken)

	// fall back to ~/.vault-token
	t.Setenv("VAULT_TOKEN", "")

	m = &tokenAuthMethod{fsys: tokenFileFS(t)}
	s, err = m.Login(ctx, v)
	require.NoError(t, err)
	assert.Equal(t, "filetoken", s.Auth.ClientToken)

	// no token at all
	m = &tokenAuthMethod{fsys: fstest.MapFS{}}
	_, err = m.Login(ctx, v)
	require.ErrorIs(t, err, fs.ErrNotExist)
}

func TestTokenLogin_TokenHelper(t *testing.T) {
	v := fakevault.Server(t)
	ctx := t.Context()

	// the helper must be given the client's address, not the environment's
	t.Setenv("VAULT_ADDR", "http://bogus.example.com:8200")
	setupTokenHelper(t, `[ "$1" = get ] || exit 1; echo "helpertoken for $VAULT_ADDR"`)

	// explicit and env tokens take precedence
	t.Setenv("VAULT_TOKEN", "foo")

	m := &tokenAuthMethod{token: "bar", fsys: fstest.MapFS{}}
	s, err := m.Login(ctx, v)
	require.NoError(t, err)
	assert.Equal(t, "bar", s.Auth.ClientToken)

	m = &tokenAuthMethod{fsys: fstest.MapFS{}}
	s, err = m.Login(ctx, v)
	require.NoError(t, err)
	assert.Equal(t, "foo", s.Auth.ClientToken)

	// the helper takes precedence over ~/.vault-token
	t.Setenv("VAULT_TOKEN", "")

	m = &tokenAuthMethod{fsys: tokenFileFS(t)}
	s, err = m.Login(ctx, v)
	require.NoError(t, err)
	assert.Equal(t, "helpertoken for "+v.Address(), s.Auth.ClientToken)
}

func TestTokenLogin_TokenHelperWithoutToken(t *testing.T) {
	v := fakevault.Server(t)
	ctx := t.Context()

	t.Setenv("VAULT_TOKEN", "")
	setupTokenHelper(t, "exit 0")

	// fall back to ~/.vault-token
	m := &tokenAuthMethod{fsys: tokenFileFS(t)}
	s, err := m.Login(ctx, v)
	require.NoError(t, err)
	assert.Equal(t, "filetoken", s.Auth.ClientToken)

	m = &tokenAuthMethod{fsys: fstest.MapFS{}}
	_, err = m.Login(ctx, v)
	require.ErrorIs(t, err, fs.ErrNotExist)
}

func TestTokenLogin_TokenHelperError(t *testing.T) {
	testdata := []struct {
		setup func(t *testing.T)
		name  string
		err   string
	}{
		{
			name:  "invalid CLI config",
			setup: func(t *testing.T) { setupCLIConfig(t, "bogus = true") },
			err:   "invalid key",
		},
		{
			name:  "failing helper",
			setup: func(t *testing.T) { setupTokenHelper(t, "echo 'helper failed' >&2; exit 1") },
			err:   "helper failed",
		},
	}

	for _, d := range testdata {
		t.Run(d.name, func(t *testing.T) {
			v := fakevault.Server(t)
			ctx := t.Context()

			t.Setenv("VAULT_TOKEN", "")
			d.setup(t)

			// the error doesn't prevent reading ~/.vault-token
			m := &tokenAuthMethod{fsys: tokenFileFS(t)}
			s, err := m.Login(ctx, v)
			require.NoError(t, err)
			assert.Equal(t, "filetoken", s.Auth.ClientToken)

			// but is reported when there's no token
			m = &tokenAuthMethod{fsys: fstest.MapFS{}}
			_, err = m.Login(ctx, v)
			require.ErrorIs(t, err, fs.ErrNotExist)
			assert.ErrorContains(t, err, d.err)
		})
	}
}

func TestTokenLogin_TokenHelperInterrupted(t *testing.T) {
	v := fakevault.Server(t)

	t.Setenv("VAULT_TOKEN", "")
	// the sleep child process outlives the shell, and holds its output
	setupTokenHelper(t, "sleep 30")

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()

	// ~/.vault-token isn't read once the context is done
	m := &tokenAuthMethod{fsys: tokenFileFS(t)}
	_, err := m.Login(ctx, v)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, time.Since(start), 10*time.Second)
}
