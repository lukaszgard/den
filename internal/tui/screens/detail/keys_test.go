package detail

import (
	"strings"
	"testing"
	"time"

	"github.com/lukaszgard/den/internal/service"
	"github.com/lukaszgard/den/internal/tui/components"
	"github.com/lukaszgard/den/internal/tui/msgs"
	"github.com/lukaszgard/den/internal/tui/testkeys"

	tea "charm.land/bubbletea/v2"
)

// flashOf runs cmd and returns the flash it produces, "" for none.
func flashOf(cmd tea.Cmd) string {
	if cmd == nil {
		return ""
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			if text := flashOf(c); text != "" {
				return text
			}
		}
		return ""
	}
	if f, ok := msg.(msgs.StatusFlashMsg); ok {
		return f.Text
	}
	return ""
}

// The runtime toggles are keys of the view: each flips the service's own
// setting and says which way it went.
func TestToggleKeysFlipTheServiceSettings(t *testing.T) {
	cases := []struct {
		typ   string
		key   string
		value func(*toggleSvc) bool
		flash string
	}{
		{service.TypeTunnel, "r", func(s *toggleSvc) bool { return s.reconnect }, "reconnect"},
		{service.TypeTunnel, "m", func(s *toggleSvc) bool { return s.monitor }, "monitor"},
		{service.TypeTunnel, "H", func(s *toggleSvc) bool { return s.health }, "health check"},
		{service.TypeVPN, "r", func(s *toggleSvc) bool { return s.reconnect }, "reconnect"},
		{service.TypeVPN, "H", func(s *toggleSvc) bool { return s.health }, "health check"},
	}
	for _, c := range cases {
		svc := &toggleSvc{fakeSvc: &fakeSvc{typ: c.typ, cmd: "ssh -N -D 1080 -L 5432:db:5432 bastion"}}
		m := New(svc, nil, 120, 30)
		m, cmd := m.Update(testkeys.Text(c.key))
		if !c.value(svc) {
			t.Errorf("%s %s: the setting was not turned on", c.typ, c.key)
		}
		if got := flashOf(cmd); !strings.Contains(got, c.flash) {
			t.Errorf("%s %s: flash %q, want it to name %q", c.typ, c.key, got, c.flash)
		}
		if c.typ == service.TypeTunnel && !strings.Contains(m.View(), "1080, 5432") {
			t.Errorf("a tunnel with two forwards should list both ports:\n%s", m.View())
		}
	}
}

func TestDataStoreKeys(t *testing.T) {
	svc := &tokenSvc{fakeSvc: &fakeSvc{typ: service.TypeRDS, cmd: "psql host=localhost"}}
	m := New(svc, nil, 120, 30)

	m, cmd := m.Update(testkeys.Text("a"))
	if !svc.reconnect || !strings.Contains(flashOf(cmd), "auto-reconnect") {
		t.Fatal("a should toggle auto-reconnect")
	}
	m, cmd = m.Update(testkeys.Text("p"))
	if got := flashOf(cmd); !strings.Contains(got, "connect first") {
		t.Fatalf("p without a token: flash %q, want a pointer to connecting first", got)
	}
	if m.ConnectCommand() != "psql host=localhost" || m.Service() != service.Service(svc) || m.Init() != nil {
		t.Fatal("the view does not report its service")
	}
}

// A new log line reaches the view on the next tick.
func TestTickRefreshesTheLogs(t *testing.T) {
	svc := &fakeSvc{cmd: "redis-cli", logs: []string{"first line"}}
	m := New(svc, nil, 120, 30)
	svc.logs = append(svc.logs, "second line")
	m, _ = m.Update(msgs.TickMsg{})
	if !strings.Contains(m.View(), "second line") {
		t.Fatalf("the tick did not bring the new line:\n%s", m.View())
	}
	svc.logs = append(svc.logs, "third line")
	m, _ = m.Update(msgs.ServiceEventMsg{Update: service.StatusUpdate{Info: svc.Info(), State: svc.State()}})
	if !strings.Contains(m.View(), "third line") {
		t.Fatalf("a service event did not bring the new line:\n%s", m.View())
	}
}

