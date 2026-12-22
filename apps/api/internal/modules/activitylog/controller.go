package activitylog

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

type controller struct {
	deps  deps.Deps
	svc   *service
	audit *activity.Writer
}

func newController(d deps.Deps) *controller {
	return &controller{deps: d, svc: newService(d.Pool, d.Now), audit: activity.New(d.Pool, d.Logger)}
}

func (c *controller) list(w http.ResponseWriter, r *http.Request) error {
	values := r.URL.Query()
	get := func(name string) (string, bool) {
		if !values.Has(name) {
			return "", false
		}
		return values.Get(name), true
	}
	q, issues := parseListQuery(get)
	if len(issues) > 0 {
		return validationError(issues)
	}
	// The scope comes from the database on each request, never from the token (ADR 0035 §4). In an act-as
	// session the user is the target, so the scope is the one of the target (BR-L3).
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	scope, err := rbac.CompanyScope(r.Context(), c.deps.Pool, user)
	if err != nil {
		return err
	}
	res, err := c.svc.listFor(r.Context(), q, scope)
	if err != nil {
		return err
	}
	items := make([]map[string]any, len(res.Items))
	for i, it := range res.Items {
		items[i] = it.toWire()
	}
	httpx.WriteSuccess(w, http.StatusOK, map[string]any{
		"items": items, "total": res.Total, "total_capped": res.TotalCapped,
		"page": res.Page, "take": res.Take, "query": q.echo(values.Has),
	})
	return nil
}

type cleanRequest struct {
	Mode string `json:"mode"`
	Days int    `json:"days"`
}

// clean enqueues one manual clean. River refuses a second one while a clean is queued, running, or
// waiting for a retry (a unique job, ADR 0034 item 5). The job and the audit row commit together.
func (c *controller) clean(w http.ResponseWriter, r *http.Request) error {
	var body cleanRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return validationError([]issue{{Code: "invalid_type", Path: []any{}, Message: "Body is not a valid clean request"}})
	}
	user, _ := auth.UserFrom(r.Context())
	args := CleanArgs{Days: body.Days, ActorEmail: user.Email}
	if user.Act != nil {
		args.ActorEmail, args.ActAsActorEmail = user.Email, user.Act.Email
	}

	var jobID int64
	err := db.InTx(r.Context(), c.deps.Pool, func(tx pgx.Tx) error {
		res, err := c.deps.Jobs.InsertTx(r.Context(), tx, args, nil)
		if err != nil {
			return err
		}
		if res.UniqueSkippedAsDuplicate {
			return httpx.Conflict("Pembersihan log sedang berjalan", "", nil)
		}
		jobID = res.Job.ID
		// The clean is global (BR-L6), so its row has no company: untagged, visible to the all scope only.
		return c.audit.LogTx(r.Context(), tx, activity.Clean,
			"Memulai pembersihan log lebih lama dari "+strconv.Itoa(body.Days)+" hari")
	})
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusAccepted, map[string]any{"jobId": strconv.FormatInt(jobID, 10)})
	return nil
}

// statusName maps a River job state to the BullMQ word of the contract (the web app polls on them).
func statusName(state string) string {
	switch state {
	case "running":
		return "active"
	case "scheduled", "retryable":
		return "delayed"
	case "discarded", "cancelled":
		return "failed"
	case "completed":
		return "completed"
	default: // available, pending
		return "waiting"
	}
}

func jobNotFound() *httpx.AppError { return httpx.NotFound("Job tidak ditemukan", "") }

func (c *controller) cleanStatus(w http.ResponseWriter, r *http.Request) error {
	jobID := r.PathValue("jobId")
	id, err := strconv.ParseInt(jobID, 10, 64)
	if err != nil {
		return jobNotFound()
	}
	row, err := c.deps.Jobs.JobGet(r.Context(), id)
	if errors.Is(err, river.ErrNotFound) || (err == nil && row.Kind != CleanArgs{}.Kind()) {
		return jobNotFound()
	}
	if err != nil {
		return err
	}

	state := string(row.State)
	out := map[string]any{"jobId": jobID, "status": statusName(state)}
	if state == "completed" {
		var recorded struct {
			Deleted *int `json:"deleted"`
		}
		if json.Unmarshal(row.Output(), &recorded) == nil && recorded.Deleted != nil {
			out["deleted"] = *recorded.Deleted
		}
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}
