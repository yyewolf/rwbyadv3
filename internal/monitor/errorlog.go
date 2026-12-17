package monitor

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// errorQueueSize is how many warn/error records wait for the writer. When
// it is full, records are dropped: logging must never block or fail a
// request.
const errorQueueSize = 1024

// writerKey marks the contexts every database call the writer makes runs
// on. ant logs each failed statement through its configured logger — in
// production the wrapping handler itself — with the statement's context, so
// without the mark one failed write would queue its own error and retry
// forever.
type writerKey struct{}

// writerContext marks ctx as the error writer's.
func writerContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, writerKey{}, true)
}

// errorRecord is one queued slog record, its attrs flattened to a map for
// the error_logs jsonb column.
type errorRecord struct {
	at      time.Time
	level   string
	message string
	attrs   map[string]any
}

// log is the row the writer inserts.
func (r errorRecord) log() *models.ErrorLog {
	return &models.ErrorLog{
		At:      r.at,
		Level:   r.level,
		Message: r.message,
		Attrs:   r.attrs,
	}
}

// ErrorHandler wraps the bot's JSON handler: every record is forwarded to
// inner untouched, and records at warn or above are queued for the writer
// Start runs, which batch-inserts them into error_logs. The queue is
// buffered and drops when full, so logging never blocks.
//
// The writer itself logs through inner only: a failure that went through
// this handler would queue itself and retry forever.
type ErrorHandler struct {
	inner slog.Handler
	queue chan errorRecord
	pre   []slog.Attr
	group string
	once  sync.Once
	done  chan struct{}
}

// NewErrorHandler wraps inner. Records queue from the first log, even
// before Start.
func NewErrorHandler(inner slog.Handler) *ErrorHandler {
	return &ErrorHandler{
		inner: inner,
		queue: make(chan errorRecord, errorQueueSize),
		done:  make(chan struct{}),
	}
}

// Enabled passes through to inner.
func (h *ErrorHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

// Handle forwards the record to inner and queues it when it is a warning or
// an error that did not come from the writer itself. It never blocks: a
// full queue drops the record.
func (h *ErrorHandler) Handle(ctx context.Context, r slog.Record) error {
	if r.Level >= slog.LevelWarn && ctx.Value(writerKey{}) == nil {
		rec := errorRecord{
			at:      r.Time,
			level:   r.Level.String(),
			message: r.Message,
			attrs:   h.flatten(&r),
		}
		select {
		case h.queue <- rec:
		default:
		}
	}
	return h.inner.Handle(ctx, r)
}

// WithAttrs returns a handler queuing to the same writer, its attrs
// flattened into every record it queues.
func (h *ErrorHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &ErrorHandler{
		inner: h.inner.WithAttrs(attrs),
		queue: h.queue,
		pre:   append(append([]slog.Attr{}, h.pre...), attrs...),
		group: h.group,
	}
}

// WithGroup returns a handler queuing to the same writer. The captured
// record flattens grouping: its attrs are nested one level under the
// group's name, and attrs added after the group stay at the top — only
// inner gets exact grouping.
func (h *ErrorHandler) WithGroup(name string) slog.Handler {
	return &ErrorHandler{
		inner: h.inner.WithGroup(name),
		queue: h.queue,
		pre:   h.pre,
		group: name,
	}
}

// flatten merges the handler's pre-attrs and the record's attrs into one
// map, the shape error_logs keeps.
func (h *ErrorHandler) flatten(r *slog.Record) map[string]any {
	if len(h.pre) == 0 && r.NumAttrs() == 0 {
		return nil
	}

	out := make(map[string]any, len(h.pre)+r.NumAttrs())
	for _, a := range h.pre {
		out[a.Key] = attrValue(a.Value)
	}

	if r.NumAttrs() > 0 {
		attrs := make(map[string]any, r.NumAttrs())
		r.Attrs(func(a slog.Attr) bool {
			attrs[a.Key] = attrValue(a.Value)
			return true
		})
		if h.group != "" {
			out[h.group] = attrs
		} else {
			for k, v := range attrs {
				out[k] = v
			}
		}
	}

	return out
}

// attrValue unwraps a slog value for jsonb: groups become nested maps.
func attrValue(v slog.Value) any {
	if v.Kind() != slog.KindGroup {
		return v.Any()
	}

	out := make(map[string]any, len(v.Group()))
	for _, a := range v.Group() {
		out[a.Key] = attrValue(a.Value)
	}
	return out
}

// Start runs the writer until ctx ends: it drains the queue in bursts and
// batch-inserts the records into error_logs, then writes whatever is left
// when the context ends. Every database call the writer makes runs on a
// marked context, so ant's failed-statement logs never queue themselves.
// Start only ever starts one writer.
func (h *ErrorHandler) Start(ctx context.Context, db *models.DB) {
	if db == nil {
		h.once.Do(func() { close(h.done) })
		return
	}

	h.once.Do(func() {
		go h.write(writerContext(ctx), db)
	})
}

// Wait blocks until the writer started by Start has returned, having
// drained and written whatever was queued when its context ended.
func (h *ErrorHandler) Wait() { <-h.done }

// write consumes the queue until the context ends.
func (h *ErrorHandler) write(ctx context.Context, db *models.DB) {
	defer close(h.done)

	// The writer's own failures log here, straight to inner: through this
	// handler they would queue themselves.
	logs := slog.New(h.inner)

	flush := func(ctx context.Context, batch []*models.ErrorLog) {
		if len(batch) == 0 {
			return
		}
		if err := db.ErrorLogs.Insert(ctx, batch...); err != nil {
			logs.Error("monitor: could not write error logs",
				slog.Int("count", len(batch)), slog.Any("err", err))
		}
	}

	for {
		select {
		case <-ctx.Done():
			// Drain what is queued and write it with a fresh, marked
			// context of its own: the app's is already gone.
			var batch []*models.ErrorLog
			for {
				select {
				case rec := <-h.queue:
					batch = append(batch, rec.log())
				default:
					final, cancel := context.WithTimeout(writerContext(context.Background()), flushTimeout)
					flush(final, batch)
					cancel()
					return
				}
			}
		case rec := <-h.queue:
			batch := []*models.ErrorLog{rec.log()}
		drain:
			for {
				select {
				case more := <-h.queue:
					batch = append(batch, more.log())
				default:
					break drain
				}
			}
			flush(ctx, batch)
		}
	}
}
