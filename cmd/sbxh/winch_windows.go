//go:build windows

package main

import "os"

func watchTerminalResize(_ chan<- os.Signal) {}
