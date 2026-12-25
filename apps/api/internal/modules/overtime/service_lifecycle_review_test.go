package overtime

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Review tobo-r1 fixes of the order lifecycle (slices s25 and s26). DB tests: CI only.

// noticeLinks reads the links of the notices of one account and title.
func (e *lifeEnv) noticeLinks(account, title string) []string {
	e.t.Helper()
	rows, err := e.pool.Query(context.Background(), `SELECT COALESCE(link, '') FROM notifications WHERE account_id = $1 AND title = $2 ORDER BY link`, account, title)
	if err != nil {
		e.t.Fatalf("read notice links: %v", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var link string
		if err := rows.Scan(&link); err != nil {
			e.t.Fatalf("scan notice link: %v", err)
		}
		out = append(out, link)
	}
	if err := rows.Err(); err != nil {
		e.t.Fatalf("read notice links: %v", err)
	}
	return out
}

// BR17, AC20, tobo-r1-s26-F1: the creator is an Atasan, not the employee of the order. The notice of a decision opens the
// order list page, which the creator can read. The own-order page answers 404 to the creator. The acceptance request to the
// employee keeps the own-order page.
func TestOrderDecisionNoticeLinks_BR17(t *testing.T) {
	e := newLifeEnv(t)

	rejected := e.mustCreate(e.request(tue, "18:00", "22:00", "")).Order
	if err := e.decideAs(e.src, e.dimasCaller(), rejected.ID, false, 1, newKey()); err != nil {
		t.Fatalf("reject: %v", err)
	}
	if got := e.noticeLinks(e.leadAcc, titleDecision); len(got) != 1 || got[0] != "/lembur/perintah/"+rejected.ID {
		t.Fatalf("creator links after the rejection = %v, want /lembur/perintah/%s", got, rejected.ID)
	}

	approved := e.approvedOrder(wed, "18:00", "22:00")
	want := []string{"/lembur/perintah/" + rejected.ID, "/lembur/perintah/" + approved.ID}
	slices.Sort(want)
	if creator := e.noticeLinks(e.leadAcc, titleDecision); !slices.Equal(creator, want) {
		t.Fatalf("creator links after the approval = %v, want %v", creator, want)
	}
	if got := e.noticeLinks(e.empAcc, titleAcceptanceRequest); len(got) != 1 || got[0] != "/me/permohonan/lembur/"+approved.ID {
		t.Fatalf("employee links = %v, want /me/permohonan/lembur/%s", got, approved.ID)
	}
}

// BR15, AC28, tobo-r1-s31-F2, s32-F1: a page past the end has no row and still reports the total of the list. A page number
// whose offset does not fit in 32 bits does not wrap to the first page.
func TestListVisibleOrdersPastTheEnd(t *testing.T) {
	e := newLifeEnv(t)
	e.mustCreate(e.request(tue, "18:00", "20:00", ""))
	e.mustCreate(e.request(wed, "18:00", "20:00", ""))
	actor := Actor{AccountID: e.sintaAcc, Scope: rbac.Scope{All: true}}

	for name, q := range map[string]OrderListQuery{
		"third page of one":    {Page: 3, Take: 1},
		"offset over 32 bits":  {Page: 67108865, Take: 64},
		"first page, all rows": {Page: 1, Take: 25},
	} {
		page, err := e.svc.ListVisibleOrders(e.ctx, actor, OrderAccess{Read: true}, q)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		wantItems := 0
		if q.Page == 1 {
			wantItems = 2
		}
		if len(page.Items) != wantItems || page.Total != 2 {
			t.Errorf("%s: %d items, total %d; want %d items, total 2", name, len(page.Items), page.Total, wantItems)
		}
	}
}

// S05, tobo-r1-s26-F2: the notice of an Atasan step goes only to an account that has the company of the order in scope. The
// access of the Atasan is revoked between the stored Atasan and the activation of the step.
func TestApproversOfAtasanNeedsCompanyAccess(t *testing.T) {
	e := newLifeEnv(t)
	order := e.mustCreate(e.request(tue, "18:00", "22:00", "")).Order
	step := store.OvertimeOrderStep{ApproverKind: "ATASAN", ApproverEmployeeID: pgtype.Text{String: e.boss, Valid: true}}
	q := store.New(e.pool)

	got, err := e.svc.approversOf(e.ctx, e.pool, q, order, step)
	if err != nil || len(got) != 0 {
		t.Fatalf("approvers with no company access = %v, %v; want none", got, err)
	}

	e.exec(`INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, e.bossAcc, order.CompanyID)
	got, err = e.svc.approversOf(e.ctx, e.pool, q, order, step)
	if err != nil || len(got) != 1 || got[0] != e.bossAcc {
		t.Fatalf("approvers with company access = %v, %v; want %s", got, err, e.bossAcc)
	}
}
