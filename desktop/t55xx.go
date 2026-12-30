package main

import (
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// T55Diagnostic is a snapshot of a single, explicit RF operation. It is never
// combined with readings from an earlier operation or another tag.
type T55Diagnostic struct {
	Operation  string `json:"operation"`
	Status     string `json:"status"`
	Block      int    `json:"block"`
	Chip       string `json:"chip"`
	Modulation string `json:"modulation"`
	Rate       string `json:"rate"`
	Config     string `json:"config"`
	Protection string `json:"protection"`
	MaxBlock   string `json:"maxBlock"`
	Downlink   string `json:"downlink"`
	AOR        string `json:"aor"`
	Inverse    string `json:"inverse"`
	Sequence   string `json:"sequence"`
	Extended   string `json:"extended"`
	Data       string `json:"data"`
	Message    string `json:"message"`
	Log        string `json:"log"`
}

var t55Prefix = regexp.MustCompile(`^\s*\[[^\]]+\]\s*`)
var t55Config = regexp.MustCompile(`(?i)^([0-9a-f]{8})(?:\s|$)`)
var t55WordRow = regexp.MustCompile(`^\s*(\d{1,2})\s*\|\s*([0-9a-fA-F]{8})\s*\|\s*([01]{32})\s*\|`)

func t55Lines(raw string) []string {
	lines := strings.Split(ansiRE.ReplaceAllString(raw, ""), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(t55Prefix.ReplaceAllString(line, ""))
	}
	return lines
}
func t55Field(raw, label string) string {
	for _, line := range t55Lines(raw) {
		if len(line) <= len(label) || !strings.EqualFold(line[:len(label)], label) {
			continue
		}
		rest := strings.TrimSpace(line[len(label):])
		if rest == "" || (rest[0] != '.' && rest[0] != ':') {
			continue
		}
		return strings.TrimSpace(strings.TrimLeft(rest, ".: "))
	}
	return ""
}
func t55Detection(raw string) (T55Diagnostic, bool) {
	d := T55Diagnostic{Chip: t55Field(raw, "Chip type"), Modulation: t55Field(raw, "Modulation"), Rate: t55Field(raw, "Bit rate"), Protection: t55Field(raw, "Password set")}
	if m := t55Config.FindStringSubmatch(t55Field(raw, "Block0")); len(m) == 2 {
		d.Config = strings.ToUpper(m[1])
	}
	if strings.Contains(strings.ToLower(raw), "could not detect modulation automatically") {
		return d, false
	}
	return d, d.Config != "" && (d.Chip == "T55x7" || d.Chip == "Q5/T5555") && d.Modulation != "" && !strings.Contains(strings.ToLower(d.Modulation), "ambiguous")
}
func t55ReadValue(raw string, block int) string {
	if strings.Contains(strings.ToLower(raw), "ambiguous") {
		return ""
	}
	for _, line := range t55Lines(raw) {
		m := t55WordRow.FindStringSubmatch(line)
		if len(m) != 4 {
			continue
		}
		b, _ := strconv.Atoi(m[1])
		bits, _ := strconv.ParseUint(m[3], 2, 32)
		word, _ := strconv.ParseUint(m[2], 16, 32)
		if b == block && bits == word {
			return strings.ToUpper(m[2])
		}
	}
	return ""
}
func (e *Engine) t55Reset() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state.Busy {
		return fmt.Errorf("Espera a que termine el comando")
	}
	e.state.T55 = T55Diagnostic{}
	e.state.Revision++
	return nil
}
func (e *Engine) t55Start(operation string, block int) error {
	if operation != "detect" && operation != "read" {
		return fmt.Errorf("Operación de diagnóstico no válida")
	}
	// Block 7 can hold a tag password. Do not read it via the lab panel.
	if operation == "read" && (block < 0 || block > 6) {
		return fmt.Errorf("Selecciona un bloque de laboratorio del 0 al 6")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	s := e.proc
	if s == nil || s.input == nil || e.state.Status != "ready" {
		return fmt.Errorf("Conecta primero el equipo")
	}
	if e.state.Busy {
		return fmt.Errorf("Hay un comando en ejecución")
	}
	e.state.T55 = T55Diagnostic{Operation: operation, Status: "running", Block: block, Message: "Detectando la configuración actual…"}
	e.state.Busy = true
	e.state.Command = "lf t55xx detect"
	e.state.Result = ""
	e.state.Revision++
	return e.t55Send(s, "detect", "lf t55xx detect")
}
func (e *Engine) t55Send(s *Session, phase, cmd string) error {
	s.t55Phase = phase
	s.t55Buffer = ""
	e.state.Command = cmd
	e.state.T55.Log = trim(e.state.T55.Log+"\n> "+cmd+"\n", 24000)
	e.state.Output = trim(e.state.Output+"\n[Campo T55xx] "+cmd+"\n", 240000)
	if _, err := io.WriteString(s.input, cmd+"\n"); err != nil {
		e.t55Done(s, "error", "No se pudo enviar el comando: "+err.Error())
		return err
	}
	e.state.Revision++
	return nil
}
func (e *Engine) t55Done(s *Session, status, message string) {
	s.t55Phase = ""
	s.t55Buffer = ""
	e.state.T55.Status = status
	e.state.T55.Message = message
	e.state.Result = e.state.T55.Log
	e.state.Busy = false
	e.state.Revision++
}
func (e *Engine) t55Finish(s *Session) {
	d := &e.state.T55
	switch s.t55Phase {
	case "detect":
		v, ok := t55Detection(s.t55Buffer)
		d.Chip = v.Chip
		d.Modulation = v.Modulation
		d.Rate = v.Rate
		d.Config = v.Config
		d.Protection = v.Protection
		d.Downlink = t55Field(s.t55Buffer, "Downlink mode")
		if !ok {
			d.Config = ""
			e.t55Done(s, "unconfirmed", "No se ha confirmado una configuración inequívoca. Acerca una etiqueta T55xx y vuelve a detectar.")
			return
		}
		// Interpret only the config word observed by this operation; no second RF
		// read, no password, and no use of a possibly stale client graph buffer.
		d.Message = "Interpretando el bloque de configuración…"
		cmd := "lf t55xx info -c " + d.Config
		if d.Chip == "Q5/T5555" {
			cmd += " --q5"
		}
		_ = e.t55Send(s, "info", cmd)
	case "info":
		p := t55Field(s.t55Buffer, "Password mode")
		switch p {
		case "Yes", "No":
			d.Protection = p
		default:
			d.Protection = ""
		}
		d.MaxBlock = t55Field(s.t55Buffer, "Max block")
		d.AOR = t55Field(s.t55Buffer, "AOR - Answer on Request")
		d.Inverse = t55Field(s.t55Buffer, "Inverse data")
		d.Sequence = t55Field(s.t55Buffer, "Sequence Terminator")
		if d.Sequence == "" {
			d.Sequence = t55Field(s.t55Buffer, "Sequence Start Marker")
		}
		d.Extended = t55Field(s.t55Buffer, "eXtended mode")
		max, err := strconv.Atoi(d.MaxBlock)
		if err != nil || max < 0 || max > 7 || d.Protection == "" {
			e.t55Done(s, "unconfirmed", "No se pudo interpretar la configuración de forma inequívoca.")
			return
		}
		if d.Operation == "detect" {
			e.t55Done(s, "finished", "Configuración detectada. Es una lectura puntual; vuelve a detectar si cambias la etiqueta.")
			return
		}
		if d.Protection != "No" {
			e.t55Done(s, "unconfirmed", "Protección activa o no verificada. No se realizará la lectura del bloque.")
			return
		}
		if d.Block == 0 {
			d.Data = d.Config
			e.t55Done(s, "finished", "Bloque de configuración detectado.")
			return
		}
		d.Message = "Leyendo un único bloque de laboratorio…"
		_ = e.t55Send(s, "read", fmt.Sprintf("lf t55xx read -b %d", d.Block))
	case "read":
		d.Data = t55ReadValue(s.t55Buffer, d.Block)
		if d.Data == "" {
			e.t55Done(s, "unconfirmed", "No se obtuvo una lectura inequívoca del bloque.")
			return
		}
		e.t55Done(s, "finished", "Lectura puntual completada. No se combina con lecturas anteriores.")
	}
}
