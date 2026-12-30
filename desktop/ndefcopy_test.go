package main

import (
	"os"
	"strings"
	"testing"
)

func TestNDEFSemantics(t *testing.T) {
	for _, r := range []NDEFRecord{{Kind: "text", Lang: "es", Value: "Hola, pequeño NFC"}, {Kind: "url", Value: "https://www.example.org/nota"}} {
		data, err := encodePublicNDEF(r)
		got, ok := parsePublicNDEF(data)
		if err != nil || !ok || got != r {
			t.Fatalf("%v %v %v", r, got, err)
		}
	}
	for _, r := range []NDEFRecord{{Kind: "url", Value: "tel:1234"}, {Kind: "url", Value: "https://example.org/?token=1234"}, {Kind: "url", Value: "https://user@example.org/"}, {Kind: "url", Value: "https://example.org/#1234"}, {Kind: "text", Lang: "es", Value: strings.Repeat("x", 97)}} {
		if _, err := encodePublicNDEF(r); err == nil {
			t.Fatalf("invalid record accepted %v", r)
		}
	}
	if _, ok := parsePublicNDEF([]byte{3, 5, 0xd4, 1, 1, 'X', 1, 0xfe}); ok {
		t.Fatal("proprietary record accepted")
	}
	if _, ok := parsePublicNDEF([]byte{3, 0, 0xfe}); ok {
		t.Fatal("blank as source")
	}
	if m, ok := ndefTLV([]byte{3, 0, 0xfe}); !ok || len(m) != 0 {
		t.Fatal("blank ignored")
	}
	if _, ok := ndefTLV([]byte{0xfd, 1, 0x33, 0xfe}); ok {
		t.Fatal("proprietary TLV")
	}
	if _, ok := ndefTLV([]byte{3, 0, 0xfe, 3}); ok {
		t.Fatal("unexpected data after end")
	}
}
func ndefTestFeed(e *Engine, s *Session, uid string) {
	e.appendLine(s, "[+] UID: "+uid)
	e.appendLine(s, "[+] SAK: 00 [2]")
	e.appendLine(s, "@@CAMPO_READY@@")
}
func ndefTestRaw(t *testing.T, e *Engine, s *Session, raw []byte, cc string) {
	t.Helper()
	if err := os.WriteFile(s.ndef.file+".bin", raw, 0600); err != nil {
		t.Fatal(err)
	}
	e.appendLine(s, "[+] Capability Container: "+cc)
	e.appendLine(s, "@@CAMPO_READY@@")
}
func TestNDEFWorkflow(t *testing.T) {
	e, s, p := t55TestSetup(t)
	r := NDEFRecord{Kind: "text", Value: "Mi nota de prueba", Lang: "es"}
	raw, _ := encodePublicNDEF(r)
	if err := e.ndefStart("source", false); err == nil {
		t.Fatal("missing confirmation")
	}
	if err := e.ndefStart("source", true); err != nil {
		t.Fatal(err)
	}
	ndefTestFeed(e, s, "04 10 20 30 40 50 60")
	ndefTestRaw(t, e, s, raw, "E1101200")
	ndefTestFeed(e, s, "04 10 20 30 40 50 60")
	if !e.state.NDEF.HasSource || e.state.NDEF.Record != r || e.state.Busy {
		t.Fatal(e.state.NDEF)
	}
	if err := e.ndefStart("copy", true); err != nil {
		t.Fatal(err)
	}
	ndefTestFeed(e, s, "04 10 20 30 40 50 60")
	if e.state.NDEF.Status != "error" || strings.Contains(p.String(), "ndefwrite") {
		t.Fatal("same UID copied")
	}
	if err := e.ndefStart("copy", true); err != nil {
		t.Fatal(err)
	}
	ndefTestFeed(e, s, "04 11 22 33 44 55 66")
	ndefTestRaw(t, e, s, raw, "E1101200")
	if e.state.NDEF.Status != "error" || strings.Contains(p.String(), "ndefwrite") {
		t.Fatal("nonempty dest copied")
	}
	if err := e.ndefStart("copy", true); err != nil {
		t.Fatal(err)
	}
	ndefTestFeed(e, s, "04 11 22 33 44 55 66")
	ndefTestRaw(t, e, s, []byte{3, 0, 0xfe}, "E110120F")
	if e.state.NDEF.Status != "error" || strings.Contains(p.String(), "ndefwrite") {
		t.Fatal("protected dest copied")
	}
	if err := e.ndefStart("copy", true); err != nil {
		t.Fatal(err)
	}
	ndefTestFeed(e, s, "04 11 22 33 44 55 66")
	ndefTestRaw(t, e, s, []byte{3, 0, 0xfe}, "E1101200")
	ndefTestFeed(e, s, "04 11 22 33 44 55 66")
	if !strings.Contains(p.String(), "hf mfu ndefwrite -d ") || s.ndef.phase != "copy-write" {
		t.Fatal(p.String())
	}
	e.appendLine(s, "[+] Write ( \x1b[32mok\x1b[0m )")
	e.appendLine(s, "@@CAMPO_READY@@")
	ndefTestFeed(e, s, "04 11 22 33 44 55 66")
	ndefTestRaw(t, e, s, raw, "E1101200")
	ndefTestFeed(e, s, "04 11 22 33 44 55 66")
	if e.state.NDEF.Status != "success" || e.state.Busy || s.ndef.dir != "" {
		t.Fatal(e.state.NDEF)
	}
}
func TestNDEFUIDSwap(t *testing.T) {
	e, s, p := t55TestSetup(t)
	r := NDEFRecord{Kind: "url", Value: "https://example.org/"}
	raw, _ := encodePublicNDEF(r)
	if err := e.ndefStart("source", true); err != nil {
		t.Fatal(err)
	}
	ndefTestFeed(e, s, "04 10 20 30 40 50 60")
	ndefTestRaw(t, e, s, raw, "E1101200")
	ndefTestFeed(e, s, "04 10 20 30 40 50 60")
	if err := e.ndefStart("copy", true); err != nil {
		t.Fatal(err)
	}
	ndefTestFeed(e, s, "04 11 22 33 44 55 66")
	ndefTestRaw(t, e, s, []byte{3, 0, 0xfe}, "E1101200")
	ndefTestFeed(e, s, "04 01 02 03 04 05 06")
	if e.state.NDEF.Status != "error" || strings.Contains(p.String(), "ndefwrite") {
		t.Fatal("swapped dest")
	}
}
