// Mirror of packages/contract/permissions.yaml (BR15, ADR 0032 §4).
//
// NOTE: ADR 0032 §4 says the contract generator writes this file. The generator
// (packages/contract/scripts/generate.ts) does not yet, so this copy was written by hand, in the
// order of the catalog. TestCatalogMatchesPermissionsYAML fails when it drifts. Replace the file
// with generator output when the generator learns to write Go.

package rbac

// Permission keys.
const (
	SystemSettingsManage = "system:settings:manage"
	SystemDivisionManage = "system:division:manage"
	SystemPositionManage = "system:position:manage"
	SystemRoleManage     = "system:role:manage"
	SystemAccountAssign  = "system:account:assign"
	MasterUserRead       = "master:user:read"
	ActivityLogRead      = "activity_log:read"
	ActivityLogClean     = "activity_log:clean"
	UserRead             = "user:read"
	UserCreate           = "user:create"
	UserUpdate           = "user:update"
	UserDelete           = "user:delete"
)

// Keys lists every permission key in catalog order.
var Keys = []string{
	SystemSettingsManage,
	SystemDivisionManage,
	SystemPositionManage,
	SystemRoleManage,
	SystemAccountAssign,
	MasterUserRead,
	ActivityLogRead,
	ActivityLogClean,
	UserRead,
	UserCreate,
	UserUpdate,
	UserDelete,
}

// Entry is one row of the permission catalog.
type Entry struct {
	Key         string
	Group       string
	Description string
	// Level is "view", "manage", or "full".
	Level     string
	DependsOn []string
}

// Catalog lists every permission with its group, label, level, and prerequisites, in catalog order.
var Catalog = []Entry{
	{SystemSettingsManage, "system", "Kelola pengaturan sistem", "full", nil},
	{SystemDivisionManage, "system", "Kelola divisi", "full", nil},
	{SystemPositionManage, "system", "Kelola posisi & urutan rank", "full", nil},
	{SystemRoleManage, "system", "Kelola jabatan & hak akses", "full", nil},
	{SystemAccountAssign, "system", "Assign akun ke jabatan", "full", nil},
	{MasterUserRead, "master", "Lihat daftar user (thin selector untuk form)", "view", nil},
	{ActivityLogRead, "activityLog", "Lihat log aktivitas", "view", nil},
	{ActivityLogClean, "activityLog", "Bersihkan / hapus log aktivitas", "full", []string{ActivityLogRead}},
	{UserRead, "user", "Lihat daftar & detail user", "view", nil},
	{UserCreate, "user", "Tambah user baru", "manage", []string{UserRead}},
	{UserUpdate, "user", "Edit profil, posisi, status, reset password, suspend user", "manage", []string{UserRead}},
	{UserDelete, "user", "Hapus permanen user", "full", []string{UserRead}},
}
