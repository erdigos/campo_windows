package main

// Copy only an ordinary, single NFC Forum Text or HTTP(S) URI record. RF IDs,
// memory dumps, proprietary records, authentication and tag configuration are
// not transferred. The destination must have an empty, writable Type 2 NDEF area.
import (
	"bytes"
	"encoding/hex"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

type NDEFRecord struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
	Lang  string `json:"lang"`
}
type NDEFCopyState struct {
	Status    string     `json:"status"`
	Phase     string     `json:"phase"`
	Message   string     `json:"message"`
	Record    NDEFRecord `json:"record"`
	HasSource bool       `json:"hasSource"`
	Capacity  int        `json:"capacity"`
}

var ndefLangRE = regexp.MustCompile(`^[A-Za-z]{1,8}(?:-[A-Za-z0-9]{1,8})?$`)
var ndefCCRE = regexp.MustCompile(`(?im)Capability Container:\s*([0-9a-f]{8})\s*$`)
var ndefPrefixes = []string{"", "http://www.", "https://www.", "http://", "https://"}

func ordinaryNDEF(r NDEFRecord) bool {
	if len(r.Value) == 0 || len(r.Value) > 96 || !utf8.ValidString(r.Value) || strings.TrimSpace(r.Value) == "" {
		return false
	}
	for _, c := range r.Value {
		if unicode.IsControl(c) && c != '\n' && c != '\t' {
			return false
		}
	}
	if r.Kind == "text" {
		return ndefLangRE.MatchString(r.Lang)
	}
	if r.Kind != "url" || r.Lang != "" || strings.ContainsAny(r.Value, "\r\n\t ") {
		return false
	}
	u, err := url.Parse(r.Value)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && !u.ForceQuery
}

// Accept one ordinary NDEF TLV and a terminator. Refuse all extra TLVs and records.
func ndefTLV(raw []byte) ([]byte, bool) {
	if len(raw) == 0 || len(raw) > 2048 {
		return nil, false
	}
	i := 0
	for i < len(raw) && raw[i] == 0 {
		i++
	}
	if i == len(raw) {
		return nil, false
	}
	if raw[i] == 0xfe {
		return nil, bytes.Equal(raw[i+1:], make([]byte, len(raw)-i-1))
	}
	if raw[i] != 3 || i+2 >= len(raw) {
		return nil, false
	}
	n := int(raw[i+1])
	i += 2
	if n == 255 {
		if i+2 > len(raw) {
			return nil, false
		}
		n = int(raw[i])*256 + int(raw[i+1])
		i += 2
	}
	if i+n >= len(raw) || raw[i+n] != 0xfe {
		return nil, false
	}
	for _, b := range raw[i+n+1:] {
		if b != 0 {
			return nil, false
		}
	}
	return raw[i : i+n], true
}
func parsePublicNDEF(raw []byte) (NDEFRecord, bool) {
	var r NDEFRecord
	m, ok := ndefTLV(raw)
	if !ok || len(m) < 5 || m[0] != 0xd1 || m[1] != 1 || int(m[2]) != len(m)-4 {
		return r, false
	}
	p := m[4:]
	switch m[3] {
	case 'T':
		if len(p) < 2 || p[0]&0xc0 != 0 {
			return r, false
		}
		l := int(p[0] & 0x3f)
		if l < 1 || l >= len(p)-1 {
			return r, false
		}
		r = NDEFRecord{Kind: "text", Lang: string(p[1 : 1+l]), Value: string(p[1+l:])}
	case 'U':
		if len(p) < 2 || int(p[0]) >= len(ndefPrefixes) {
			return r, false
		}
		r = NDEFRecord{Kind: "url", Value: ndefPrefixes[p[0]] + string(p[1:])}
	default:
		return r, false
	}
	return r, ordinaryNDEF(r)
}
func encodePublicNDEF(r NDEFRecord) ([]byte, error) {
	if !ordinaryNDEF(r) {
		return nil, fmt.Errorf("El contenido no es un texto o enlace HTTP(S) sencillo compatible")
	}
	var p []byte
	var typ byte
	if r.Kind == "text" {
		typ = 'T'
		p = append([]byte{byte(len(r.Lang))}, []byte(r.Lang)...)
		p = append(p, []byte(r.Value)...)
	} else {
		typ = 'U'
		code := 0
		prefix := ""
		for i, s := range ndefPrefixes {
			if len(s) > len(prefix) && strings.HasPrefix(r.Value, s) {
				code = i
				prefix = s
			}
		}
		p = append([]byte{byte(code)}, []byte(strings.TrimPrefix(r.Value, prefix))...)
	}
	msg := append([]byte{0xd1, 1, byte(len(p)), typ}, p...)
	return append(append([]byte{3, byte(len(msg))}, msg...), 0xfe), nil
}
func ndefCapacity(raw string, write bool) int {
	m := ndefCCRE.FindStringSubmatch(ansiRE.ReplaceAllString(raw, ""))
	if len(m) != 2 {
		return 0
	}
	cc, err := hex.DecodeString(m[1])
	if err != nil || len(cc) != 4 || cc[0] != 0xe1 || cc[1] != 0x10 || cc[3]&0xf0 != 0 || (write && cc[3] != 0) {
		return 0
	}
	// Conventional NFC Forum Type 2 memory sizes; no formatting or lock changes.
	n := int(cc[2]) * 8
	switch n {
	case 48, 144, 496, 872:
		return n
	}
	return 0
}

