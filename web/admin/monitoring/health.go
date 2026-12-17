package monitoring

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/monitor"
	"github.com/yyewolf/rwbyadv3/web/api"
)

// jobCount is one river job state's count.
type jobCount struct {
	State string `json:"state"`
	Count int64  `json:"count"`
}

// failedJob is one job that failed and is being retried or was discarded.
type failedJob struct {
	ID        string          `json:"id"`
	Kind      string          `json:"kind"`
	State     string          `json:"state"`
	Attempt   int             `json:"attempt"`
	Errors    json.RawMessage `json:"errors"`
	CreatedAt time.Time       `json:"createdAt"`
}

// reconStatus is the reconciliation the rollup last stored, on its day. A
// non-zero drift means a money path bypassed the ledger.
type reconStatus struct {
	Day               string  `json:"day"`
	MismatchedPlayers float64 `json:"mismatchedPlayers"`
	DriftLiens        float64 `json:"driftLiens"`
	DriftDust         float64 `json:"driftDust"`
}

// errorLogItem is one warn or error log record.
type errorLogItem struct {
	ID      string         `json:"id"`
	At      time.Time      `json:"at"`
	Level   string         `json:"level"`
	Message string         `json:"message"`
	Attrs   map[string]any `json:"attrs"`
}

// errorLogsInput is one page of the error logs, with its filters.
type errorLogsInput struct {
	Level  string `query:"level" doc:"Only this level, WARN or ERROR"`
	Query  string `query:"q" doc:"Only the logs whose message matches"`
	Cursor string `query:"cursor" doc:"The previous page's nextCursor"`
	Limit  int    `query:"limit" doc:"Page size, 1 to 200, 50 by default"`
}

// errorLogsPage is one page of the error logs, newest first.
type errorLogsPage struct {
	Items      []errorLogItem `json:"items"`
	NextCursor string         `json:"nextCursor"`
}

// healthOutput is the health page's data: the job queue, the queue's
// failures, the reconciliation and the error logs.
type healthOutput struct {
	Jobs       []jobCount    `json:"jobs"`
	FailedJobs []failedJob   `json:"failedJobs"`
	Recon      reconStatus   `json:"recon"`
	Errors     errorLogsPage `json:"errors"`
}

// healthInput is the health page's parameters: the error logs' filters sit
// at the top level.
type healthInput struct {
	Level  string `query:"level" doc:"Only this error log level, WARN or ERROR"`
	Query  string `query:"q" doc:"Only the error logs whose message matches"`
	Cursor string `query:"cursor" doc:"The previous page's nextCursor"`
	Limit  int    `query:"limit" doc:"Error log page size, 1 to 200, 50 by default"`
}

// jobsSQL counts the queue's jobs by state.
const jobsSQL = `SELECT state, COUNT(*)::bigint AS count FROM river_job GROUP BY state ORDER BY state`

// failedJobsSQL is the newest 20 jobs being retried or discarded, the
// queue's own failures.
const failedJobsSQL = `
SELECT id, kind, state::text AS state, attempt, created_at,
       COALESCE(to_jsonb(errors), '[]'::jsonb) AS errors
FROM river_job
WHERE state IN ('discarded', 'retryable')
ORDER BY COALESCE(finalized_at, attempted_at, created_at) DESC
LIMIT 20`

// failedJobRow scans one failed job; the errors column is the jsonb list
// of the attempts' messages, kept as the raw JSON it is.
type failedJobRow struct {
	ID        int64
	Kind      string
	State     string
	Attempt   int
	CreatedAt time.Time
	Errors    []byte
}

// reconDayRow scans the reconciliation metrics of one day.
type reconDayRow struct {
	Day    time.Time
	Metric string
	Value  float64
}

// reconSQL is the newest day the rollup stored reconciliation metrics for.
const reconSQL = `
SELECT day, metric, value
FROM daily_stats
WHERE metric IN ('recon.mismatched_players', 'recon.drift_liens', 'recon.drift_dust')
  AND day = (SELECT MAX(day) FROM daily_stats WHERE metric = 'recon.mismatched_players')`

