package permohonan

// The preview of a request form (api.md POST /me/requests/preview and POST /requests/preview). It writes nothing. It
// runs the same inspection as the create service, so the form and the submit never disagree (BR1, AC13).

import (
	"context"
	"fmt"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// Preview checks the form and returns the count and the hold check. A broken rule returns the same 422 as the submit.
// A missing required file is not an error here: the answer says attachment_required and the form asks for the file.
// A hold above the available balance is hold_ok false with a 200 (contract), not an error (BR16).
func (s *service) Preview(ctx context.Context, d dbtx, f formInput) (contract.ResponsePermohonanPreview, error) {
	checked, err := s.inspect(ctx, d, f)
	if err != nil {
		return contract.ResponsePermohonanPreview{}, err
	}
	out := contract.ResponsePermohonanPreview{
		Units:              checked.Units,
		HoldOk:             true,
		AttachmentRequired: checked.AttachmentRequired,
		AttachmentAllowed:  checked.AttachmentAllowed,
	}
	if f.Kind != store.PermohonanKindTIMEOFF || checked.Type.Deducts == timeoffports.DeductsNone {
		return out, nil
	}

	balances, err := s.Ledger.Balances(ctx, d, checked.Employee.ID, checked.Today)
	if err != nil {
		return contract.ResponsePermohonanPreview{}, fmt.Errorf("permohonan: read balances: %w", err)
	}
	available := 0
	for _, b := range balances {
		if b.Bucket == string(checked.Type.Deducts) {
			available = b.Available
		}
	}
	out.AvailableUnits = &available
	out.HoldOk = checked.Units <= available
	return out, nil
}
