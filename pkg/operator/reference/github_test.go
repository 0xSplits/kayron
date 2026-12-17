package reference

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/0xSplits/kayron/pkg/cache"
	"github.com/0xSplits/kayron/pkg/envvar"
	"github.com/0xSplits/kayron/pkg/release/schema/release"
	"github.com/0xSplits/kayron/pkg/release/schema/release/deploy"
	"github.com/0xSplits/kayron/pkg/webhook"
	"github.com/google/go-github/v76/github"
	"github.com/xh3b4sd/logger"
)

func Test_Operator_Reference_autRef(t *testing.T) {
	testErr := errors.New("test error")

	testCases := []struct {
		env string
		res fakeResolver
		ref string
		mat func(error) bool
	}{
		// Case 000, production, latest release, ignores all commits
		{
			env: "production",
			res: fakeResolver{com: map[string]string{"HEAD": "1234", "production": "5678"}, lat: "v0.1.0"},
			ref: "v0.1.0",
			mat: isNil,
		},
		// Case 001, staging, default branch, ignores releases and other branches
		{
			env: "staging",
			res: fakeResolver{com: map[string]string{"HEAD": "1234", "staging": "5678"}, lat: "v0.1.0"},
			ref: "1234",
			mat: isNil,
		},
		// Case 002, testing, testing branch
		{
			env: "testing",
			res: fakeResolver{com: map[string]string{"HEAD": "1234", "testing": "5678"}, lat: "v0.1.0"},
			ref: "5678",
			mat: isNil,
		},
		// Case 003, testing, no testing branch, default branch
		{
			env: "testing",
			res: fakeResolver{com: map[string]string{"HEAD": "1234"}, lat: "v0.1.0"},
			ref: "1234",
			mat: isNil,
		},
		// Case 004, staging, repository not found
		{
			env: "staging",
			res: fakeResolver{},
			mat: isAutoReferenceEmpty,
		},
		// Case 005, production, request failed
		{
			env: "production",
			res: fakeResolver{err: testErr},
			mat: func(err error) bool { return errors.Is(err, testErr) },
		},
		// Case 006, production, release tag without leading v
		{
			env: "production",
			res: fakeResolver{lat: "0.1.0"},
			mat: isErr,
		},
		// Case 007, production, release tag not usable as image tag
		{
			env: "production",
			res: fakeResolver{lat: "v0.1.0+foo"},
			mat: isErr,
		},
	}

	for i, tc := range testCases {
		t.Run(fmt.Sprintf("%03d", i), func(t *testing.T) {
			ref, err := autRef(tc.res, tc.env)
			if !tc.mat(err) {
				t.Fatal("unexpected error", err)
			}

			if ref != tc.ref {
				t.Fatal("expected", tc.ref, "got", ref)
			}
		})
	}
}

// Test_Operator_Reference_desRef_auto verifies that the auto deployment strategy
// looks at the service repository, using the configured environment.
func Test_Operator_Reference_desRef_auto(t *testing.T) {
	ser := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/0xSplits/specta/releases/latest":
			_, _ = io.WriteString(w, `{"tag_name":"v0.1.0"}`)
		case "/repos/0xSplits/specta/commits/HEAD":
			_, _ = io.WriteString(w, `{"sha":"1234"}`)
		case "/repos/0xSplits/specta/commits/testing":
			_, _ = io.WriteString(w, `{"sha":"5678"}`)
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer ser.Close()

	git := github.NewClient(nil)
	git.BaseURL, _ = url.Parse(ser.URL + "/")

	for env, exp := range map[string]string{
		"production": "v0.1.0",
		"staging":    "1234",
		"testing":    "5678",
	} {
		t.Run(env, func(t *testing.T) {
			ref := New(Config{
				Cac: cache.New(cache.Config{Log: logger.Fake()}),
				Env: envvar.Env{Environment: env, ReleaseSource: "https://github.com/0xSplits/releases"},
				Git: git,
				Log: logger.Fake(),
				Whk: webhook.New(webhook.Config{Log: logger.Fake()}),
			})

			act, err := ref.desRef(release.Struct{
				Deploy: deploy.Struct{Auto: true},
				Github: "specta",
			})
			if err != nil {
				t.Fatal("expected", nil, "got", err)
			}

			if act != exp {
				t.Fatal("expected", exp, "got", act)
			}
		})
	}
}

type fakeResolver struct {
	com map[string]string
	err error
	lat string
}

func (f fakeResolver) Commit(ref string) (string, error) {
	return f.com[ref], f.err
}

func (f fakeResolver) Latest() (string, error) {
	return f.lat, f.err
}

func isNil(err error) bool {
	return err == nil
}

func isErr(err error) bool {
	return err != nil
}
