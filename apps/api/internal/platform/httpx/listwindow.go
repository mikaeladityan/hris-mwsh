package httpx

// MaxListWindow is the largest end row `page × take` that a list query accepts (ADR 0013,
// MAX_LIST_WINDOW of @hris/shared). A list that counts rows stops its total at this value.
const MaxListWindow = 10_000

// ListWindowMessage is the message of the issue on `page` (ADR 0013, BR4).
const ListWindowMessage = "Halaman melebihi batas data"

// CheckListWindow refuses a list page whose end row `page × take` passes MaxListWindow with the 422
// ValidationError of the TypeScript API: one zod issue on the path ["page"]. Every list handler calls
// it after it has read page and take. The OpenAPI validator already bounded both values to int32.
func CheckListWindow(page, take int) error {
	// Both values are at most int32 range; the product of two such values fits in int64.
	if int64(page)*int64(take) > MaxListWindow {
		return Validation("Validasi gagal", []Issue{{Code: "custom", Path: []any{"page"}, Message: ListWindowMessage}})
	}
	return nil
}

// Issue is one entry of `details` of a validation error: the `{ code, path, message }` shape of a
// zod issue. The field order is the order that zod wrote.
type Issue struct {
	Code    string `json:"code"`
	Path    []any  `json:"path"`
	Message string `json:"message"`
}
