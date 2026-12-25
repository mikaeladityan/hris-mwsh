package overtime

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
)

// The wire mapping of the read side (plan T61): the store rows and the views become the contract types. A response field
// that depends on the caller (can_cancel, my_step_order) comes ready from the service (S10).

func wireInstant(t pgtype.Timestamptz) contract.PermohonanInstant {
	return contract.PermohonanInstant(t.Time)
}

func wireInstantPtr(t pgtype.Timestamptz) *contract.PermohonanInstant {
	if !t.Valid {
		return nil
	}
	v := wireInstant(t)
	return &v
}

func wireDate(d pgtype.Date) contract.PermohonanDate { return openapi_types.Date{Time: d.Time} }

func intPtr(v pgtype.Int4) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int32)
	return &n
}

func textPtr(v pgtype.Text) *string {
	if !v.Valid {
		return nil
	}
	return &v.String
}

func windowMinutes(v pgtype.Int4) int { return int(v.Int32) }

func firstName(names ...pgtype.Text) *string {
	for _, n := range names {
		if n.Valid && n.String != "" {
			return &n.String
		}
	}
	return nil
}

func wireSteps(rows []store.ListStepViewsRow) []contract.OvertimeStep {
	out := make([]contract.OvertimeStep, 0, len(rows))
	for _, r := range rows {
		step := contract.OvertimeStep{
			ApproverKind: contract.WorkflowApproverKind(r.ApproverKind),
			ApproverName: firstName(r.StoredApproverName, r.DeciderName),
			DecidedAt:    wireInstantPtr(r.DecidedAt),
			Note:         textPtr(r.Note),
			Status:       contract.OvertimeStepStatus(r.Status),
			StepOrder:    int(r.StepOrder),
		}
		// The due time is set only for the step that decides now (contract: OvertimeStep).
		if r.Status == "PENDING" {
			step.DueAt = wireInstantPtr(r.DueAt)
		}
		out = append(out, step)
	}
	return out
}

func wireOrder(v OrderView) contract.ResponseOvertimeOrder {
	o := v.Order
	zone := v.TimeZone
	canCancel := v.CanCancel
	out := contract.ResponseOvertimeOrder{
		AcceptedAt: wireInstantPtr(o.AcceptedAt), CanCancel: &canCancel, CancelledAt: wireInstantPtr(o.CancelledAt),
		Compensation: contract.OvertimeCompensation(o.Compensation), CreatedAt: wireInstant(o.CreatedAt), CreatedByName: o.CreatedByName,
		CurrentStepOrder: intPtr(o.CurrentStepOrder), DayType: contract.OvertimeDayType(o.DayType), DecidedAt: wireInstantPtr(o.DecidedAt),
		EmployeeId: o.EmployeeID, EmployeeName: o.EmployeeName, EmployeeNumber: o.EmployeeNumber, Id: o.ID,
		MyStepOrder: v.MyStepOrder, Reason: o.Reason, Reference: o.Reference, RowVersion: int(o.RowVersion),
		Status: contract.OvertimeOrderStatus(o.Status), Steps: wireSteps(v.Steps), TimeZone: &zone,
		WindowEnd: wireInstant(o.WindowEnd), WindowMinutes: windowMinutes(o.WindowMinutes), WindowStart: wireInstant(o.WindowStart),
		WorkDate: wireDate(o.WorkDate),
	}
	if v.Realization != nil {
		r := v.Realization
		var verified *int
		if r.Verified != nil {
			n := int(*r.Verified)
			verified = &n
		}
		out.Realization = &contract.OvertimeOrderRealization{
			Id: r.ID, ProposedMinutes: int(r.Proposed), RevisionNo: int(r.RevisionNo),
			Status: contract.OvertimeRealizationStatus(r.Status), VerifiedMinutes: verified,
		}
	}
	return out
}

func wireMyOrder(v OrderView) contract.ResponseOvertimeMyOrder {
	o := v.Order
	zone := v.TimeZone
	return contract.ResponseOvertimeMyOrder{
		Compensation: contract.OvertimeCompensation(o.Compensation), DayType: contract.OvertimeDayType(o.DayType), Id: o.ID,
		Reason: o.Reason, Reference: o.Reference, RowVersion: int(o.RowVersion), Status: contract.OvertimeOrderStatus(o.Status),
		Steps: wireSteps(v.Steps), TimeZone: &zone, WindowEnd: wireInstant(o.WindowEnd),
		WindowMinutes: windowMinutes(o.WindowMinutes), WindowStart: wireInstant(o.WindowStart), WorkDate: wireDate(o.WorkDate),
	}
}

func wireMyOrderRow(r store.ListOwnOrdersRow, zones zoneIndex) contract.OvertimeMyOrderRow {
	zone := zones.of(r.EmployeeID, r.WorkDate.Time)
	return contract.OvertimeMyOrderRow{
		DayType: contract.OvertimeDayType(r.DayType), Id: r.ID, Reference: r.Reference, Status: contract.OvertimeOrderStatus(r.Status),
		TimeZone: &zone, WindowEnd: wireInstant(r.WindowEnd), WindowStart: wireInstant(r.WindowStart), WorkDate: wireDate(r.WorkDate),
	}
}

