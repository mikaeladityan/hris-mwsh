package rbac

// roleNameSeparator joins the Division name and the Position name in a Role display name.
const roleNameSeparator = " · "

// RoleDisplayName returns the display name of a Role: "<Division name> · <Position name>".
// A Role has no stored name (spec §3 rule 3).
func RoleDisplayName(divisionName, positionName string) string {
	return divisionName + roleNameSeparator + positionName
}
