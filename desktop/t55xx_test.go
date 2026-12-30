package main

import (
	"fmt"
	"strings"
	"testing"
)

func t55TestSetup(t *testing.T) (*Engine, *Session, *testPipe) {
	e := newEngine(t.TempDir())
	p := &testPipe{}
	s := &Session{input: p}
	e.proc = s
	e.state.Status = "ready"
	return e, s, p
}
func t55Feed(e *Engine, s *Session, lines ...string) {
	for _, l := range lines {
		e.appendLine(s, l)
	}
	e.appendLine(s, "@@CAMPO_READY@@")
}
func t55DetectFixture(e *Engine, s *Session, chip, config string) {
	t55Feed(e, s, "[=] Chip type......... "+chip, "[=] Modulation........ \x1b[32mASK\x1b[0m", "[=] Bit rate.......... 5 - RF/64", "[=] Block0............ "+config+" (auto detect)", "[=] Password set...... No")
}
func TestT55Detect(t *testing.T) {
	e, s, p := t55TestSetup(t)
	if err := e.t55Start("detect", 0); err != nil {
		t.Fatal(err)
	}
	t55DetectFixture(e, s, "T55x7", "00083040")
	if !e.state.Busy || s.t55Phase != "info" || !strings.HasSuffix(p.String(), "lf t55xx info -c 00083040\n") {
		t.Fatal(p.String(), s.t55Phase)
	}
	t55Feed(e, s, "[=] Password mode             : No", "[=] Max block                 : 2")
	d := e.state.T55
	if d.Status != "finished" || d.Config != "00083040" || d.Modulation != "ASK" || d.MaxBlock != "2" || e.state.Busy {
		t.Fatalf("%+v", d)
	}
	// Another scan clears the previous snapshot immediately.
	if err := e.t55Start("detect", 0); err != nil {
		t.Fatal(err)
	}
	if e.state.T55.Config != "" {
		t.Fatal("old data survived new detection")
	}
	t55Feed(e, s, "[!] Could not detect modulation automatically.")
	if e.state.T55.Status != "unconfirmed" || e.state.T55.Config != "" || e.state.Busy {
		t.Fatal(e.state.T55)
	}
}
func TestT55SingleRead(t *testing.T) {
	e, s, p := t55TestSetup(t)
	if err := e.t55Start("read", 3); err != nil {
		t.Fatal(err)
	}
	t55DetectFixture(e, s, "Q5/T5555", "6001805A")
	if !strings.HasSuffix(p.String(), "lf t55xx info -c 6001805A --q5\n") {
		t.Fatal(p.String())
	}
	t55Feed(e, s, "[=] Password mode             : No", "[=] Max block                 : 3")
	if !strings.HasSuffix(p.String(), "lf t55xx read -b 3\n") {
		t.Fatal(p.String())
	}
	t55Feed(e, s, fmt.Sprintf("[+] 03 | 11223344 | %032b | .\"3D", uint32(0x11223344)))
	if e.state.T55.Data != "11223344" || e.state.T55.Status != "finished" || e.state.Busy {
		t.Fatal(e.state.T55)
	}
	if err := e.t55Reset(); err != nil || e.state.T55.Data != "" {
		t.Fatal("reset failed", err)
	}
}
func TestT55ProtectedAndInvalid(t *testing.T) {
	e, s, p := t55TestSetup(t)
	if e.t55Start("read", 7) == nil || e.t55Start("write", 1) == nil {
		t.Fatal("unsafe request accepted")
	}
	if err := e.t55Start("read", 2); err != nil {
		t.Fatal(err)
	}
	t55DetectFixture(e, s, "T55x7", "00083050")
	t55Feed(e, s, "[=] Password mode             : Yes", "[=] Max block                 : 2")
	if e.state.T55.Status != "unconfirmed" || strings.Contains(p.String(), "lf t55xx read") || e.state.Busy {
		t.Fatal(p.String(), e.state.T55)
	}
	if err := e.t55Start("read", 1); err != nil {
		t.Fatal(err)
	}
	t55Feed(e, s, "[=] Chip type......... T55x7", "[=] Modulation........ PSK2 or PSK3 ( ambiguous )", "[=] Block0............ ambiguous, one of:")
	if e.state.T55.Status != "unconfirmed" {
		t.Fatal(e.state.T55)
	}
	if t55ReadValue("[+] 01 | 11223344 | 00000000000000000000000000000000 | test", 1) != "" {
		t.Fatal("bad hex/bits pair accepted")
	}
}
