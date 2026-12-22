package accountadmin

import "strings"

// IdentifierKind is the kind of a login identifier. The values equal the database enum "login_identifier_kind".
type IdentifierKind string

const (
	KindEmail          IdentifierKind = "EMAIL"
	KindEmployeeNumber IdentifierKind = "EMPLOYEE_NUMBER"
	KindUsername       IdentifierKind = "USERNAME"
)

// placeholderEmailDomain is the reserved domain of an account with no real email (RFC 2606, employee BR43).
const placeholderEmailDomain = "@no-email.invalid"

// LoginIdentifier returns the canonical form of a login identifier: trimmed and lower-cased (employee BR57).
// Every writer of an identifier row and every reader of the login uses this one function, so a stored value
// and a typed value always compare equal. The kind is part of the signature so that a kind with its own rule
// can add it here and no caller changes.
func LoginIdentifier(_ IdentifierKind, value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

// PlaceholderEmail returns the account email of an employee who has no real email: the employee number in lower
// case at the reserved domain (BR43). The number is unique, so the placeholder is unique.
func PlaceholderEmail(employeeNumber string) string {
	return LoginIdentifier(KindEmployeeNumber, employeeNumber) + placeholderEmailDomain
}

// IsPlaceholderEmail reports whether an account email is the placeholder of an account that has no real email.
// A placeholder has no EMAIL identifier row (BR43).
func IsPlaceholderEmail(email string) bool {
	return strings.HasSuffix(LoginIdentifier(KindEmail, email), placeholderEmailDomain)
}
