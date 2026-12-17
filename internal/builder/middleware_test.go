package builder_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/disgo/rest"

	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/monitor"
)

// newStubDeps is a *deps.Deps with only the CommandMention behavior the
// middleware uses.
func newStubDeps() *deps.Deps {
	d := &deps.Deps{}
	d.SetCommandMentions(map[string]string{"begin": "</begin:1>"})
	return d
}

type recordedRespond struct {
	responseType discord.InteractionResponseType
	data         discord.InteractionResponseData
}

func newTestEvent(t *testing.T, logBuf *bytes.Buffer, responds *[]recordedRespond, respondErr error) *handler.InteractionEvent {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(logBuf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	inter, err := discord.UnmarshalInteraction([]byte(`{
		"id": "1783276000000000000",
		"type": 2,
		"application_id": "1783276000000000001",
		"token": "test-token",
		"version": 1,
		"user": {"id": "42"},
		"data": {"id": "1783276000000000002", "name": "star", "type": 1}
	}`))
	if err != nil {
		t.Fatal(err)
	}

	return &handler.InteractionEvent{
		InteractionCreate: &events.InteractionCreate{
			GenericEvent: events.NewGenericEvent(&bot.Client{Logger: logger}, 0, 0),
			Interaction:  inter,
			Respond: func(responseType discord.InteractionResponseType, data discord.InteractionResponseData, _ ...rest.RequestOpt) error {
				*responds = append(*responds, recordedRespond{responseType: responseType, data: data})
				return respondErr
			},
		},
		Ctx: context.Background(),
	}
}

func TestInteractionStampsContextID(t *testing.T) {
	var buf bytes.Buffer
	var responds []recordedRespond
	event := newTestEvent(t, &buf, &responds, nil)

	next := func(e *handler.InteractionEvent) error {
		id, ok := e.Ctx.Value(builder.ContextIdKey).(string)
		if !ok || id == "" {
			t.Errorf("expected non-empty context id in e.Ctx, got %q (ok=%v)", id, ok)
		}
		return nil
	}

	if err := builder.Interaction(newStubDeps())(next)(event); err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}

	if len(responds) != 0 {
		t.Errorf("expected no respond, got %d", len(responds))
	}
	if !strings.Contains(buf.String(), "interaction handled") {
		t.Errorf("expected log to contain %q, got %q", "interaction handled", buf.String())
	}
}

// TestInteractionCountsCommand: the middleware counts the command under its
// normalized path and marks the user active, both through the deps' monitor.
func TestInteractionCountsCommand(t *testing.T) {
	var buf bytes.Buffer
	var responds []recordedRespond
	event := newTestEvent(t, &buf, &responds, nil)

	d := newStubDeps()
	u := monitor.NewUsage(nil)
	d.Monitor = u

	next := func(e *handler.InteractionEvent) error { return nil }

	if err := builder.Interaction(d)(next)(event); err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}

	if got := u.Pending(); got["command /star"] != 1 {
		t.Fatalf("pending = %v, want one count of command /star", got)
	}
}

func TestInteractionRespondsGenericError(t *testing.T) {
	var buf bytes.Buffer
	var responds []recordedRespond
	event := newTestEvent(t, &buf, &responds, nil)

	next := func(e *handler.InteractionEvent) error { return errors.New("boom") }

	if err := builder.Interaction(newStubDeps())(next)(event); err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}

	if len(responds) != 1 {
		t.Fatalf("expected exactly one respond, got %d", len(responds))
	}
	if responds[0].responseType != discord.InteractionResponseTypeCreateMessage {
		t.Errorf("expected response type %v, got %v", discord.InteractionResponseTypeCreateMessage, responds[0].responseType)
	}
	mc, ok := responds[0].data.(discord.MessageCreate)
	if !ok {
		t.Fatalf("expected MessageCreate data, got %T", responds[0].data)
	}
	id, _ := event.Ctx.Value(builder.ContextIdKey).(string)
	if id == "" || !strings.Contains(mc.Content, id) {
		t.Errorf("expected content %q to contain the ctx id %q", mc.Content, id)
	}

	logged := buf.String()
	if !strings.Contains(logged, "interaction failed") {
		t.Errorf("expected log to contain %q, got %q", "interaction failed", logged)
	}
	if !strings.Contains(logged, "boom") {
		t.Errorf("expected log to contain %q, got %q", "boom", logged)
	}
}

func TestInteractionMapsNoPlayerError(t *testing.T) {
	var buf bytes.Buffer
	var responds []recordedRespond
	event := newTestEvent(t, &buf, &responds, nil)

	next := func(e *handler.InteractionEvent) error {
		return fmt.Errorf("load: %w", models.ErrNoPlayer)
	}

	if err := builder.Interaction(newStubDeps())(next)(event); err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}

	if len(responds) != 1 {
		t.Fatalf("expected exactly one respond, got %d", len(responds))
	}
	mc, ok := responds[0].data.(discord.MessageCreate)
	if !ok {
		t.Fatalf("expected MessageCreate data, got %T", responds[0].data)
	}
	if !strings.Contains(mc.Content, "</begin:1>") {
		t.Errorf("expected content %q to contain %q", mc.Content, "</begin:1>")
	}

	logged := buf.String()
	if strings.Contains(logged, "level=ERROR") {
		t.Errorf("expected no ERROR records, got %q", logged)
	}
	if !strings.Contains(logged, "level=INFO") {
		t.Errorf("expected at least one INFO record, got %q", logged)
	}
}

func TestInteractionSwallowsRespondFailure(t *testing.T) {
	var buf bytes.Buffer
	var responds []recordedRespond
	event := newTestEvent(t, &buf, &responds, errors.New("already responded"))

	next := func(e *handler.InteractionEvent) error { return errors.New("boom") }

	if err := builder.Interaction(newStubDeps())(next)(event); err != nil {
		t.Fatalf("expected nil error even when respond fails, got %v", err)
	}

	logged := buf.String()
	if !strings.Contains(logged, "failed to respond") {
		t.Errorf("expected log to contain %q, got %q", "failed to respond", logged)
	}
	if !strings.Contains(logged, "already responded") {
		t.Errorf("expected log to contain %q, got %q", "already responded", logged)
	}
}
