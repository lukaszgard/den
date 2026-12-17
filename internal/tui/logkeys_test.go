package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/lukaszgard/den/internal/service"
	"github.com/lukaszgard/den/internal/tui/msgs"
)

// C copies a log and ctrl+l clears it, in App Logs and in the detail view.
// The root model holds keys of its own (c connects), so these pin that both
// get through it to the view on screen. The views' own tests cover the rest.

// loggingSvc is a service with lines in its log, which it can clear.
type loggingSvc struct {
	*fakeSvc
	lines []string
	seq   uint64
}

func (s *loggingSvc) Logs() []string { return s.lines }
func (s *loggingSvc) LogSeq() uint64 { return s.seq }
func (s *loggingSvc) ClearLogs()     { s.lines = nil; s.seq++ }

func TestLogKeysReachTheDetailView(t *testing.T) {
	copied := clipboard(t)
	svc := &loggingSvc{fakeSvc: newSvc(service.TypeRDS, "db"), lines: []string{"first", "second"}, seq: 2}
	h := newHarness(t, managerWith(svc), nil)
	h.press("right", "enter")

	h.press("C")
	if *copied != "first\nsecond" || h.m.flashMsg != "copied 2 lines" {
		t.Fatalf("copied %q, flash %q: C should copy the log", *copied, h.m.flashMsg)
	}
	h.press("ctrl+l")
	if svc.lines != nil || h.m.flashMsg != "cleared 2 lines" || strings.Contains(plain(h.m), "second") {
		t.Fatalf("flash %q: ctrl+l should clear the log:\n%s", h.m.flashMsg, plain(h.m))
	}
	if starts, _, _ := svc.counts(); starts != 0 || !h.m.showDetail {
		t.Fatal("C or ctrl+l did something besides the log")
	}
}

func TestLogKeysReachAppLogs(t *testing.T) {
	copied := clipboard(t)
	h := newHarness(t, managerWith(), nil)
	h.m.logger.Info("a line of den's")
	h.openPane(paneLogs)
	h.press("enter")
	h.send(msgs.TickMsg{Time: time.Now()}) // the Logs pane reads the log on a tick

	h.press("C")
	if !strings.HasSuffix(*copied, "a line of den's") || !strings.HasPrefix(h.m.flashMsg, "copied ") {
		t.Fatalf("copied %q, flash %q: C should copy the panel", *copied, h.m.flashMsg)
	}
	h.press("ctrl+l")
	if len(h.m.logger.Lines(true)) != 0 || !strings.HasPrefix(h.m.flashMsg, "cleared ") || strings.Contains(plain(h.m), "a line of den's") {
		t.Fatalf("flash %q: ctrl+l should clear the panel:\n%s", h.m.flashMsg, plain(h.m))
	}
}
