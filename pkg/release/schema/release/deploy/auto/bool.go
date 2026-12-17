package auto

import "strconv"

// Bool deploys whatever the service repository itself defines for the
// environment that Kayron is running in, so that new versions do not have to be
// written down in the release source repository. See resolver.Search for the rules
// applied per environment.
type Bool bool

func (b Bool) Empty() bool {
	return !bool(b)
}

func (b Bool) String() string {
	return strconv.FormatBool(bool(b))
}

func (b Bool) Verify() error {
	return nil
}
