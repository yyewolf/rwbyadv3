package app

import (
	"errors"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/deps"
)

// idleApp is an app with no module to run: Start only waits for its end.
func idleApp() *App {
	return &App{
		deps:         &deps.Deps{},
		modules:      Modules{},
		shutdown:     make(chan struct{}, 1),
		errorChannel: make(chan error, 1),
	}
}

func TestStartReturnsTheFailure(t *testing.T) {
	a := idleApp()
	want := errors.New("the gateway did not open")
	a.errorChannel <- want
	if err := a.Start(); !errors.Is(err, want) {
		t.Errorf("Start = %v, want %v", err, want)
	}
}

func TestShutdownBeforeStartIsKept(t *testing.T) {
	a := idleApp()
	if err := a.Shutdown(); err != nil {
		t.Fatal(err)
	}
	if err := a.Start(); err != nil {
		t.Errorf("Start = %v, want nil after a shutdown", err)
	}
}
