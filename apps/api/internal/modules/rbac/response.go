package rbac

import (
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/rbac/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The wire shapes of the module. They match the schemas of packages/contract/openapi.bundled.yaml:
// the module tests decode every response into the generated contract types with unknown fields refused.

type divisionDTO struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Slug      string  `json:"slug"`
	ParentID  *string `json:"parent_id"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
	DeletedAt *string `json:"deleted_at"`
}

func toDivisionDTO(row store.Division) divisionDTO {
	return divisionDTO{
		ID: row.ID, Name: row.Name, Slug: row.Slug, ParentID: db.PtrFromText(row.ParentID),
		CreatedAt: isoTime(row.CreatedAt), UpdatedAt: isoTime(row.UpdatedAt), DeletedAt: isoTimePtr(row.DeletedAt),
	}
}

type positionDTO struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Slug            string `json:"slug"`
	Rank            *int   `json:"rank"`
	IsCrossDivision bool   `json:"is_cross_division"`
	IsSystem        bool   `json:"is_system"`
	CreatedAt       string `json:"created_at"`
	UpdatedAt       string `json:"updated_at"`
	RoleCount       int    `json:"role_count"`
}

func toPositionDTO(row store.ListPositionsRow) positionDTO {
	return positionDTO{
		ID: row.ID, Name: row.Name, Slug: row.Slug, Rank: intPtr(row.Rank),
		IsCrossDivision: row.IsCrossDivision, IsSystem: row.IsSystem,
		CreatedAt: isoTime(row.CreatedAt), UpdatedAt: isoTime(row.UpdatedAt), RoleCount: int(row.RoleCount),
	}
}

type refDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type rolePositionDTO struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Slug            string `json:"slug"`
	Rank            *int   `json:"rank"`
	IsSystem        bool   `json:"is_system"`
	IsCrossDivision bool   `json:"is_cross_division"`
}

// roleDTO holds no Account field: RBAC read key holders may read Roles (spec §7).
type roleDTO struct {
	ID           string          `json:"id"`
	Slug         string          `json:"slug"`
	Name         string          `json:"name"`
	Division     refDTO          `json:"division"`
	Position     rolePositionDTO `json:"position"`
	Permissions  []string        `json:"permissions"`
	AccountCount int             `json:"account_count"`
	CreatedAt    string          `json:"created_at"`
	UpdatedAt    string          `json:"updated_at"`
}

func toRoleDTO(row store.ListRolesRow) roleDTO {
	perms := row.Permissions
	if perms == nil {
		perms = []string{}
	}
	return roleDTO{
		ID: row.ID, Slug: row.Slug, Name: rbac.RoleDisplayName(row.DivisionName, row.PositionName),
		Division: refDTO{ID: row.DivisionID, Name: row.DivisionName, Slug: row.DivisionSlug},
		Position: rolePositionDTO{
			ID: row.PositionID, Name: row.PositionName, Slug: row.PositionSlug, Rank: intPtr(row.PositionRank),
			IsSystem: row.PositionIsSystem, IsCrossDivision: row.PositionIsCrossDivision,
		},
		Permissions: perms, AccountCount: int(row.AccountCount),
		CreatedAt: isoTime(row.CreatedAt), UpdatedAt: isoTime(row.UpdatedAt),
	}
}

type accountRoleDTO struct {
	ID       string `json:"id"`
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	IsSystem bool   `json:"is_system"`
}

// accountDTO holds no password, token, or status (spec §8).
type accountDTO struct {
	ID        string         `json:"id"`
	Email     string         `json:"email"`
	FirstName string         `json:"first_name"`
	LastName  *string        `json:"last_name"`
	Role      accountRoleDTO `json:"role"`
	// CompanyAccess is `all`, or the size of the stored company list (ADR 0035).
	CompanyAccess companyAccessDTO `json:"company_access"`
}

type companyAccessDTO struct {
	All   bool `json:"all"`
	Count int  `json:"count"`
}

func toAccountDTO(row store.ListRbacAccountsRow) accountDTO {
	// The stored list is not in force when the account holds the all-companies key: the count is 0 (H05).
	count := int(row.CompanyCount)
	if row.CompanyAll {
		count = 0
	}
	return accountDTO{
		CompanyAccess: companyAccessDTO{All: row.CompanyAll, Count: count},
		ID:            row.ID, Email: row.Email, FirstName: textOrEmpty(row.UserFirstName), LastName: db.PtrFromText(row.UserLastName),
		Role: accountRoleDTO{
			ID: row.RoleID, Slug: row.RoleSlug,
			Name: rbac.RoleDisplayName(row.DivisionName, row.PositionName), IsSystem: row.PositionIsSystem,
		},
	}
}

type treeRoleDTO struct {
	ID           string          `json:"id"`
	Slug         string          `json:"slug"`
	Name         string          `json:"name"`
	Position     rolePositionDTO `json:"position"`
	AccountCount int             `json:"account_count"`
}

type treeNodeDTO struct {
	ID       string        `json:"id"`
	Name     string        `json:"name"`
	Slug     string        `json:"slug"`
	ParentID *string       `json:"parent_id"`
	Roles    []treeRoleDTO `json:"roles"`
	Children []treeNodeDTO `json:"children"`
}

type permissionItemDTO struct {
	Key         string   `json:"key"`
	Description string   `json:"description"`
	Module      string   `json:"module"`
	Level       string   `json:"level"`
	DependsOn   []string `json:"depends_on"`
}

type messageDTO struct {
	Message string `json:"message"`
}

// page is the paged list envelope: the items, the total, and the validated query echoed back.
type page[T any] struct {
	Items []T            `json:"items"`
	Total int            `json:"total"`
	Page  int            `json:"page"`
	Take  int            `json:"take"`
	Query map[string]any `json:"query"`
}
