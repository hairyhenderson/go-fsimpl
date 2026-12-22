package internal

import (
	"fmt"
	"io/fs"
	"net/url"
	"strings"
)

// SubURL resolves name against base. The path in name is checked after
// percent-decoding: it must be valid according to [fs.ValidPath], and the
// result must stay within base's directory. Query parameters in name are
// merged over base's.
func SubURL(base *url.URL, name string) (*url.URL, error) {
	rel, err := parseRelative(name)
	if err != nil {
		return nil, err
	}

	u := base.ResolveReference(rel)

	dir := base.Path[:strings.LastIndex(base.Path, "/")+1]
	if !strings.HasPrefix(u.Path, dir) {
		return nil, fmt.Errorf("%w: %q is outside %q", fs.ErrInvalid, name, dir)
	}

	// also merge query params
	if base.RawQuery != "" {
		bq := base.Query()
		rq := rel.Query()

		for k := range rq {
			bq.Set(k, rq.Get(k))
		}

		u.RawQuery = bq.Encode()
	}

	return u, nil
}

// parseRelative parses name as a relative URL reference, and checks that its
// decoded path is valid according to [fs.ValidPath].
func parseRelative(name string) (*url.URL, error) {
	rel, err := url.Parse(name)
	if err != nil {
		return nil, err
	}

	p := rel.Path

	// a colon in the first path segment parses as a scheme, so make the
	// reference explicitly relative (RFC 3986, section 4.2)
	if rel.Scheme != "" {
		rel, err = url.Parse("./" + name)
		if err != nil {
			return nil, err
		}

		p = strings.TrimPrefix(rel.Path, "./")
	}

	if rel.Opaque != "" || rel.Host != "" || rel.User != nil {
		return nil, fmt.Errorf("%w: %q is not a relative path", fs.ErrInvalid, name)
	}

	if p == "" {
		p = "."
	}

	if !fs.ValidPath(p) {
		return nil, fmt.Errorf("%w: %q", fs.ErrInvalid, name)
	}

	return rel, nil
}
