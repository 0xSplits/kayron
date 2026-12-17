package etag

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Test_Etag_Transport verifies that unchanged responses are replayed, and that
// changed responses as well as errors are always visible immediately.
func Test_Etag_Transport(t *testing.T) {
	var bod string
	var cod int
	var ful int
	var not int

	ser := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Request", fmt.Sprint(ful+not))

		if cod != http.StatusOK {
			w.WriteHeader(cod)
			return
		}

		w.Header().Set("ETag", `"`+bod+`"`)
		if r.Header.Get("If-None-Match") == `"`+bod+`"` {
			not++
			w.WriteHeader(http.StatusNotModified)
			return
		}

		ful++
		w.Header().Set("X-Body", bod)
		_, _ = io.WriteString(w, bod)
	}))
	defer ser.Close()

	cli := &http.Client{Transport: New(http.DefaultTransport)}

	testCases := []struct {
		bod string
		cod int
		ful int
		not int
	}{
		// Case 000, first request
		{bod: "a", cod: 200, ful: 1, not: 0},
		// Case 001, unchanged
		{bod: "a", cod: 200, ful: 1, not: 1},
		// Case 002, unchanged
		{bod: "a", cod: 200, ful: 1, not: 2},
		// Case 003, changed
		{bod: "b", cod: 200, ful: 2, not: 2},
		// Case 004, unchanged
		{bod: "b", cod: 200, ful: 2, not: 3},
		// Case 005, deleted, must not replay
		{bod: "", cod: 404, ful: 2, not: 3},
		// Case 006, restored
		{bod: "b", cod: 200, ful: 2, not: 4},
	}

	for i, tc := range testCases {
		t.Run(fmt.Sprintf("%03d", i), func(t *testing.T) {
			bod, cod = tc.bod, tc.cod

			req := fmt.Sprint(ful + not)

			res, err := cli.Get(ser.URL)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close() // nolint:errcheck

			byt, err := io.ReadAll(res.Body)
			if err != nil {
				t.Fatal(err)
			}

			if res.StatusCode != tc.cod || string(byt) != tc.bod {
				t.Fatalf("expected %d %q got %d %q", tc.cod, tc.bod, res.StatusCode, byt)
			}
			if res.Header.Get("X-Body") != tc.bod {
				t.Fatalf("expected original header %q got %q", tc.bod, res.Header.Get("X-Body"))
			}
			if res.Header.Get("X-Request") != req {
				t.Fatalf("expected current header %q got %q", req, res.Header.Get("X-Request"))
			}
			if ful != tc.ful || not != tc.not {
				t.Fatalf("expected %d full and %d unchanged responses, got %d and %d", tc.ful, tc.not, ful, not)
			}
		})
	}
}

// Test_Etag_Transport_full verifies that requests which must not share or reuse
// a response are always answered in full.
func Test_Etag_Transport_full(t *testing.T) {
	testCases := []struct {
		met string
		acc []string
		bod string
	}{
		// Case 000, different content types
		{met: http.MethodGet, acc: []string{"a", "b"}, bod: "foo"},
		// Case 001, not a GET request
		{met: http.MethodPost, acc: []string{"a", "a"}, bod: "foo"},
		// Case 002, expiring download links
		{met: http.MethodGet, acc: []string{"a", "a"}, bod: `[{"download_url":"foo"}]`},
	}

	for i, tc := range testCases {
		t.Run(fmt.Sprintf("%03d", i), func(t *testing.T) {
			ser := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("If-None-Match") != "" {
					t.Error("expected no conditional request")
				}

				w.Header().Set("ETag", `"foo"`)
				_, _ = io.WriteString(w, tc.bod)
			}))
			defer ser.Close()

			cli := &http.Client{Transport: New(http.DefaultTransport)}

			for _, x := range tc.acc {
				req, err := http.NewRequest(tc.met, ser.URL, nil)
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set("Accept", x)

				res, err := cli.Do(req)
				if err != nil {
					t.Fatal(err)
				}

				byt, err := io.ReadAll(res.Body)
				_ = res.Body.Close()
				if err != nil {
					t.Fatal(err)
				}

				if string(byt) != tc.bod {
					t.Fatalf("expected %q got %q", tc.bod, byt)
				}
			}
		})
	}
}
