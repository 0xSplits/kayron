package operator

import (
	"net/http"

	"github.com/0xSplits/kayron/pkg/envvar"
	"github.com/0xSplits/kayron/pkg/etag"
	"github.com/google/go-github/v76/github"
)

func newGit(env envvar.Env) *github.Client {
	// The private key option for creating github clients would look something
	// like this.
	//
	//     import "github.com/bradleyfalzon/ghinstallation/v2"
	//     import "github.com/google/go-github/v76/github"
	//
	//     key, err := base64.StdEncoding.DecodeString(env.GithubPrivateKey)
	//     if err != nil {
	//       tracer.Panic(tracer.Mask(err))
	//     }
	//
	//     itr, err := ghinstallation.New(http.DefaultTransport, env.GithubAppId, GithubInstallationId, key)
	//     if err != nil {
	//       tracer.Panic(tracer.Mask(err))
	//     }
	//
	//     return github.NewClient(&http.Client{Transport: itr})
	//

	// Our reconciliation loop asks for the same things over and over again. The
	// conditional requests of this transport keep us below the rate limit.

	return github.NewClient(&http.Client{Transport: etag.New(http.DefaultTransport)}).WithAuthToken(env.GithubToken)
}
