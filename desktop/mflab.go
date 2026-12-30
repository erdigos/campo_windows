package main

// Laboratory records are deliberately separate from arbitrary card dumps. The
// radio workflow accepts only a user-created, structured Campo note, or a zero
// user block. It never writes manufacturer data, trailers, value blocks or keys.
import (
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type MFLabState struct {
	Status      string           `json:"status"`
	Phase       string           `json:"phase"`
	Message     string           `json:"message"`
	Chip        string           `json:"chip"`
	Generation  string           `json:"generation"`
	Block       int              `json:"block"`
	Note        string           `json:"note"`
	HasSource   bool             `json:"hasSource"`
	Source      string           `json:"source"`
	SourceBlock int              `json:"sourceBlock"`
	Batch       *MFLabBatchState `json:"batch,omitempty"`
}
type mfLabSession struct {
	phase, buffer, key, keyType, op, id, sourceID, sourceNote, wanted string
	block, sourceBlock                                                int
	cancel                                                            bool
	batch                                                             *mfBatchSession
}

var mfKnownKey = regexp.MustCompile(`^[0-9a-fA-F]{12}$`)
var mfLabRow = regexp.MustCompile(`^\s*(\d{1,2})\s*\|\s*((?:[0-9a-fA-F]{2}\s*){16})\|`)

func mfUserBlock(b int) bool { return b > 0 && b < 64 && b%4 != 3 }
func mfLabEncode(note string) ([16]byte, error) {
	var a [16]byte
	if len(note) == 0 || len(note) > 9 || !utf8.ValidString(note) || strings.TrimSpace(note) == "" {
		return a, fmt.Errorf("La nota debe contener entre 1 y 9 bytes UTF-8")
	}
	for _, c := range note {
		if unicode.IsControl(c) {
			return a, fmt.Errorf("La nota debe ser texto imprimible")
		}
	}
	copy(a[:4], "CLAB")
	a[4] = byte(len(note))
	copy(a[5:14], note)
	c := crc32.ChecksumIEEE(a[:14])
	a[14] = byte(c >> 8)
	a[15] = byte(c)
	return a, nil
}
func mfLabDecode(a [16]byte) (string, bool) {
	if string(a[:4]) != "CLAB" || a[4] < 1 || a[4] > 9 {
		return "", false
	}
	note := string(a[5 : 5+int(a[4])])
	b, err := mfLabEncode(note)
	return note, err == nil && a == b
}
func mfLabData(raw string, b int) ([16]byte, bool) {
	var a [16]byte
	for _, l := range strings.Split(ansiRE.ReplaceAllString(raw, ""), "\n") {
		l = t55Prefix.ReplaceAllString(l, "")
		m := mfLabRow.FindStringSubmatch(l)
		if len(m) != 3 {
			continue
		}
		i, _ := strconv.Atoi(m[1])
		v, err := hex.DecodeString(strings.Join(strings.Fields(m[2]), ""))
		if i == b && err == nil && len(v) == 16 {
			copy(a[:], v)
			return a, true
		}
	}
	return a, false
}
func mfLabID(raw string) string {
	raw = ansiRE.ReplaceAllString(raw, "")
	ids := uidRE.FindAllStringSubmatch(raw, -1)
	if len(ids) != 1 {
		return ""
	}
	id, sak := cardIdentity(raw)
	if sak != "08" || (len(id) != 8 && len(id) != 14) {
		return ""
	}
	return id
}
func mfLabGen(raw string) string {
	raw = ansiRE.ReplaceAllString(raw, "")
	if strings.Contains(raw, "Magic capabilities... Gen 1a") {
		return "Gen1a"
	}
	if strings.Contains(raw, "Magic capabilities... Gen 2 / CUID") {
		return "Gen2 / CUID"
	}
	if strings.Contains(raw, "Magic capabilities... Gen 1b") {
		return "Gen1b"
	}
	if strings.Contains(raw, "Magic capabilities...") {
		return "Otras capacidades detectadas"
	}
	return "No confirmada"
}
func (e *Engine) mfLabReset() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state.Busy {
		return fmt.Errorf("Hay un comando en ejecución")
	}
	if e.proc != nil {
		e.proc.lab = mfLabSession{}
	}
	e.state.Lab = MFLabState{}
	e.state.Revision++
	return nil
}
func (e *Engine) mfLabStart(op string, block int, key, keyType, note string, confirmed bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := e.proc
	if s == nil || s.input == nil || e.state.Status != "ready" {
		return fmt.Errorf("Conecta primero el equipo")
	}
	if e.state.Busy {
		return fmt.Errorf("Hay un comando en ejecución")
	}
	if op != "detect" && op != "read" && op != "write" && op != "copy" {
		return fmt.Errorf("Operación de laboratorio no válida")
	}
	if op != "detect" {
		if !confirmed || !mfUserBlock(block) || !mfKnownKey.MatchString(key) || (keyType != "a" && keyType != "b") {
			return fmt.Errorf("Confirma el uso de laboratorio, selecciona un bloque de datos e introduce una clave A/B conocida de 12 hex")
		}
		if op == "write" {
			if _, err := mfLabEncode(note); err != nil {
				return err
			}
		}
		if op == "copy" {
			if s.lab.sourceID == "" || s.lab.sourceNote == "" {
				return fmt.Errorf("Lee primero una nota de laboratorio en el origen")
			}
			note = s.lab.sourceNote
		}
	}
	sourceID, sourceNote, sourceBlock := s.lab.sourceID, s.lab.sourceNote, s.lab.sourceBlock
	if op == "read" || op == "write" {
		sourceID, sourceNote, sourceBlock = "", "", 0
	}
	s.lab = mfLabSession{op: op, key: strings.ToUpper(key), keyType: keyType, block: block, wanted: note, sourceID: sourceID, sourceNote: sourceNote, sourceBlock: sourceBlock}
	e.state.Lab = MFLabState{Status: "running", Block: block, Message: "Identificando una única tarjeta…", HasSource: sourceID != "", Source: sourceNote, SourceBlock: sourceBlock}
	e.state.Busy = true
	e.state.Revision++
	if op == "detect" {
		return e.mfLabSend(s, "detect", "hf 14a info")
	}
	return e.mfLabSend(s, "id", "hf 14a reader --skip")
}
func (e *Engine) mfLabSend(s *Session, phase, cmd string) error {
	s.lab.phase = phase
	s.lab.buffer = ""
	e.state.Lab.Phase = phase
	e.state.Command = "MIFARE laboratorio: " + phase
	e.state.Result = ""
	e.state.Revision++
	if _, err := io.WriteString(s.input, cmd+"\n"); err != nil {
		e.mfLabDone(s, "error", "No se pudo enviar el comando")
		return err
	}
	return nil
}
func (e *Engine) mfLabRead(s *Session, phase string) error {
	n := &s.lab
	return e.mfLabSend(s, phase, fmt.Sprintf("hf mf rdbl --blk %d -%s -k %s", n.block, n.keyType, n.key))
}
func (e *Engine) mfLabDone(s *Session, status, message string) {
	s.lab.phase = ""
	s.lab.buffer = ""
	s.lab.key = ""
	s.lab.wanted = ""
	e.state.Lab.Status = status
	e.state.Lab.Message = message
	e.state.Lab.Phase = ""
	e.state.Busy = false
	e.state.Revision++
	e.state.Output = trim(e.state.Output+"\n[Campo MIFARE laboratorio] "+message+"\n", 240000)
}
func (e *Engine) mfLabFinish(s *Session) {
	if s.lab.batch != nil {
		e.mfBatchFinish(s)
		return
	}
	n := &s.lab
	d := &e.state.Lab
	if n.cancel {
		e.mfLabDone(s, "error", "Operación interrumpida; comprueba el estado del bloque si comenzó la escritura.")
		return
	}
	switch n.phase {
	case "detect":
		if mfLabID(n.buffer) == "" {
			e.mfLabDone(s, "error", "No se identificó una sola MIFARE Classic 1K probable.")
			return
		}
		d.Chip = "MIFARE Classic 1K (SAK 08)"
		d.Generation = mfLabGen(n.buffer)
		e.mfLabDone(s, "finished", "Identificación puntual. La generación es la indicada por Iceman, si pudo detectarla.")
	case "id":
		n.id = mfLabID(n.buffer)
		if n.id == "" {
			e.mfLabDone(s, "error", "No se identificó una única MIFARE Classic 1K probable.")
			return
		}
		if n.op == "copy" && n.sourceID == n.id {
			e.mfLabDone(s, "error", "Coloca otra tarjeta de laboratorio, distinta del origen.")
			return
		}
		d.Chip = "MIFARE Classic 1K (SAK 08)"
		d.Message = "Comprobando bloque de laboratorio…"
		_ = e.mfLabRead(s, "read")
	case "read":
		a, ok := mfLabData(n.buffer, n.block)
		if !ok {
			e.mfLabDone(s, "error", "No se obtuvo una lectura con la clave indicada; no se ha escrito nada.")
			return
		}
		note, valid := mfLabDecode(a)
		if n.op == "read" {
			if !valid {
				e.mfLabDone(s, "error", "El bloque no contiene una nota creada por Campo. Los datos no se han importado.")
				return
			}
			n.wanted = note
			_ = e.mfLabSend(s, "source-check", "hf 14a reader --skip")
			return
		}
		if a != ([16]byte{}) && !valid {
			e.mfLabDone(s, "error", "El bloque contiene otros datos. No se ha escrito nada.")
			return
		}
		_ = e.mfLabSend(s, "target-check", "hf 14a reader --skip")
	case "source-check":
		if mfLabID(n.buffer) != n.id {
			e.mfLabDone(s, "error", "Cambió la tarjeta durante la lectura.")
			return
		}
		n.sourceID = n.id
		n.sourceNote = n.wanted
		n.sourceBlock = n.block
		d.Note = n.wanted
		d.Source = n.sourceNote
		d.HasSource = true
		d.SourceBlock = n.block
		e.mfLabDone(s, "source", "Nota de laboratorio leída. Puedes colocar otra tarjeta y copiarla.")
	case "target-check":
		if mfLabID(n.buffer) != n.id {
			e.mfLabDone(s, "error", "Cambió la tarjeta antes de escribir. No se ha escrito nada.")
			return
		}
		// Recheck the block immediately before regenerating the local note.
		d.Message = "Comprobando destino antes de escribir…"
		_ = e.mfLabRead(s, "target-final")
	case "target-final":
		a, ok := mfLabData(n.buffer, n.block)
		_, valid := mfLabDecode(a)
		if !ok || (a != ([16]byte{}) && !valid) {
			e.mfLabDone(s, "error", "El bloque ya no está disponible para datos de laboratorio.")
			return
		}
		_ = e.mfLabSend(s, "write-id", "hf 14a reader --skip")
	case "write-id":
		if mfLabID(n.buffer) != n.id {
			e.mfLabDone(s, "error", "Cambió la tarjeta antes de escribir.")
			return
		}
		a, err := mfLabEncode(n.wanted)
		if err != nil {
			e.mfLabDone(s, "error", "Nota de laboratorio no válida.")
			return
		}
		d.Message = "Escribiendo nota de laboratorio, no retires la tarjeta…"
		_ = e.mfLabSend(s, "write", fmt.Sprintf("hf mf wrbl --blk %d -%s -k %s -d %s", n.block, n.keyType, n.key, strings.ToUpper(hex.EncodeToString(a[:]))))
	case "write":
		if !strings.Contains(strings.ToLower(ansiRE.ReplaceAllString(n.buffer, "")), "write ( ok )") {
			e.mfLabDone(s, "error", "Escritura no confirmada. Comprueba el bloque.")
			return
		}
		d.Message = "Verificando la nota…"
		_ = e.mfLabSend(s, "verify-id", "hf 14a reader --skip")
	case "verify-id":
		if mfLabID(n.buffer) != n.id {
			e.mfLabDone(s, "error", "No se pudo verificar el mismo destino.")
			return
		}
		_ = e.mfLabRead(s, "verify-read")
	case "verify-read":
		a, ok := mfLabData(n.buffer, n.block)
		wanted, err := mfLabEncode(n.wanted)
		if !ok || err != nil || a != wanted {
			e.mfLabDone(s, "error", "La verificación no coincide.")
			return
		}
		_ = e.mfLabSend(s, "verify-end", "hf 14a reader --skip")
	case "verify-end":
		if mfLabID(n.buffer) != n.id {
			e.mfLabDone(s, "error", "Cambió la tarjeta en la comprobación final.")
			return
		}
		d.Note = n.wanted
		e.mfLabDone(s, "success", "Nota escrita y verificada. UID, claves y bloques de control no se han modificado.")
	}
}
