package main

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed assets/* payload/*
var embedded embed.FS

type State struct {
	Status      string        `json:"status"`
	Error       string        `json:"error"`
	Device      string        `json:"device"`
	Busy        bool          `json:"busy"`
	Revision    int           `json:"revision"`
	Output      string        `json:"output"`
	History     []string      `json:"history"`
	Command     string        `json:"command"`
	Result      string        `json:"result"`
	Audit       string        `json:"audit"`
	AuditStatus string        `json:"auditStatus"`
	CardUID     string        `json:"cardUid"`
	CardSAK     string        `json:"cardSak"`
	CardEpoch   int           `json:"cardEpoch"`
	Probing     bool          `json:"probing"`
	T55         T55Diagnostic `json:"t55"`
	NDEF        NDEFCopyState `json:"ndef"`
	Lab         MFLabState    `json:"lab"`
}
type Port struct {
	Name  string `json:"name"`
	Label string `json:"label"`
}
type Session struct {
	cmd         *exec.Cmd
	input       io.WriteCloser
	pending     []byte
	probeResult string
	t55Phase    string
	t55Buffer   string
	ndef        ndefSession
	lab         mfLabSession
}
type Engine struct {
	mu                 sync.Mutex
	state              State
	proc               *Session
	root, work, engine string
}

func newEngine(root string) *Engine {
	return &Engine{root: root, work: filepath.Join(root, "work"), engine: filepath.Join(root, "engine"), state: State{Status: "offline", AuditStatus: "idle", History: []string{}}}
}
func trim(v string, max int) string {
	if len(v) > max {
		return v[len(v)-max:]
	}
	return v
}

var ansiRE = regexp.MustCompile(`\[[0-?]*[ -/]*[@-~]`)
var uidRE = regexp.MustCompile(`(?im)\bUID:\s*((?:[0-9a-f]{2}\s*){4,10})`)
var sakRE = regexp.MustCompile(`(?im)\bSAK:\s*([0-9a-f]{2})`)

func cardIdentity(v string) (string, string) {
	v = ansiRE.ReplaceAllString(v, "")
	m := uidRE.FindStringSubmatch(v)
	if len(m) < 2 {
		return "", ""
	}
	uid := strings.ToUpper(strings.Join(strings.Fields(m[1]), ""))
	if len(uid) != 8 && len(uid) != 14 && len(uid) != 20 {
		return "", ""
	}
	sak := ""
	if x := sakRE.FindStringSubmatch(v); len(x) > 1 {
		sak = strings.ToUpper(x[1])
	}
	return uid, sak
}
func (e *Engine) setCard(uid, sak string) {
	if e.state.CardUID != uid || e.state.CardSAK != sak {
		e.state.CardUID = uid
		e.state.CardSAK = sak
		e.state.CardEpoch++
		e.state.Audit = ""
		e.state.AuditStatus = "idle"
	}
}
func (e *Engine) probe() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := e.proc
	if s == nil || s.input == nil || e.state.Status != "ready" {
		return fmt.Errorf("Conecta primero el equipo")
	}
	if e.state.Busy {
		return fmt.Errorf("Hay un comando en ejecución")
	}
	e.state.Probing = true
	e.state.Busy = true
	s.probeResult = ""
	e.state.Revision++
	if _, err := io.WriteString(s.input, "hf 14a reader --skip\n"); err != nil {
		e.state.Probing = false
		e.state.Busy = false
		e.state.Revision++
		return err
	}
	return nil
}
func (e *Engine) resetCard() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state.Busy {
		return fmt.Errorf("Espera a que termine el comando")
	}
	e.state.CardUID = ""
	e.state.CardSAK = ""
	e.state.Audit = ""
	e.state.AuditStatus = "idle"
	e.state.CardEpoch++
	e.state.Revision++
	return nil
}

var hardTargetRE = regexp.MustCompile(`(?i)--tblk\s+(\d+)\s+--t([ab])(?:\s|$)`)
var foundKeyRE = regexp.MustCompile(`(?i)Brute force completed\. Key found:\s*([0-9a-f]{12})(?:\s|\|)`)

func (e *Engine) finishDirected() {
	c := e.state.Command
	if !strings.HasPrefix(c, "hf mf hardnested ") {
		return
	}
	t := hardTargetRE.FindStringSubmatch(c)
	k := foundKeyRE.FindStringSubmatch(ansiRE.ReplaceAllString(e.state.Result, ""))
	if len(t) < 3 || len(k) < 2 {
		return
	}
	b, _ := strconv.Atoi(t[1])
	if b < 0 || b > 255 {
		return
	}
	sector := b / 4
	if b >= 128 {
		sector = 32 + (b-128)/16
	}
	a, ar, bb, br := "------------", "0", "------------", "0"
	if strings.EqualFold(t[2], "a") {
		a = strings.ToUpper(k[1])
		ar = "1"
	} else {
		bb = strings.ToUpper(k[1])
		br = "1"
	}
	e.state.Audit = trim(e.state.Audit+fmt.Sprintf("\n%d | %d | %s | %s | %s | %s\n", sector, b, a, ar, bb, br), 200000)
}
func (e *Engine) appendLine(s *Session, line string) {
	if e.proc != s {
		return
	}
	if line == "@@CAMPO_READY@@" {
		if s.lab.phase != "" {
			e.mfLabFinish(s)
			return
		}
		if s.ndef.phase != "" {
			e.ndefFinish(s)
			return
		}
		if s.t55Phase != "" {
			e.t55Finish(s)
			return
		}
		if e.state.Probing {
			uid, sak := cardIdentity(s.probeResult)
			e.setCard(uid, sak)
			e.state.Probing = false
			e.state.Busy = false
			e.state.Revision++
			return
		}
		e.state.Status = "ready"
		e.state.Busy = false
		if e.state.AuditStatus == "running" {
			e.finishDirected()
			e.state.AuditStatus = "finished"
		}
		e.state.Revision++
		return
	}
	if line == "@@CAMPO_OFFLINE@@" {
		s.lab = mfLabSession{}
		e.state.Lab = MFLabState{}
		s.ndef.cleanup()
		s.ndef = ndefSession{}
		e.state.NDEF = NDEFCopyState{}
		e.state.T55 = T55Diagnostic{}
		s.t55Phase = ""
		e.state.Probing = false
		e.setCard("", "")
		e.state.Status = "error"
		e.state.Error = "Iceman no ha establecido comunicación con el Proxmark3."
		e.state.Busy = false
		e.state.Revision++
		return
	}
	line = decodeUTF8(line)
	if s.lab.phase != "" {
		s.lab.buffer = trim(s.lab.buffer+line+"\n", 24000)
		return
	}
	if s.ndef.phase != "" {
		s.ndef.buffer = trim(s.ndef.buffer+line+"\n", 24000)
		return
	}
	if s.t55Phase != "" {
		s.t55Buffer = trim(s.t55Buffer+line+"\n", 24000)
		e.state.T55.Log = trim(e.state.T55.Log+line+"\n", 24000)
	}
	if e.state.Probing {
		s.probeResult = trim(s.probeResult+line+"\n", 12000)
		return
	}
	e.state.Output = trim(e.state.Output+line+"\n", 240000)
	if e.state.Busy {
		e.state.Result = trim(e.state.Result+line+"\n", 200000)
		if e.state.AuditStatus == "running" {
			e.state.Audit = trim(e.state.Audit+line+"\n", 200000)
		}
	}
	e.state.Revision++
}

type sessionWriter struct {
	e *Engine
	s *Session
}

func (w sessionWriter) Write(p []byte) (int, error) {
	w.e.mu.Lock()
	defer w.e.mu.Unlock()
	if w.e.proc != w.s {
		return len(p), nil
	}
	w.s.pending = append(w.s.pending, p...)
	for {
		i := bytes.IndexAny(w.s.pending, "\r\n")
		if i < 0 {
			break
		}
		if i > 0 {
			w.e.appendLine(w.s, string(w.s.pending[:i]))
		}
		w.s.pending = w.s.pending[i+1:]
	}
	if len(w.s.pending) > 65536 {
		w.e.appendLine(w.s, string(w.s.pending))
		w.s.pending = nil
	}
	return len(p), nil
}
func decodeUTF8(s string) string { return strings.ToValidUTF8(s, "�") }
func (e *Engine) fail(msg string) {
	e.state.Lab = MFLabState{}
	if e.proc != nil {
		e.proc.lab = mfLabSession{}
	}
	e.state.NDEF = NDEFCopyState{}
	if e.proc != nil {
		e.proc.ndef.cleanup()
		e.proc.ndef = ndefSession{}
	}
	e.state.T55 = T55Diagnostic{}
	e.state.Status = "error"
	e.state.Probing = false
	e.setCard("", "")
	e.state.Error = msg
	e.state.Busy = false
	if e.state.AuditStatus == "running" {
		e.state.AuditStatus = "interrupted"
	}
	e.state.Revision++
}

var validPort = regexp.MustCompile(`(?i)^COM[1-9][0-9]{0,3}$`)

func (e *Engine) connect(port string) error {
	if !validPort.MatchString(port) {
		return fmt.Errorf("Selecciona un puerto COM válido")
	}
	e.mu.Lock()
	if e.proc != nil {
		e.mu.Unlock()
		return fmt.Errorf("Ya hay una sesión activa")
	}
	e.state = State{Status: "connecting", Device: port, AuditStatus: "idle", Revision: e.state.Revision + 1, History: e.state.History}
	s := &Session{}
	e.proc = s
	e.mu.Unlock()
	go e.start(s, port)
	return nil
}
func (e *Engine) start(s *Session, port string) {
	exe, err := e.prepare()
	if err != nil {
		e.mu.Lock()
		if e.proc == s {
			e.proc = nil
			e.fail(err.Error())
		}
		e.mu.Unlock()
		return
	}
	cmd := exec.Command(exe, port, "-f")
	cmd.Dir = e.work
	cmd.Env = append(os.Environ(), "HOME="+e.engine, "CAMPO_BRIDGE=1", "TERM=xterm-256color")
	hideWindow(cmd)
	input, err := cmd.StdinPipe()
	if err == nil {
		w := sessionWriter{e, s}
		cmd.Stdout = w
		cmd.Stderr = w
	}
	e.mu.Lock()
	if e.proc != s {
		e.mu.Unlock()
		if input != nil {
			input.Close()
		}
		return
	}
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		e.proc = nil
		e.fail("No se pudo iniciar Iceman: " + err.Error())
		e.mu.Unlock()
		return
	}
	s.cmd = cmd
	s.input = input
	e.mu.Unlock()
	go func() {
		time.Sleep(20 * time.Second)
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.proc == s && e.state.Status == "connecting" {
			e.fail("Iceman no respondió. Comprueba el puerto y que no esté abierto en otro programa.")
			if s.cmd != nil && s.cmd.Process != nil {
				s.cmd.Process.Kill()
			}
		}
	}()
	err = cmd.Wait()
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.proc == s {
		s.ndef.cleanup()
		if len(s.pending) > 0 {
			e.appendLine(s, string(s.pending))
		}
		e.proc = nil
		if e.state.Status != "error" {
			e.fail("Sesión finalizada. Revisa la consola y vuelve a conectar.")
		}
		if err != nil {
			e.state.Output = trim(e.state.Output+"[!] "+err.Error()+"\n", 240000)
		}
		e.state.Revision++
	}
}
func (e *Engine) stop() {
	e.mu.Lock()
	s := e.proc
	e.state.Lab = MFLabState{}
	if s != nil {
		s.lab = mfLabSession{}
		s.ndef.cleanup()
		s.ndef = ndefSession{}
	}
	e.state.NDEF = NDEFCopyState{}
	e.proc = nil
	e.state.Status = "offline"
	e.state.T55 = T55Diagnostic{}
	e.state.Probing = false
	e.setCard("", "")
	e.state.Error = ""
	e.state.Busy = false
	if e.state.AuditStatus == "running" {
		e.state.AuditStatus = "interrupted"
	}
	e.state.Revision++
	e.mu.Unlock()
	if s != nil && s.cmd != nil && s.cmd.Process != nil {
		s.cmd.Process.Kill()
	}
}
func (e *Engine) send(cmd string) error {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" || len(cmd) > 240 || strings.ContainsAny(cmd, "\r\n\x00") {
		return fmt.Errorf("Introduce un comando de una línea (máximo 240 caracteres)")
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
	e.state.Command = cmd
	e.state.Result = ""
	lower := strings.ToLower(cmd)
	if strings.HasPrefix(lower, "lf ") {
		e.state.T55 = T55Diagnostic{}
	}
	if strings.HasPrefix(lower, "hf mf autopwn") && !strings.Contains(lower, "-h") {
		e.state.AuditStatus = "running"
		e.state.Audit = ""
	} else if (strings.HasPrefix(lower, "hf mf chk ") && strings.Contains(lower, "--tblk")) || (strings.HasPrefix(lower, "hf mf hardnested ") && hardTargetRE.MatchString(lower)) {
		e.state.AuditStatus = "running"
	}
	e.state.Busy = true
	e.state.History = append(e.state.History, cmd)
	if len(e.state.History) > 150 {
		e.state.History = e.state.History[len(e.state.History)-150:]
	}
	e.state.Revision++
	_, err := io.WriteString(s.input, cmd+"\n")
	if err != nil {
		e.state.Busy = false
		return err
	}
	return nil
}
func (e *Engine) enter() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.proc == nil || e.proc.input == nil || !e.state.Busy {
		return fmt.Errorf("No hay comando en ejecución")
	}
	if e.proc.lab.phase != "" {
		e.proc.lab.cancel = true
	}
	if e.proc.ndef.phase != "" {
		e.proc.ndef.cancel = true
	}
	_, err := io.WriteString(e.proc.input, "\n")
	return err
}
func (e *Engine) prepare() (string, error) {
	if err := os.MkdirAll(e.work, 0700); err != nil {
		return "", err
	}
	if err := os.MkdirAll(e.engine, 0700); err != nil {
		return "", err
	}
	data, err := embedded.ReadFile("payload/proxmark3.exe")
	if err != nil {
		return "", fmt.Errorf("El cliente Iceman no está incluido: %w", err)
	}
	exe := filepath.Join(e.engine, "proxmark3.exe")
	hash := sha256.Sum256(data)
	old, _ := os.ReadFile(exe)
	if sha256.Sum256(old) != hash {
		if err = os.WriteFile(exe, data, 0700); err != nil {
			return "", err
		}
	}
	r, err := embedded.ReadFile("payload/resources.zip")
	if err != nil {
		return "", err
	}
	rh := sha256.Sum256(r)
	mark := filepath.Join(e.engine, ".resource-version")
	prev, _ := os.ReadFile(mark)
	if string(prev) != hex.EncodeToString(rh[:]) {
		z, err := zip.NewReader(bytes.NewReader(r), int64(len(r)))
		if err != nil {
			return "", err
		}
		root := filepath.Join(e.engine, ".proxmark3")
		for _, f := range z.File {
			dest := filepath.Join(root, filepath.FromSlash(f.Name))
			rel, err := filepath.Rel(root, dest)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
				return "", fmt.Errorf("Ruta de recurso inválida")
			}
			if f.FileInfo().IsDir() {
				os.MkdirAll(dest, 0700)
				continue
			}
			if err = os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
				return "", err
			}
			i, err := f.Open()
			if err != nil {
				return "", err
			}
			o, err := os.Create(dest)
			if err != nil {
				i.Close()
				return "", err
			}
			_, err = io.Copy(o, i)
			i.Close()
			o.Close()
			if err != nil {
				return "", err
			}
		}
		if err = os.WriteFile(mark, []byte(hex.EncodeToString(rh[:])), 0600); err != nil {
			return "", err
		}
	}
	return exe, nil
}

type FileInfo struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
}

func (e *Engine) files() []FileInfo {
	out := []FileInfo{}
	for k, d := range map[string]string{"work": e.work, "logs": filepath.Join(e.engine, ".proxmark3", "logs")} {
		items, _ := os.ReadDir(d)
		for _, f := range items {
			if f.Type().IsRegular() {
				i, err := f.Info()
				if err == nil {
					out = append(out, FileInfo{k + "/" + f.Name(), f.Name(), i.Size()})
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
func (e *Engine) path(id string) (string, error) {
	p := strings.SplitN(id, "/", 2)
	if len(p) != 2 || filepath.Base(p[1]) != p[1] || strings.ContainsAny(p[1], "/\\:") || p[1] == "." || p[1] == ".." || p[1] == "" {
		return "", fmt.Errorf("Archivo inválido")
	}
	var root string
	switch p[0] {
	case "work":
		root = e.work
	case "logs":
		root = filepath.Join(e.engine, ".proxmark3", "logs")
	default:
		return "", fmt.Errorf("Archivo inválido")
	}
	f := filepath.Join(root, p[1])
	st, err := os.Lstat(f)
	if err != nil || !st.Mode().IsRegular() {
		return "", fmt.Errorf("Archivo no disponible")
	}
	return f, nil
}
func jsonOut(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}
func main() {
	exe, _ := os.Executable()
	root := filepath.Join(filepath.Dir(exe), "CampoData")
	if os.MkdirAll(root, 0700) != nil {
		d, _ := os.UserConfigDir()
		root = filepath.Join(d, "Campo")
		os.MkdirAll(root, 0700)
	}
	if f, err := os.OpenFile(filepath.Join(root, "campo-arranque.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600); err == nil {
		defer f.Close()
		log.SetOutput(f)
	}
	log.Print("Iniciando Campo 2.5.0")
	e := newEngine(root)
	defer e.stop()
	var random [24]byte
	rand.Read(random[:])
	token := hex.EncodeToString(random[:])
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		showError(err.Error())
		return
	}
	host := l.Addr().String()
	log.Printf("Servidor local escuchando en %s", host)
	var lastRequest atomic.Int64
	lastRequest.Store(time.Now().UnixNano())
	assets, _ := fs.Sub(embedded, "assets")
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.FS(assets)))
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second}
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Campo-Token") != token {
			http.Error(w, "No autorizado", 403)
			return
		}
		lastRequest.Store(time.Now().UnixNano())
		w.Header().Set("Cache-Control", "no-store")
		path := strings.TrimPrefix(r.URL.Path, "/api/")
		var er error
		if r.Method == "GET" {
			switch path {
			case "state":
				e.mu.Lock()
				defer e.mu.Unlock()
				if r.URL.Query().Get("since") == strconv.Itoa(e.state.Revision) {
					w.WriteHeader(http.StatusNoContent)
					return
				}
				snapshot := e.state
				view := r.URL.Query().Get("view")
				if view != "" && view != "console" {
					snapshot.Output = ""
				}
				if view != "" && view != "lab" {
					snapshot.Lab = MFLabState{}
				}
				if view != "" && view != "ndefcopy" {
					snapshot.NDEF = NDEFCopyState{}
				}
				if view != "" && view != "t55xx" {
					snapshot.T55 = T55Diagnostic{}
				}
				if view != "" && view != "mifare" {
					snapshot.Audit = ""
				}
				jsonOut(w, snapshot)
			case "ports":
				jsonOut(w, listPorts())
			case "files":
				jsonOut(w, e.files())
			case "download":
				f, err := e.path(r.URL.Query().Get("id"))
				if err != nil {
					http.Error(w, err.Error(), 404)
					return
				}
				w.Header().Set("Content-Disposition", "attachment")
				http.ServeFile(w, r, f)
			default:
				http.Error(w, "Ruta inválida", 404)
			}
			return
		}
		if r.Method != "POST" {
			http.Error(w, "Método inválido", 405)
			return
		}
		if path == "upload" {
			r.Body = http.MaxBytesReader(w, r.Body, 32<<20)
			fr, fh, err := r.FormFile("file")
			if err != nil {
				jsonOut(w, map[string]string{"error": err.Error()})
				return
			}
			defer fr.Close()
			name := filepath.Base(fh.Filename)
			if name == "." || name == ".." || strings.ContainsAny(name, "/\\:") {
				jsonOut(w, map[string]string{"error": "Nombre inválido"})
				return
			}
			os.MkdirAll(e.work, 0700)
			dest := filepath.Join(e.work, name)
			if _, err = os.Stat(dest); err == nil {
				dest = filepath.Join(e.work, fmt.Sprintf("%d-%s", time.Now().UnixNano(), name))
			}
			f, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err == nil {
				_, err = io.Copy(f, fr)
				f.Close()
			}
			er = err
		} else {
			var body struct {
				Port      string
				Command   string
				Operation string
				Block     int
				Confirmed bool
				Key       string
				KeyType   string
				Note      string
				Records   []MFLabRecord
			}
			r.Body = http.MaxBytesReader(w, r.Body, 4096)
			if r.ContentLength != 0 {
				json.NewDecoder(r.Body).Decode(&body)
			}
			switch path {
			case "connect":
				er = e.connect(body.Port)
			case "disconnect":
				e.stop()
			case "mflab":
				er = e.mfLabStart(body.Operation, body.Block, body.Key, body.KeyType, body.Note, body.Confirmed)
			case "mflabbatch":
				er = e.mfBatchStart(body.Operation, body.Records, body.Key, body.KeyType, body.Confirmed)
			case "mflabreset":
				er = e.mfLabReset()
			case "ndefcopy":
				er = e.ndefStart(body.Operation, body.Confirmed)
			case "ndefreset":
				er = e.ndefReset()
			case "t55diagnostic":
				er = e.t55Start(body.Operation, body.Block)
			case "t55reset":
				er = e.t55Reset()
			case "probe":
				er = e.probe()
			case "resetcard":
				er = e.resetCard()
			case "send":
				er = e.send(body.Command)
			case "enter":
				er = e.enter()
			case "clear":
				e.mu.Lock()
				e.state.Output = ""
				e.state.Revision++
				e.mu.Unlock()
			case "close":
				go func() { time.Sleep(200 * time.Millisecond); e.stop(); server.Close() }()
			default:
				er = fmt.Errorf("Ruta inválida")
			}
		}
		msg := ""
		if er != nil {
			msg = er.Error()
		}
		jsonOut(w, map[string]string{"error": msg})
	})
	server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host {
			http.Error(w, "Host inválido", 403)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		mux.ServeHTTP(w, r)
	})
	// Keep serving after the browser bootstrap process delegates its window.
	// A disconnected UI is cleaned up after five minutes, not on browser PID exit.
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			if time.Since(time.Unix(0, lastRequest.Load())) > 5*time.Minute {
				e.mu.Lock()
				busy := e.state.Busy
				e.mu.Unlock()
				if !busy {
					log.Print("Cierre por inactividad de la interfaz")
					e.stop()
					server.Close()
					return
				}
			}
		}
	}()
	url := "http://" + host + "/#" + token
	if runtime.GOOS != "windows" || len(os.Args) > 1 && os.Args[1] == "--no-browser" {
		fmt.Println(url)
	} else {
		go launchBrowser(url, root, func() { e.stop(); server.Close() })
	}
	if err = server.Serve(l); err != nil && err != http.ErrServerClosed {
		log.Print(err)
		showError("Campo no pudo mantener el servidor local: " + err.Error())
	}
}
