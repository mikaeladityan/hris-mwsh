package rbac

import "slices"

// DeveloperRoleSlug is the slug of the developer Role.
const DeveloperRoleSlug = "developer"

// IsProtectedRole is true for the developer Role and for every Role on a system Position (#108): such
// an account stays under system-account control. The rbac and user modules both apply it.
func IsProtectedRole(roleSlug string, positionIsSystem bool) bool {
	return roleSlug == DeveloperRoleSlug || positionIsSystem
}

// MissingPermissions returns the keys of required that held does not contain, each once. Every key
// needs an exact match. A non-system actor may delegate only the keys it holds itself.
func MissingPermissions(held, required []string) []string {
	var missing []string
	for _, key := range required {
		if !slices.Contains(held, key) && !slices.Contains(missing, key) {
			missing = append(missing, key)
		}
	}
	return missing
}
