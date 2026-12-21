package activitylog

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/activitylog/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

type controller struct {
	deps deps.Deps
	svc  *service
}

func newController(d deps.Deps) *controller {
	return &controller{deps: d, svc: newService(d.Pool, d.Now)}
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
	res, err := c.svc.list(r.Context(), q)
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

// identityOf is the audit identity of the request user (BR12).
func identityOf(u auth.User) auditIdentity {
	if u.Act != nil {
		return auditIdentity{Email: u.Act.Email, ActAsTarget: u.Email}
	}
	return auditIdentity{Email: u.Email}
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
		return logActivity(r.Context(), tx, identityOf(user), store.LogActivitiesCLEAN,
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