func wireOrderRow(r store.ListOrdersRow, zones zoneIndex) contract.OvertimeOrderRow {
	zone := zones.of(r.EmployeeID, r.WorkDate.Time)
	return contract.OvertimeOrderRow{
		Compensation: contract.OvertimeCompensation(r.Compensation), DayType: contract.OvertimeDayType(r.DayType),
		EmployeeId: r.EmployeeID, EmployeeName: r.EmployeeName, EmployeeNumber: r.EmployeeNumber, Id: r.ID, Reference: r.Reference,
		Status: contract.OvertimeOrderStatus(r.Status), TimeZone: &zone, WindowEnd: wireInstant(r.WindowEnd),
		WindowMinutes: windowMinutes(r.WindowMinutes), WindowStart: wireInstant(r.WindowStart), WorkDate: wireDate(r.WorkDate),
	}
}

func wireRealizationRow(r store.ListRealizationsRow, verified map[string]store.OvertimeVerification, zones zoneIndex) contract.OvertimeRealizationRow {
	zone := zones.of(r.EmployeeID, r.WorkDate.Time)
	var minutes *int
	if v, ok := verified[r.ID]; ok {
		n := int(v.VerifiedMinutes)
		minutes = &n
	}
	return contract.OvertimeRealizationRow{
		EmployeeId: r.EmployeeID, EmployeeName: r.EmployeeName, Id: r.ID, OrderId: r.OrderID, OrderReference: r.OrderReference,
		ProposedMinutes: int(r.ProposedMinutes), Status: contract.OvertimeRealizationStatus(r.Status), TimeZone: &zone,
		VerifiedMinutes: minutes, WindowEnd: wireInstant(r.WindowEnd), WindowStart: wireInstant(r.WindowStart), WorkDate: wireDate(r.WorkDate),
	}
}

// wireRealization maps one realization. The current revision and value are the newest verification (S13, BR14).
func wireRealization(v RealizationView) (contract.ResponseOvertimeRealization, error) {
	r := v.Row
	var stored []snapshotInterval
	if err := json.Unmarshal(r.WorkedIntervals, &stored); err != nil {
		return contract.ResponseOvertimeRealization{}, fmt.Errorf("overtime: decode worked intervals: %w", err)
	}
	intervals := make([]contract.OvertimeWorkedInterval, 0, len(stored))
	for _, p := range stored {
		in, errIn := time.Parse(time.RFC3339Nano, p.In)
		out, errOut := time.Parse(time.RFC3339Nano, p.Out)
		if errIn != nil || errOut != nil {
			return contract.ResponseOvertimeRealization{}, fmt.Errorf("overtime: worked interval %q to %q is not a time", p.In, p.Out)
		}
		intervals = append(intervals, contract.OvertimeWorkedInterval{In: contract.PermohonanInstant(in), Out: contract.PermohonanInstant(out)})
	}
	history := make([]contract.OvertimeVerification, 0, len(v.Verifications))
	var revision int
	var verified *int
	for _, h := range v.Verifications {
		name := h.VerifierEmail.String
		if h.VerifierName.Valid {
			name = h.VerifierName.String
		}
		history = append(history, contract.OvertimeVerification{
			CreatedAt: wireInstant(h.CreatedAt), Reason: h.Reason, RevisionNo: int(h.RevisionNo),
			VerifiedByName: name, VerifiedMinutes: int(h.VerifiedMinutes),
		})
		// The history is oldest first, so the last row is the current value.
		revision = int(h.RevisionNo)
		n := int(h.VerifiedMinutes)
		verified = &n
	}
	zone := v.TimeZone
	return contract.ResponseOvertimeRealization{
		Compensation: contract.OvertimeCompensation(r.Compensation), DayType: contract.OvertimeDayType(r.DayType),
		EmployeeId: r.EmployeeID, EmployeeName: r.EmployeeName, Id: r.ID, OrderId: r.OrderID, OrderReference: r.OrderReference,
		ProposedMinutes: int(r.ProposedMinutes), RevisionNo: revision, Status: contract.OvertimeRealizationStatus(r.Status),
		TimeZone: &zone, Verifications: history, VerifiedMinutes: verified, WindowEnd: wireInstant(r.WindowEnd),
		WindowStart: wireInstant(r.WindowStart), WorkDate: wireDate(r.WorkDate), WorkedIntervals: intervals,
	}, nil
}

func wireHolidayRow(h store.ListHolidayWorkRow, ready bool) contract.OvertimeHolidayWorkRow {
	return contract.OvertimeHolidayWorkRow{
		DecidedAt: wireInstantPtr(h.DecidedAt), DecisionNote: textPtr(h.DecisionNote), EmployeeId: h.EmployeeID,
		EmployeeName: h.EmployeeName, EmployeeNumber: h.EmployeeNumber, Id: h.ID, ProposalRevision: int(h.ProposalRevision),
		ProposedUnits: int(h.ProposedUnits), Ready: ready, ReferenceMinutes: int(h.ReferenceMinutes),
		Source: contract.OvertimeHolidaySource(h.Source), Status: contract.OvertimeHolidayStatus(h.Status),
		WorkDate: wireDate(h.WorkDate), WorkedMinutes: int(h.WorkedMinutes),
	}
}

func wireHolidayView(v HolidayWorkView) contract.OvertimeHolidayWorkRow {
	h := v.Row
	return wireHolidayRow(store.ListHolidayWorkRow{
		ID: h.ID, EmployeeID: h.EmployeeID, WorkDate: h.WorkDate, Source: h.Source, ReferenceMinutes: h.ReferenceMinutes,
		WorkedMinutes: h.WorkedMinutes, ProposedUnits: h.ProposedUnits, ProposalRevision: h.ProposalRevision, Status: h.Status,
		DecidedAt: h.DecidedAt, DecisionNote: h.DecisionNote, EmployeeName: h.EmployeeName, EmployeeNumber: h.EmployeeNumber,
	}, v.Ready)
}