// flatten runs cmd and every command it batches, and returns the messages.
func flatten(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		var out []tea.Msg
		for _, c := range msg {
			out = append(out, flatten(c)...)
		}
		return out
	case nil:
		return nil
	default:
		return []tea.Msg{msg}
	}
}

// p on a password login must not leave it on the clipboard: unlike a token it
// is still good tomorrow.
func TestCopyingAPasswordClearsTheClipboardAfterwards(t *testing.T) {
	var contents string
	var writes []string
	savedWrite, savedRead, savedAfter := components.WriteClipboard, components.ReadClipboard, components.ClipboardClearAfter
	components.WriteClipboard = func(s string) error { contents = s; writes = append(writes, s); return nil }
	components.ReadClipboard = func() (string, error) { return contents, nil }
	components.ClipboardClearAfter = time.Millisecond
	t.Cleanup(func() {
		components.WriteClipboard, components.ReadClipboard, components.ClipboardClearAfter = savedWrite, savedRead, savedAfter
	})

	svc := &passwordSvc{fakeSvc: &fakeSvc{typ: service.TypeRDS, cmd: "psql", state: service.RuntimeState{Status: service.StatusConnected, Token: "hunter2"}}}
	m := New(svc, nil, 120, 30)

	_, cmd := m.Update(testkeys.Text("p"))
	flatten(cmd)

	if len(writes) != 2 || writes[0] != "hunter2" || contents != "" {
		t.Fatalf("writes = %q, contents = %q: want the password copied and then cleared", writes, contents)
	}
}

// A token copied the same way stays: it dies by itself, and docs/security says
// p copies it on purpose.
func TestCopyingATokenLeavesTheClipboardAlone(t *testing.T) {
	var writes []string
	saved := components.WriteClipboard
	components.WriteClipboard = func(s string) error { writes = append(writes, s); return nil }
	t.Cleanup(func() { components.WriteClipboard = saved })

	svc := &tokenSvc{fakeSvc: &fakeSvc{typ: service.TypeRDS, cmd: "psql", state: service.RuntimeState{Status: service.StatusConnected, Token: "tok"}}}
	m := New(svc, nil, 120, 30)

	_, cmd := m.Update(testkeys.Text("p"))
	flatten(cmd)

	if len(writes) != 1 || writes[0] != "tok" {
		t.Fatalf("writes = %q, want the token once", writes)
	}
}

func TestPWithoutAPasswordYetSaysToConnect(t *testing.T) {
	svc := &passwordSvc{fakeSvc: &fakeSvc{typ: service.TypeRDS, cmd: "psql"}}
	m := New(svc, nil, 120, 30)

	_, cmd := m.Update(testkeys.Text("p"))

	if got := flashOf(cmd); !strings.Contains(got, "no password yet") {
		t.Fatalf("flash = %q", got)
	}
}

// swapClipboard swaps the system clipboard for a string the test reads.
func swapClipboard(t *testing.T) *string {
	t.Helper()
	copied := new(string)
	saved := components.WriteClipboard
	components.WriteClipboard = func(s string) error { *copied = s; return nil }
	t.Cleanup(func() { components.WriteClipboard = saved })
	return copied
}

// C copies the whole log, not the screen, without its colours, for every
// service: a VPN too, whose other keys end early.
func TestCCopiesTheWholeLog(t *testing.T) {
	for _, typ := range []string{service.TypeRDS, service.TypeTunnel, service.TypeVPN} {
		copied := swapClipboard(t)
		lines := append(logLines(60), "\x1b[31mERROR it broke\x1b[0m")
		m := New(&fakeSvc{typ: typ, cmd: "client", logs: lines}, nil, 120, 30)

		_, cmd := m.Update(testkeys.Text("C"))
		flash := flashOf(cmd)

		if !strings.HasPrefix(*copied, "log line 1\n") || !strings.HasSuffix(*copied, "\nERROR it broke") || strings.Contains(*copied, "\x1b") {
			t.Fatalf("%s: C should copy every line, without escape sequences:\n%q", typ, *copied)
		}
		if flash != "copied 61 lines" {
			t.Errorf("%s: flash %q, want it to count the lines", typ, flash)
		}
	}
}

