package middleware

import (
	"errors"
	"regexp"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
)

// emailMessage is the default message of zod for `.email()`.
const emailMessage = "Invalid email address"

// The default email rule of zod 4, `^(?!\.)(?!.*\.\.)([A-Za-z0-9_'+\-\.]*)[A-Za-z0-9_+-]@([A-Za-z0-9][A-Za-z0-9\-]*\.)+[A-Za-z]{2,}$`,
// split in two parts because RE2 has no look-ahead. The two look-aheads are the checks in validEmail.
var (
	emailLocal  = regexp.MustCompile(`^[A-Za-z0-9_'+\-.]*[A-Za-z0-9_+-]$`)
	emailDomain = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9\-]*\.)+[A-Za-z]{2,}$`)
)

func validEmail(s string) bool {
	if strings.HasPrefix(s, ".") || strings.Contains(s, "..") {
		return false
	}
	local, domain, found := strings.Cut(s, "@")
	return found && emailLocal.MatchString(local) && emailDomain.MatchString(domain)
}

// init gives the `email` format of the spec the rule of the TypeScript API. kin-openapi keeps its
// format table global, so this runs once per process. A handler never checks the format itself.
func init() {
	openapi3.DefineStringFormatValidator("email", openapi3.NewCallbackValidator(func(value string) error {
		if validEmail(value) {
			return nil
		}
		return errors.New(emailMessage) //nolint:staticcheck // not a Go error text: it is the zod message that the client reads
	}))
}
