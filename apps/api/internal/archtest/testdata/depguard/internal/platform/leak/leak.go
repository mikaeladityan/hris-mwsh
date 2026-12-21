// Package leak is a lint fixture. A platform package must never import internal/modules.
package leak

import _ "github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules"
