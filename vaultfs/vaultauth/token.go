package vaultauth

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/hashicorp/vault/api"
	"github.com/hashicorp/vault/api/cliconfig"
	"github.com/hashicorp/vault/api/tokenhelper"
)

// NewTokenAuth authenticates with the given token, or if none is provided,
// attempts to read from the $VAULT_TOKEN environment variable, the external
// [token helper] configured for the Vault CLI (if any), or the
// $HOME/.vault-token file.
//
// An external token helper is used when the Vault CLI configuration file
// ($HOME/.vault, or the file named by $VAULT_CONFIG_PATH) sets token_helper.
// The helper is executed with the "get" argument, and with $VAULT_ADDR set to
// the address of the client being authenticated. If it provides no token, the
// $HOME/.vault-token file is read instead.
//
// When using this method, the token is not managed by vaultfs, and will not be
// revoked when files are closed. It is the responsibility of the caller to
// manage the token.
//
// See also https://www.vaultproject.io/docs/auth/token
//
// [token helper]: https://developer.hashicorp.com/vault/docs/commands/token-helper
func NewTokenAuth(token string) api.AuthMethod {
	return &tokenAuthMethod{token: token, fsys: os.DirFS("/")}
}

type tokenAuthMethod struct {
	fsys  fs.FS
	token string
}

func (m *tokenAuthMethod) Login(_ context.Context, client *api.Client) (*api.Secret, error) {
	if m.token != "" {
		return &api.Secret{Auth: &api.SecretAuth{ClientToken: m.token}}, nil
	}

	// maybe $VAULT_TOKEN is set?
	if token := os.Getenv("VAULT_TOKEN"); token != "" {
		return &api.Secret{Auth: &api.SecretAuth{ClientToken: token}}, nil
	}

	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}

	// maybe an external token helper is configured? A broken Vault CLI config
	// or helper must not prevent reading $HOME/.vault-token, so this error is
	// only reported if that fails too.
	token, helperErr := externalHelperToken(client.Address())
	if token != "" {
		return &api.Secret{Auth: &api.SecretAuth{ClientToken: token}}, nil
	}

	// ok, let's try $HOME/.vault-token
	p := path.Join(homeDir, ".vault-token")
	p = strings.TrimPrefix(p, "/")

	b, err := fs.ReadFile(m.fsys, p)
	if err != nil {
		return nil, errors.Join(helperErr, fmt.Errorf("readFile %q: %w", p, err))
	}

	return &api.Secret{Auth: &api.SecretAuth{ClientToken: string(b)}}, nil
}

// externalHelperToken gets the token from the external token helper configured
// for the Vault CLI. An empty token is returned when no external helper is
// configured - the default helper only reads $HOME/.vault-token, which
// [tokenAuthMethod] does through its own filesystem.
//
// This must only be called when the home directory can be resolved, as
// [cliconfig.DefaultTokenHelper] panics otherwise.
func externalHelperToken(addr string) (string, error) {
	helper, err := cliconfig.DefaultTokenHelper()
	if err != nil {
		return "", fmt.Errorf("token helper: %w", err)
	}

	ext, ok := helper.(*tokenhelper.ExternalTokenHelper)
	if !ok {
		return "", nil
	}

	// helpers usually store a token per Vault server, so make sure they see
	// the address in use, which doesn't necessarily come from $VAULT_ADDR
	ext.Env = append(os.Environ(), api.EnvVaultAddress+"="+addr)

	token, err := ext.Get()
	if err != nil {
		return "", fmt.Errorf("token helper %q: %w", ext.Path(), err)
	}

	return strings.TrimSpace(token), nil
}

// Logout implements the vaultfs.authLogouter interface because we need to keep
// the token unmanaged.
func (m *tokenAuthMethod) Logout(_ context.Context, client *api.Client) {
	// just clear the client's token, nothing else needs to be done here
	client.ClearToken()
}
