package main

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"unsafe"
)

func hideWindow(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
func listPorts() []Port {
	c := exec.Command("reg.exe", "query", `HKLM\HARDWARE\DEVICEMAP\SERIALCOMM`)
	hideWindow(c)
	b, _ := c.Output()
	re := regexp.MustCompile(`(?im)REG_SZ\s+(COM[0-9]+)\s*$`)
	m := re.FindAllStringSubmatch(string(b), -1)
	out := []Port{}
	seen := map[string]bool{}
	for _, p := range m {
		n := strings.ToUpper(p[1])
		if !seen[n] {
			out = append(out, Port{n, n})
			seen[n] = true
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
func showError(s string) {
	u := syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")
	a, _ := syscall.UTF16PtrFromString(s)
	b, _ := syscall.UTF16PtrFromString("Campo")
	u.Call(0, uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(b)), 0x10)
}
func launchBrowser(url, root string, done func()) {
	paths := []string{filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"), filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"), filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "Edge", "Application", "msedge.exe"), filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"), filepath.Join(os.Getenv("ProgramFiles(x86)"), "Google", "Chrome", "Application", "chrome.exe")}
	for _, p := range paths {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			// The browser may hand off the window to another browser process
			// and exit immediately. Its process lifetime is NOT Campo's lifetime.
			profile := filepath.Join(root, "browser-profile")
			if err := os.MkdirAll(profile, 0700); err != nil {
				log.Printf("No se pudo crear el perfil del navegador: %v", err)
				continue
			}
			c := exec.Command(p, "--app="+url, "--user-data-dir="+profile, "--no-first-run", "--disable-sync", "--disable-background-mode", "--no-proxy-server", "--window-size=1280,850")
			hideWindow(c)
			if err := c.Start(); err == nil {
				log.Printf("Ventana iniciada con %s", filepath.Base(p))
				go func() {
					if err := c.Wait(); err != nil {
						log.Printf("Proceso de arranque del navegador terminado: %v", err)
					}
				}()
				return
			} else {
				log.Printf("No se pudo iniciar %s: %v", filepath.Base(p), err)
			}
		}
	}
	c := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url)
	hideWindow(c)
	if err := c.Start(); err != nil {
		showError("No se pudo abrir la ventana de Campo. Consulta campo-arranque.log.")
		done()
	} else {
		go c.Wait()
	}
}
