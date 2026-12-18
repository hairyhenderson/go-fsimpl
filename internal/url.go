package internal

import (
	"net/url"
	"strings"
)

func SubURL(base *url.URL, name string) (*url.URL, error) {
	rel, err := url.Parse(name)
	if err == nil {
		u := base.ResolveReference(rel)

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

	// name is not a valid URL reference, which a key or a file name is allowed to be
	// (a bare "%" for example), so take it as a path segment of base instead. Building
	// the URL from Path escapes it.
	u := *base
	u.Path = strings.TrimSuffix(u.Path, "/") + "/" + name
	u.RawPath = ""

	return &u, nil
}