// health reads the job queue straight from river_job, the reconciliation
// from the newest rollup that stored it — today's live values when none
// has — and one page of the error logs.
func (h *Handler) health(ctx context.Context, in *healthInput) (*api.Output[healthOutput], error) {
	out := &healthOutput{
		Jobs:       make([]jobCount, 0),
		FailedJobs: make([]failedJob, 0),
	}

	jobs, err := ant.Raw[jobCount](h.deps.DB, jobsSQL).All(ctx)
	if err != nil {
		return nil, handleErr("could not count the jobs", err)
	}
	out.Jobs = jobs

	rows, err := ant.Raw[failedJobRow](h.deps.DB, failedJobsSQL).All(ctx)
	if err != nil {
		return nil, handleErr("could not read the failed jobs", err)
	}
	for _, r := range rows {
		item := failedJob{
			ID:        strconv.FormatInt(r.ID, 10),
			Kind:      r.Kind,
			State:     r.State,
			Attempt:   r.Attempt,
			Errors:    json.RawMessage(r.Errors),
			CreatedAt: r.CreatedAt,
		}
		if len(item.Errors) == 0 {
			item.Errors = json.RawMessage("[]")
		}
		out.FailedJobs = append(out.FailedJobs, item)
	}

	out.Recon, err = h.reconStatus(ctx)
	if err != nil {
		return nil, err
	}

	errors, err := h.errorLogs(ctx, &errorLogsInput{
		Level:  in.Level,
		Query:  in.Query,
		Cursor: in.Cursor,
		Limit:  in.Limit,
	})
	if err != nil {
		return nil, err
	}
	out.Errors = *errors

	return api.OK(*out), nil
}

// reconStatus reads the newest stored reconciliation, or today's live
// values when the rollup has not stored any yet — a fresh ledger must not
// read as a clean one.
func (h *Handler) reconStatus(ctx context.Context) (reconStatus, error) {
	rows, err := ant.Raw[reconDayRow](h.deps.DB, reconSQL).All(ctx)
	if err != nil {
		return reconStatus{}, handleErr("could not read the reconciliation", err)
	}

	var status reconStatus
	for _, r := range rows {
		status.Day = r.Day.UTC().Format(time.DateOnly)
		switch r.Metric {
		case "recon.mismatched_players":
			status.MismatchedPlayers = r.Value
		case "recon.drift_liens":
			status.DriftLiens = r.Value
		case "recon.drift_dust":
			status.DriftDust = r.Value
		}
	}
	if status.Day != "" {
		return status, nil
	}

	// No rollup has stored a reconciliation yet: today's live one.
	today, err := monitor.Today(ctx, h.deps.DB)
	if err != nil {
		return reconStatus{}, handleErr("could not read today's reconciliation", err)
	}
	status.Day = time.Now().UTC().Format(time.DateOnly)
	for _, r := range today {
		switch r.Metric {
		case "recon.mismatched_players":
			status.MismatchedPlayers = r.Value
		case "recon.drift_liens":
			status.DriftLiens = r.Value
		case "recon.drift_dust":
			status.DriftDust = r.Value
		}
	}
	return status, nil
}

// errorLogs answers one page of the error logs, the same at|id cursor walk
// as the events.
func (h *Handler) errorLogs(ctx context.Context, in *errorLogsInput) (*errorLogsPage, error) {
	limit := clampLimit(in.Limit)

	conds := []ant.Cond{}
	if in.Level != "" {
		// A level matches whatever case it was written in.
		conds = append(conds, ant.SQLCond("level = ?", strings.ToUpper(in.Level)))
	}
	if in.Query != "" {
		conds = append(conds, ant.SQLCond("message ILIKE ?", "%"+likePattern(in.Query)+"%"))
	}
	if in.Cursor != "" {
		at, id, err := decodeCursor(in.Cursor)
		if err != nil {
			return nil, api.BadRequest("cursor is not valid.")
		}
		logID, err := uuid.Parse(id)
		if err != nil {
			return nil, api.BadRequest("cursor is not valid.")
		}
		conds = append(conds, pageBefore(&models.ErrorLogs.At, &models.ErrorLogs.ID, at, logID))
	}

	rows, err := h.deps.DB.ErrorLogs.
		Where(conds...).
		OrderByDesc(&models.ErrorLogs.At).
		ThenByDesc(&models.ErrorLogs.ID).
		Limit(limit + 1).
		All(ctx)
	if err != nil {
		return nil, handleErr("could not read the error logs", err)
	}

	page := errorLogsPage{Items: make([]errorLogItem, 0, len(rows))}
	for _, r := range first(rows, limit) {
		item := errorLogItem{
			ID:      r.ID.String(),
			At:      r.At,
			Level:   r.Level,
			Message: r.Message,
		}
		if r.Attrs != nil {
			item.Attrs = r.Attrs
		} else {
			item.Attrs = map[string]any{}
		}
		page.Items = append(page.Items, item)
	}
	if len(rows) > limit {
		last := rows[limit-1]
		page.NextCursor = encodeCursor(last.At, last.ID.String())
	}
	return &page, nil
}
