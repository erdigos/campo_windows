package main

import (
	"strings"
	"testing"
)

const batchOrigin = "04 12 34 56"
const batchDest = "04 10 20 30"
const batchKey = "123456789ABC"

func TestBatchValidation(t *testing.T) {
	for _, r := range [][]MFLabRecord{
		nil, {{0, "A"}}, {{3, "A"}}, {{63, "A"}}, {{64, "A"}}, {{1, "A"}, {1, "B"}}, {{1, "1234567890"}},
	} {
		if _, err := mfBatchRecords(r, true); err == nil {
			t.Fatalf("invalid records accepted: %+v", r)
		}
	}
	records, err := mfBatchRecords([]MFLabRecord{{6, "XYZ"}, {1, "ABC"}}, true)
	if err != nil || records[0].Block != 1 || records[1].Block != 6 {
		t.Fatal(records, err)
	}
}
func batchReadSource(t *testing.T, e *Engine, s *Session) {
	t.Helper()
	if err := e.mfBatchStart("read", []MFLabRecord{{6, ""}, {1, ""}}, batchKey, "a", true); err != nil {
		t.Fatal(err)
	}
	mfFixtureID(e, s, batchOrigin)
	a, _ := mfLabEncode("A1")
	b, _ := mfLabEncode("B6")
	mfFixtureBlock(e, s, 1, a)
	mfFixtureID(e, s, batchOrigin)
	mfFixtureBlock(e, s, 6, b)
	mfFixtureID(e, s, batchOrigin)
	d := e.state.Lab.Batch
	if e.state.Lab.Status != "source" || !d.HasSource || d.Checked != 2 || d.Source[1].Note != "B6" {
		t.Fatal(e.state.Lab, d)
	}
}
func batchPreflight(t *testing.T, e *Engine, s *Session) {
	t.Helper()
	if err := e.mfBatchStart("copy", nil, batchKey, "a", true); err != nil {
		t.Fatal(err)
	}
	mfFixtureID(e, s, batchDest)
	mfFixtureBlock(e, s, 1, [16]byte{})
	mfFixtureID(e, s, batchDest)
	mfFixtureBlock(e, s, 6, [16]byte{})
	mfFixtureID(e, s, batchDest)
	if s.lab.phase != "batch-before-id" || e.state.Lab.Batch.Checked != 2 {
		t.Fatal(s.lab.phase, e.state.Lab.Batch)
	}
}
func batchVerifyBlock(t *testing.T, e *Engine, s *Session, block int, note string) {
	t.Helper()
	mfFixtureID(e, s, batchDest)
	mfFixtureBlock(e, s, block, [16]byte{})
	mfFixtureID(e, s, batchDest)
	if s.lab.phase != "batch-write" {
		t.Fatal(s.lab.phase)
	}
	e.appendLine(s, "[+] Write ( ok )")
	e.appendLine(s, "@@CAMPO_READY@@")
	mfFixtureID(e, s, batchDest)
	a, _ := mfLabEncode(note)
	mfFixtureBlock(e, s, block, a)
	mfFixtureID(e, s, batchDest)
}
func TestBatchCopy(t *testing.T) {
	e, s, p := t55TestSetup(t)
	batchReadSource(t, e, s)
	if err := e.mfBatchStart("copy", nil, batchKey, "a", true); err != nil {
		t.Fatal(err)
	}
	mfFixtureID(e, s, batchOrigin)
	if e.state.Lab.Status != "error" || strings.Contains(p.String(), "wrbl") {
		t.Fatal("same UID copied")
	}
	if err := e.mfBatchStart("copy", nil, batchKey, "a", true); err != nil {
		t.Fatal(err)
	}
	mfFixtureID(e, s, batchDest)
	mfFixtureBlock(e, s, 1, [16]byte{})
	mfFixtureID(e, s, batchDest)
	mfFixtureBlock(e, s, 6, [16]byte{0xAB})
	if e.state.Lab.Status != "error" || strings.Contains(p.String(), "wrbl") {
		t.Fatal("preflight failed to stop")
	}
	batchPreflight(t, e, s)
	if strings.Contains(p.String(), "wrbl") {
		t.Fatal("wrote before preflight")
	}
	batchVerifyBlock(t, e, s, 1, "A1")
	batchVerifyBlock(t, e, s, 6, "B6")
	d := e.state.Lab.Batch
	if e.state.Lab.Status != "success" || d.Verified != 2 || d.Written[0] != 1 || d.Written[1] != 6 || e.state.Busy || s.lab.key != "" {
		t.Fatal(e.state.Lab, d)
	}
	if strings.Contains(e.state.Output, batchKey) {
		t.Fatal("key leaked")
	}
}
func TestBatchNoRawAndPartial(t *testing.T) {
	e, s, p := t55TestSetup(t)
	if err := e.mfBatchStart("read", []MFLabRecord{{1, ""}, {6, ""}}, batchKey, "b", true); err != nil {
		t.Fatal(err)
	}
	mfFixtureID(e, s, batchOrigin)
	a, _ := mfLabEncode("A1")
	mfFixtureBlock(e, s, 1, a)
	mfFixtureID(e, s, batchOrigin)
	mfFixtureBlock(e, s, 6, [16]byte{0x01})
	if e.state.Lab.Batch.HasSource || e.state.Lab.Status != "error" || strings.Contains(p.String(), "wrbl") {
		t.Fatal("unvalidated raw source accepted")
	}
	batchReadSource(t, e, s)
	batchPreflight(t, e, s)
	batchVerifyBlock(t, e, s, 1, "A1")
	mfFixtureID(e, s, "04 AA BB CC")
	if e.state.Lab.Status != "error" || e.state.Lab.Batch.Verified != 1 || !strings.Contains(e.state.Lab.Message, "parcial") {
		t.Fatal(e.state.Lab, e.state.Lab.Batch)
	}
}
func TestBatchCreate(t *testing.T) {
	e, s, _ := t55TestSetup(t)
	if err := e.mfBatchStart("write", []MFLabRecord{{5, "Demo"}}, batchKey, "a", true); err != nil {
		t.Fatal(err)
	}
	mfFixtureID(e, s, batchDest)
	mfFixtureBlock(e, s, 5, [16]byte{})
	mfFixtureID(e, s, batchDest)
	batchVerifyBlock(t, e, s, 5, "Demo")
	if e.state.Lab.Status != "success" || e.state.Lab.Batch.Verified != 1 || e.state.Lab.Batch.HasSource {
		t.Fatal(e.state.Lab, e.state.Lab.Batch)
	}
}