func TestCOnAnEmptyLogCopiesNothing(t *testing.T) {
	copied := swapClipboard(t)
	m := New(&fakeSvc{cmd: "redis-cli"}, nil, 120, 30)

	_, cmd := m.Update(testkeys.Text("C"))

	if got := flashOf(cmd); got != "nothing to copy" || *copied != "" {
		t.Fatalf("flash %q, copied %q: want nothing copied, and said so", got, *copied)
	}
}

// A terminal tab on screen hides the log: C copies nothing it cannot see, and
// ctrl+l clears none of it.
func TestLogKeysLeaveATerminalTabAlone(t *testing.T) {
	copied := swapClipboard(t)
	tabs, _ := tabsWith(1)
	svc := &fakeSvc{typ: service.TypeRDS, cmd: "psql", logs: logLines(3)}
	m := New(svc, tabs, 120, 30)

	m, cmd := m.Update(testkeys.Text("C"))
	if got := flashOf(cmd); got != "" || *copied != "" {
		t.Fatalf("flash %q, copied %q: C should do nothing over a terminal", got, *copied)
	}
	_, cmd = m.Update(testkeys.Press("ctrl+l"))
	if got := flashOf(cmd); got != "" || svc.clears != 0 || len(svc.logs) != 3 {
		t.Fatalf("flash %q, %d clears: ctrl+l should do nothing over a terminal", got, svc.clears)
	}
}

// ctrl+l empties the service's log, not only the view of it, and the view
// at once; the next line shows alone.
func TestCtrlLClearsTheLog(t *testing.T) {
	for _, typ := range []string{service.TypeRDS, service.TypeTunnel, service.TypeVPN} {
		svc := &fakeSvc{typ: typ, cmd: "client", logs: logLines(40)}
		m := New(svc, nil, 120, 30)
		m, _ = m.Update(testkeys.Press("pgup")) // scrolled up: no longer following

		m, cmd := m.Update(testkeys.Press("ctrl+l"))

		if got := flashOf(cmd); got != "cleared 40 lines" {
			t.Errorf("%s: flash %q, want it to count the lines", typ, got)
		}
		if svc.clears != 1 || strings.Contains(m.View(), "log line") {
			t.Fatalf("%s: the log should be empty at once (%d clears):\n%s", typ, svc.clears, m.View())
		}
		svc.logs = append(svc.logs, logLines(30)...)
		m, _ = m.Update(msgs.TickMsg{})
		if view := m.View(); !strings.Contains(view, "log line 30") {
			t.Fatalf("%s: the log should follow the lines after a clear:\n%s", typ, view)
		}
	}
}

func TestCtrlLOnAnEmptyLogClearsNothing(t *testing.T) {
	svc := &fakeSvc{cmd: "redis-cli"}
	m := New(svc, nil, 120, 30)

	_, cmd := m.Update(testkeys.Press("ctrl+l"))

	if got := flashOf(cmd); got != "nothing to clear" || svc.clears != 0 {
		t.Fatalf("flash %q, %d clears: want nothing cleared, and said so", got, svc.clears)
	}
}

// unclearable is a service whose log cannot be emptied: only the methods of
// service.Service reach through it.
type unclearable struct{ service.Service }

// A service that cannot clear its log is not offered ctrl+l, and the key does
// nothing there.
func TestCtrlLNeedsALogClearer(t *testing.T) {
	inner := &fakeSvc{typ: service.TypeRDS, cmd: "psql", logs: logLines(3)}
	svc := unclearable{inner}
	m := New(svc, nil, 120, 30)

	m, cmd := m.Update(testkeys.Press("ctrl+l"))

	if got := flashOf(cmd); got != "" || inner.clears != 0 || !strings.Contains(m.View(), "log line 3") {
		t.Fatalf("flash %q, %d clears: ctrl+l should do nothing here", got, inner.clears)
	}
	if _, offered := shortcutKeys(svc, false)["ctrl+l"]; offered || strings.Contains(m.View(), "clear logs") {
		t.Fatal("ctrl+l is offered for a service that cannot clear its log")
	}
}
