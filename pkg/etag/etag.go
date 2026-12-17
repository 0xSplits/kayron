// Package etag provides a HTTP transport for conditional requests. Github does
// not count unchanged responses against the rate limit.
//
//	https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api#use-conditional-requests-if-appropriate
package etag

import (
	"bytes"
	"io"
	"net/http"
	"sync"
)

// limit is the maximum amount of responses to remember. URLs containing commit
// hashes are never requested again once the commit is outdated, so we have to
// forget about them eventually.
const limit = 500

type response struct {
	bod []byte
	hea http.Header
	tag string
}

// Transport remembers the responses of GET requests together with their ETag,
// and always asks the server whether the remembered response is still valid. So
// responses are never outdated, as compared to time based caching.
type Transport struct {
	cac map[string]response
	mut sync.Mutex
	rou http.RoundTripper
}

func New(rou http.RoundTripper) *Transport {
	return &Transport{
		cac: map[string]response{},
		rou: rou,
	}
}

func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet || req.Header.Get("If-None-Match") != "" || req.Header.Get("Range") != "" {
		return t.rou.RoundTrip(req)
	}

	// The same URL may return different content types.

	var key string
	{
		key = req.Header.Get("Accept") + " " + req.URL.String()
	}

	var cac response
	var exi bool
	{
		t.mut.Lock()
		cac, exi = t.cac[key]
		t.mut.Unlock()
	}

	// Round trippers must not modify the original request.

	if exi {
		req = req.Clone(req.Context())
		req.Header.Set("If-None-Match", cac.tag)
	}

	res, err := t.rou.RoundTrip(req)
	if err != nil {
		return nil, err
	}

	// Replay the remembered response, but keep the new headers, because those
	// carry the current rate limit.

	if exi && res.StatusCode == http.StatusNotModified {
		_ = res.Body.Close()

		hea := cac.hea.Clone()
		for k, v := range res.Header {
			hea[k] = v
		}

		res.Body = io.NopCloser(bytes.NewReader(cac.bod))
		res.ContentLength = int64(len(cac.bod))
		res.Header = hea
		res.Status = "200 OK"
		res.StatusCode = http.StatusOK

		return res, nil
	}

	var tag string
	{
		tag = res.Header.Get("ETag")
	}

	if res.StatusCode != http.StatusOK || tag == "" {
		return res, nil
	}

	var bod []byte
	{
		bod, err = io.ReadAll(res.Body)
		_ = res.Body.Close()
		if err != nil {
			return nil, err
		}
	}

	{
		res.Body = io.NopCloser(bytes.NewReader(bod))
	}

	// Github's directory listings contain download links that expire, while their
	// ETag stays the same. So we must not replay those.

	if bytes.HasPrefix(bod, []byte("[")) && bytes.Contains(bod, []byte(`"download_url"`)) {
		return res, nil
	}

	{
		t.mut.Lock()
		if len(t.cac) >= limit {
			clear(t.cac)
		}
		t.cac[key] = response{bod: bod, hea: res.Header.Clone(), tag: tag}
		t.mut.Unlock()
	}

	return res, nil
}
