package main

import (
	"fmt"
	"os/exec"
)

func hideWindow(c *exec.Cmd)                      {}
func listPorts() []Port                           { return []Port{} }
func showError(s string)                          { fmt.Println(s) }
func launchBrowser(url, root string, done func()) { fmt.Println(url) }
