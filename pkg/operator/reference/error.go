package reference

import (
	"errors"
	"net/http"

	"github.com/google/go-github/v76/github"
	"github.com/xh3b4sd/tracer"
)

var autoReferenceEmptyError = &tracer.Error{
	Description: "This critical error indicates that no commit could be found for a release using the auto deployment strategy, which means that the operator does not know how to proceed safely.",
	Context: []tracer.Context{
		{Key: "suggestion", Value: "verify that the configured github repository exists and that the configured github token can access it"},
	},
}

func isAutoReferenceEmpty(err error) bool {
	return errors.Is(err, autoReferenceEmptyError)
}

func isNotFound(res *github.Response) bool {
	if res == nil {
		return false
	}

	return res.StatusCode == http.StatusNotFound
}
