package main

import (
	"fmt"
	"strings"
	"testing"
)

func mfFixtureID(e *Engine, s *Session, id string) {
	e.appendLine(s, "[+] UID: "+id)
	e.appendLine(s, "[+] SAK: 08 [2]")
	e.appendLine(s, "@@CAMPO_READY@@")
}
func mfFixtureBlock(e *Engine, s *Session, b int, a [16]byte) {
	parts := []string{}
	for _, v := range a {
		parts = append(parts, fmt.Sprintf("%02X", v))
	}
	e.appendLine(s, fmt.Sprintf("[=] %3d | %s | example", b, strings.Join(parts, " ")))
	e.appendLine(s, "@@CAMPO_READY@@")
}
func TestMFLabRecord(t *testing.T) {
	a, err := mfLabEncode("prueba")
	r, ok := mfLabDecode(a)
	if err != nil || !ok || r != "prueba" {
		t.Fatal("note round trip")
	}
	a[7] ^= 1
	if _, ok := mfLabDecode(a); ok {
		t.Fatal("corrupt accepted")
	}
	if _, err := mfLabEncode("1234567890"); err == nil {
		t.Fatal("too long")
	}
	for _, b := range []int{-1, 0, 3, 7, 63, 64} {
		if mfUserBlock(b) {
			t.Fatal("invalid block accepted", b)
		}
	}
}
func TestMFLabDetect(t *testing.T) {
	e, s, _ := t55TestSetup(t)
	if err := e.mfLabStart("detect", 0, "", "", "", false); err != nil {
		t.Fatal(err)
	}
	e.appendLine(s, "[+] Magic capabilities... \x1b[32mGen 2 / CUID\x1b[0m")
	mfFixtureID(e, s, "38 4C 9F F1")
	if e.state.Lab.Generation != "Gen2 / CUID" || e.state.Lab.Status != "finished" {
		t.Fatal(e.state.Lab)
	}
}
func TestMFLabCopy(t *testing.T) {
	e, s, p := t55TestSetup(t)
	key := "AABBCCDDEEFF"
	if e.mfLabStart("write", 0, key, "a", "prueba", true) == nil || e.mfLabStart("write", 3, key, "a", "prueba", true) == nil {
		t.Fatal("protected block")
	}
	if e.mfLabStart("write", 1, "injection", "a", "prueba", true) == nil {
		t.Fatal("invalid key")
	}
	if err := e.mfLabStart("read", 1, key, "a", "", true); err != nil {
		t.Fatal(err)
	}
	mfFixtureID(e, s, "04 10 20 30")
	a, _ := mfLabEncode("prueba")
	mfFixtureBlock(e, s, 1, a)
	mfFixtureID(e, s, "04 10 20 30")
	if !e.state.Lab.HasSource || e.state.Lab.Source != "prueba" {
		t.Fatal(e.state.Lab)
	}
	if err := e.mfLabStart("copy", 2, key, "a", "", true); err != nil {
		t.Fatal(err)
	}
	mfFixtureID(e, s, "04 10 20 30")
	if e.state.Lab.Status != "error" || strings.Contains(p.String(), "hf mf wrbl") {
		t.Fatal("same UID copied")
	}
	if err := e.mfLabStart("copy", 2, key, "a", "", true); err != nil {
		t.Fatal(err)
	}
	mfFixtureID(e, s, "04 11 22 33")
	mfFixtureBlock(e, s, 2, [16]byte{0xDE, 0xAD})
	if e.state.Lab.Status != "error" || strings.Contains(p.String(), "hf mf wrbl") {
		t.Fatal("unknown data overwritten")
	}
	if err := e.mfLabStart("copy", 2, key, "a", "", true); err != nil {
		t.Fatal(err)
	}
	mfFixtureID(e, s, "04 11 22 33")
	mfFixtureBlock(e, s, 2, [16]byte{})
	mfFixtureID(e, s, "04 11 22 33")
	mfFixtureBlock(e, s, 2, [16]byte{})
	mfFixtureID(e, s, "04 11 22 33")
	if !strings.Contains(p.String(), "hf mf wrbl --blk 2") || s.lab.phase != "write" {
		t.Fatal("write not started", s.lab.phase, p.String())
	}
	e.appendLine(s, "[+] Write ( ok )")
	e.appendLine(s, "@@CAMPO_READY@@")
	mfFixtureID(e, s, "04 11 22 33")
	mfFixtureBlock(e, s, 2, a)
	mfFixtureID(e, s, "04 11 22 33")
	if e.state.Lab.Status != "success" || e.state.Busy || s.lab.key != "" {
		t.Fatal(e.state.Lab)
	}
	if strings.Contains(e.state.Output, key) {
		t.Fatal("key in output")
	}
}
func TestMFLabNoRawCopy(t *testing.T) {
	e, s, p := t55TestSetup(t)
	if err := e.mfLabStart("read", 2, "112233445566", "b", "", true); err != nil {
		t.Fatal(err)
	}
	mfFixtureID(e, s, "04 11 22 33")
	mfFixtureBlock(e, s, 2, [16]byte{1, 2, 3, 4, 5})
	if e.state.Lab.HasSource || e.state.Lab.Status != "error" || strings.Contains(p.String(), "wrbl") {
		t.Fatal(e.state.Lab)
	}
}
