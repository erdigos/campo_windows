package main

// Multi-block copy of structured Campo test notes only. A complete preflight
// precedes any writes. Every write is independently verified on the same UID.
import (
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

type MFLabRecord struct {
	Block int    `json:"block"`
	Note  string `json:"note"`
}
type MFLabBatchState struct {
	Operation   string        `json:"operation"`
	Total       int           `json:"total"`
	Checked     int           `json:"checked"`
	Verified    int           `json:"verified"`
	ActiveBlock int           `json:"activeBlock"`
	Records     []MFLabRecord `json:"records"`
	HasSource   bool          `json:"hasSource"`
	Source      []MFLabRecord `json:"source"`
	Written     []int         `json:"written"`
}
type mfBatchSession struct {
	op, id, sourceID string
	records, source  []MFLabRecord
	index            int
}

func mfBatchRecords(in []MFLabRecord, writing bool) ([]MFLabRecord, error) {
	if len(in) < 1 || len(in) > 47 {
		return nil, fmt.Errorf("Selecciona de 1 a 47 bloques de datos")
	}
	records := append([]MFLabRecord(nil), in...)
	sort.Slice(records, func(i, j int) bool { return records[i].Block < records[j].Block })
	for i := range records {
		if !mfUserBlock(records[i].Block) || (i > 0 && records[i-1].Block == records[i].Block) {
			return nil, fmt.Errorf("Bloque reservado o duplicado")
		}
		if writing {
			if _, err := mfLabEncode(records[i].Note); err != nil {
				return nil, fmt.Errorf("Bloque %d: %w", records[i].Block, err)
			}
		} else {
			records[i].Note = ""
		}
	}
	return records, nil
}
func (e *Engine) mfBatchStart(op string, in []MFLabRecord, key, kt string, confirmed bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := e.proc
	if s == nil || s.input == nil || e.state.Status != "ready" {
		return fmt.Errorf("Conecta primero el equipo")
	}
	if e.state.Busy {
		return fmt.Errorf("Hay un comando en ejecución")
	}
	if !confirmed || !mfKnownKey.MatchString(key) || (kt != "a" && kt != "b") {
		return fmt.Errorf("Confirma el uso de laboratorio e introduce una clave A/B conocida")
	}
	var records, source []MFLabRecord
	var id string
	if op == "copy" {
		if s.lab.batch == nil || s.lab.batch.sourceID == "" || len(s.lab.batch.source) == 0 {
			return fmt.Errorf("Lee primero un conjunto Campo del origen")
		}
		id = s.lab.batch.sourceID
		source = append([]MFLabRecord(nil), s.lab.batch.source...)
		records = append([]MFLabRecord(nil), source...)
		for _, r := range records {
			if _, err := mfLabEncode(r.Note); err != nil {
				return err
			}
		}
	} else {
		if op != "read" && op != "write" {
			return fmt.Errorf("Operación de conjunto inválida")
		}
		var err error
		records, err = mfBatchRecords(in, op == "write")
		if err != nil {
			return err
		}
	}
	s.lab = mfLabSession{key: strings.ToUpper(key), keyType: kt, batch: &mfBatchSession{op: op, records: records, source: source, sourceID: id}}
	e.state.Lab = MFLabState{Status: "running", Message: "Identificando tarjeta…", Batch: &MFLabBatchState{Operation: op, Total: len(records), ActiveBlock: records[0].Block, HasSource: id != "", Source: append([]MFLabRecord(nil), source...)}}
	e.state.Busy = true
	return e.mfLabSend(s, "batch-id", "hf 14a reader --skip")
}
func (e *Engine) mfBatchError(s *Session, msg string) {
	d := e.state.Lab.Batch
	if d != nil && d.Operation != "read" {
		if d.Verified > 0 || s.lab.phase == "batch-write" || strings.HasPrefix(s.lab.phase, "batch-verify") {
			msg += fmt.Sprintf(" %d/%d bloques verificados; puede haber escritura parcial. Lee el destino antes de reintentar.", d.Verified, d.Total)
		} else {
			msg += " No se ha iniciado ninguna escritura."
		}
	}
	e.mfLabDone(s, "error", msg)
}
func (e *Engine) mfBatchRead(s *Session, phase string) {
	b := s.lab.batch
	s.lab.block = b.records[b.index].Block
	e.state.Lab.Batch.ActiveBlock = s.lab.block
	_ = e.mfLabRead(s, phase)
}
func (e *Engine) mfBatchFinish(s *Session) {
	n := &s.lab
	b := n.batch
	d := e.state.Lab.Batch
	if n.cancel {
		e.mfBatchError(s, "Operación interrumpida.")
		return
	}
	same := func() bool { return mfLabID(n.buffer) == b.id }
	fail := func(msg string) { e.mfBatchError(s, msg) }
	switch n.phase {
	case "batch-id":
		b.id = mfLabID(n.buffer)
		if b.id == "" {
			fail("No se identificó una única Classic 1K probable.")
			return
		}
		if b.op == "copy" && b.id == b.sourceID {
			fail("Coloca una tarjeta distinta del origen.")
			return
		}
		e.state.Lab.Chip = "MIFARE Classic 1K (SAK 08)"
		e.state.Lab.Message = "Inspeccionando todos los bloques seleccionados…"
		e.mfBatchRead(s, "batch-preflight")
	case "batch-preflight":
		a, ok := mfLabData(n.buffer, n.block)
		note, valid := mfLabDecode(a)
		if !ok {
			fail(fmt.Sprintf("No se pudo leer el bloque %d con la clave indicada.", n.block))
			return
		}
		if b.op == "read" {
			if !valid {
				fail(fmt.Sprintf("El bloque %d no contiene una nota Campo válida.", n.block))
				return
			}
			b.records[b.index].Note = note
		} else if a != ([16]byte{}) && !valid {
			fail(fmt.Sprintf("El bloque %d contiene otros datos.", n.block))
			return
		}
		_ = e.mfLabSend(s, "batch-preflight-id", "hf 14a reader --skip")
	case "batch-preflight-id":
		if !same() {
			fail("Cambió la tarjeta durante la inspección.")
			return
		}
		d.Checked++
		b.index++
		if b.index < len(b.records) {
			e.mfBatchRead(s, "batch-preflight")
			return
		}
		if b.op == "read" {
			b.sourceID = b.id
			b.source = append([]MFLabRecord(nil), b.records...)
			d.HasSource = true
			d.Source = append([]MFLabRecord(nil), b.source...)
			d.Records = append([]MFLabRecord(nil), b.records...)
			e.mfLabDone(s, "source", fmt.Sprintf("%d notas Campo leídas. Puedes cambiar de tarjeta y copiar el conjunto.", len(b.records)))
			return
		}
		b.index = 0
		e.state.Lab.Message = "Inspección completa. Escribiendo y verificando uno a uno…"
		_ = e.mfLabSend(s, "batch-before-id", "hf 14a reader --skip")
	case "batch-before-id":
		if !same() {
			fail("Cambió la tarjeta antes de escribir.")
			return
		}
		e.mfBatchRead(s, "batch-before-read")
	case "batch-before-read":
		a, ok := mfLabData(n.buffer, n.block)
		_, valid := mfLabDecode(a)
		if !ok || (a != ([16]byte{}) && !valid) {
			fail("Cambió el contenido del bloque o falló la lectura.")
			return
		}
		_ = e.mfLabSend(s, "batch-write-id", "hf 14a reader --skip")
	case "batch-write-id":
		if !same() {
			fail("Cambió la tarjeta antes de escribir.")
			return
		}
		a, err := mfLabEncode(b.records[b.index].Note)
		if err != nil {
			fail("Nota no válida.")
			return
		}
		_ = e.mfLabSend(s, "batch-write", fmt.Sprintf("hf mf wrbl --blk %d -%s -k %s -d %s", n.block, n.keyType, n.key, strings.ToUpper(hex.EncodeToString(a[:]))))
	case "batch-write":
		if !strings.Contains(strings.ToLower(ansiRE.ReplaceAllString(n.buffer, "")), "write ( ok )") {
			fail("Escritura no confirmada.")
			return
		}
		_ = e.mfLabSend(s, "batch-verify-id", "hf 14a reader --skip")
	case "batch-verify-id":
		if !same() {
			fail("No se pudo verificar el mismo destino.")
			return
		}
		e.mfBatchRead(s, "batch-verify-read")
	case "batch-verify-read":
		a, ok := mfLabData(n.buffer, n.block)
		want, err := mfLabEncode(b.records[b.index].Note)
		if !ok || err != nil || a != want {
			fail("La verificación del bloque no coincide.")
			return
		}
		_ = e.mfLabSend(s, "batch-verify-end", "hf 14a reader --skip")
	case "batch-verify-end":
		if !same() {
			fail("Cambió el destino durante la verificación.")
			return
		}
		d.Verified++
		d.Written = append(d.Written, n.block)
		b.index++
		if b.index < len(b.records) {
			_ = e.mfLabSend(s, "batch-before-id", "hf 14a reader --skip")
			return
		}
		d.Records = append([]MFLabRecord(nil), b.records...)
		e.mfLabDone(s, "success", fmt.Sprintf("%d/%d bloques de notas escritos y verificados. UID, claves y trailers intactos.", d.Verified, d.Total))
	}
}
