package internal

import (
	"testing"

	"github.com/hairyhenderson/go-fsimpl/internal/tests"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSubURL(t *testing.T) {
	base := tests.MustURL("https://example.com/dir/")
	sub, err := SubURL(base, "sub")
	require.NoError(t, err)
	assert.Equal(t, "https://example.com/dir/sub", sub.String())

	base = tests.MustURL("consul:///dir/")
	sub, err = SubURL(base, "sub/foo?param=foo")
	require.NoError(t, err)
	assert.Equal(t, "consul:///dir/sub/foo?param=foo", sub.String())

	base = tests.MustURL("vault:///dir/?param1=foo&param2=bar")
	sub, err = SubURL(base, "sub/foo")
	require.NoError(t, err)
	assert.Equal(t, "vault:///dir/sub/foo?param1=foo&param2=bar", sub.String())

	base = tests.MustURL("consul:///dir/?param1=foo&param2=bar")
	sub, err = SubURL(base, "sub/foo?param3=baz")
	require.NoError(t, err)
	assert.Equal(t, "consul:///dir/sub/foo?param1=foo&param2=bar&param3=baz", sub.String())
}

func TestSubURL_Valid(t *testing.T) {
	testdata := []struct {
		base, name, expected string
	}{
		{"consul:///app/", ".", "consul:///app/"},
		{"consul:///app/", "x:/secret/db", "consul:///app/x:/secret/db"},
		{"consul:///app/", "service:web/config", "consul:///app/service:web/config"},
		{"vault:///secret/", "svc/a:b", "vault:///secret/svc/a:b"},
		{
			"aws+imds:///meta-data/",
			"network/interfaces/macs/0e:49:61:0f:c3:11/vpc-id",
			"aws+imds:///meta-data/network/interfaces/macs/0e:49:61:0f:c3:11/vpc-id",
		},
		{"https://example.com/dir/file", "other", "https://example.com/dir/other"},
		{"https://example.com", "foo", "https://example.com/foo"},
		{"vault:///", "auth/token/lookup-self", "vault:///auth/token/lookup-self"},
	}

	for _, d := range testdata {
		t.Run(d.base+" "+d.name, func(t *testing.T) {
			u, err := SubURL(tests.MustURL(d.base), d.name)
			require.NoError(t, err)
			assert.Equal(t, d.expected, u.String())
		})
	}
}

func TestSubURL_Escapes(t *testing.T) {
	base := tests.MustURL("vault:///secret/app1/")

	for _, name := range []string{
		"%2e%2e/%2e%2e/other-mount/super-secret",
		"%2E%2E/x",
		"..%2Fsecret%2Fdb",
		"a/%2e%2e/%2e%2e/%2e%2e/b",
		"%2e%2e/%2e%2e/auth/token/create?policies=default",
		"x:/../../secret",
		"//evil.example.com/x",
		"http://evil.example.com/x",
		"/abs/path",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := SubURL(base, name)
			require.Error(t, err)
		})
	}
}