type ndefSession struct {
	phase    string
	buffer   string
	dir      string
	file     string
	sourceID string
	targetID string
	pending  NDEFRecord
	cancel   bool
}

func (n *ndefSession) cleanup() {
	if n.dir != "" {
		_ = os.RemoveAll(n.dir)
	}
	n.dir = ""
	n.file = ""
}
func (e *Engine) ndefReset() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state.Busy {
		return fmt.Errorf("Espera a que termine el comando")
	}
	if e.proc != nil {
		e.proc.ndef.cleanup()
		e.proc.ndef = ndefSession{}
	}
	e.state.NDEF = NDEFCopyState{}
	e.state.Revision++
	return nil
}
func (e *Engine) ndefStart(op string, confirmed bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := e.proc
	if s == nil || s.input == nil || e.state.Status != "ready" {
		return fmt.Errorf("Conecta primero el equipo")
	}
	if e.state.Busy {
		return fmt.Errorf("Hay un comando en ejecución")
	}
	if !confirmed {
		return fmt.Errorf("Confirma que es una etiqueta NFC de datos propia")
	}
	switch op {
	case "source":
		s.ndef.cleanup()
		s.ndef = ndefSession{}
		e.state.NDEF = NDEFCopyState{Status: "running", Message: "Identificando la etiqueta de origen…"}
	case "copy":
		if !e.state.NDEF.HasSource || s.ndef.sourceID == "" || !ordinaryNDEF(e.state.NDEF.Record) {
			return fmt.Errorf("Lee primero una etiqueta de origen compatible")
		}
		e.state.NDEF.Status = "running"
		e.state.NDEF.Message = "Identificando una etiqueta de destino distinta…"
		e.state.NDEF.Capacity = 0
		s.ndef.targetID = ""
		s.ndef.cancel = false
	default:
		return fmt.Errorf("Operación desconocida")
	}
	dir, err := os.MkdirTemp(e.root, ".ndef-")
	if err != nil {
		e.state.NDEF.Status = "error"
		e.state.NDEF.Message = "No se pudo preparar la lectura temporal"
		e.state.Revision++
		return err
	}
	s.ndef.dir = dir
	e.state.Busy = true
	e.state.Revision++
	return e.ndefSend(s, op+"-id", "hf 14a reader --skip")
}
func (e *Engine) ndefSend(s *Session, phase, cmd string) error {
	s.ndef.phase = phase
	s.ndef.buffer = ""
	e.state.NDEF.Phase = phase
	// Do not publish the temporary filename, raw reading or tag ID to this panel.
	e.state.Command = "NDEF: " + phase
	e.state.Result = ""
	e.state.Revision++
	if _, err := io.WriteString(s.input, cmd+"\n"); err != nil {
		e.ndefDone(s, "error", "No se pudo enviar el comando.")
		return err
	}
	return nil
}
func (e *Engine) ndefRead(s *Session, phase string) error {
	s.ndef.file = filepath.Join(s.ndef.dir, phase)
	p := filepath.ToSlash(s.ndef.file)
	if strings.ContainsAny(p, "\"\r\n") || len(p) > 180 {
		e.ndefDone(s, "error", "La ruta temporal no es compatible con el cliente.")
		return fmt.Errorf("Ruta temporal no compatible")
	}
	return e.ndefSend(s, phase, "hf mfu ndefread -f \""+p+"\"")
}
func (e *Engine) ndefRaw(s *Session) ([]byte, error) {
	p := s.ndef.file + ".bin"
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 2049))
	if err != nil || len(data) > 2048 {
		return nil, fmt.Errorf("Lectura inválida")
	}
	return data, nil
}
func (e *Engine) ndefDone(s *Session, status, message string) {
	s.ndef.phase = ""
	s.ndef.buffer = ""
	s.ndef.cleanup()
	e.state.NDEF.Phase = ""
	e.state.NDEF.Status = status
	e.state.NDEF.Message = message
	e.state.Busy = false
	e.state.Revision++
	e.state.Output = trim(e.state.Output+"\n[Campo NDEF] "+message+"\n", 240000)
}
func ndefUID(raw string) string {
	uid, sak := cardIdentity(raw)
	if sak != "00" || len(uid) != 14 {
		return ""
	}
	return uid
}
func (e *Engine) ndefFinish(s *Session) {
	d := &e.state.NDEF
	n := &s.ndef
	if n.cancel {
		e.ndefDone(s, "error", "Operación interrumpida. Si comenzó la escritura, el destino puede haber quedado incompleto.")
		return
	}
	switch n.phase {
	case "source-id":
		n.sourceID = ndefUID(n.buffer)
		if n.sourceID == "" {
			e.ndefDone(s, "error", "No se ha identificado una etiqueta NFC Type 2 compatible.")
			return
		}
		d.Message = "Leyendo un registro NDEF sencillo…"
		_ = e.ndefRead(s, "source-read")
	case "source-read":
		raw, err := e.ndefRaw(s)
		r, ok := parsePublicNDEF(raw)
		if err != nil || !ok || ndefCapacity(n.buffer, false) == 0 {
			e.ndefDone(s, "error", "La etiqueta no contiene un único texto o enlace HTTP(S) compatible. No se ha copiado ningún dato.")
			return
		}
		n.pending = r
		_ = e.ndefSend(s, "source-check", "hf 14a reader --skip")
	case "source-check":
		if ndefUID(n.buffer) != n.sourceID {
			e.ndefDone(s, "error", "La etiqueta de origen cambió durante la lectura.")
			return
		}
		d.Record = n.pending
		d.HasSource = true
		e.ndefDone(s, "source", "Contenido de origen leído. Retira esa etiqueta y coloca una etiqueta NDEF vacía.")
	case "copy-id":
		n.targetID = ndefUID(n.buffer)
		if n.targetID == "" || n.targetID == n.sourceID {
			e.ndefDone(s, "error", "Usa una etiqueta de destino compatible y distinta del origen.")
			return
		}
		d.Message = "Comprobando que el destino esté vacío y sea escribible…"
		_ = e.ndefRead(s, "copy-blank")
	case "copy-blank":
		raw, err := e.ndefRaw(s)
		m, ok := ndefTLV(raw)
		ncap := ndefCapacity(n.buffer, true)
		encoded, encerr := encodePublicNDEF(d.Record)
		if err != nil || !ok || len(m) != 0 || ncap == 0 || encerr != nil || ((len(encoded)+3)&^3) > ncap {
			e.ndefDone(s, "error", "El destino no es un NDEF vacío y escribible con capacidad suficiente. No se ha escrito nada.")
			return
		}
		d.Capacity = ncap
		_ = e.ndefSend(s, "copy-check", "hf 14a reader --skip")
	case "copy-check":
		if ndefUID(n.buffer) != n.targetID {
			e.ndefDone(s, "error", "El destino cambió antes de escribir. No se ha escrito nada.")
			return
		}
		encoded, err := encodePublicNDEF(d.Record)
		if err != nil {
			e.ndefDone(s, "error", "Contenido no compatible.")
			return
		}
		d.Message = "Escribiendo únicamente el nuevo registro NDEF. No retires la etiqueta."
		_ = e.ndefSend(s, "copy-write", "hf mfu ndefwrite -d "+strings.ToUpper(hex.EncodeToString(encoded)))
	case "copy-write":
		clean := strings.ToLower(ansiRE.ReplaceAllString(n.buffer, ""))
		if !strings.Contains(clean, "write ( ok )") {
			e.ndefDone(s, "error", "La escritura no se ha confirmado. El destino podría contener datos parciales.")
			return
		}
		d.Message = "Verificando que el contenido escrito coincida…"
		_ = e.ndefSend(s, "verify-id", "hf 14a reader --skip")
	case "verify-id":
		if ndefUID(n.buffer) != n.targetID {
			e.ndefDone(s, "error", "No se ha podido verificar la etiqueta de destino.")
			return
		}
		_ = e.ndefRead(s, "verify-read")
	case "verify-read":
		raw, err := e.ndefRaw(s)
		r, ok := parsePublicNDEF(raw)
		if err != nil || !ok || r != d.Record || ndefCapacity(n.buffer, false) == 0 {
			e.ndefDone(s, "error", "La lectura de verificación no coincide con el contenido original.")
			return
		}
		_ = e.ndefSend(s, "verify-check", "hf 14a reader --skip")
	case "verify-check":
		if ndefUID(n.buffer) != n.targetID {
			e.ndefDone(s, "error", "El destino cambió durante la verificación.")
			return
		}
		e.ndefDone(s, "success", "Copia NDEF verificada. El identificador de la etiqueta de destino se ha conservado.")
	}
}
