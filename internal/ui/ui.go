// Package ui is the single place that formats terminal output. It is
// deliberately minimal: the visual design will be replaced later, and every
// command only talks to these functions.
package ui

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

var (
	Out   io.Writer = os.Stdout
	color           = enableVT()
)

func enableVT() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	h := windows.Handle(os.Stdout.Fd())
	var mode uint32
	if windows.GetConsoleMode(h, &mode) != nil {
		return false
	}
	return windows.SetConsoleMode(h, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) == nil
}

// SetOutput redirects all output (used by the elevated child).
func SetOutput(w io.Writer) { Out, color = w, false }

func paint(code, s string) string {
	if !color {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func Title(s string)          { fmt.Fprintf(Out, "\n%s\n", paint("1", s)) }
func Info(f string, a ...any) { fmt.Fprintf(Out, "  %s\n", fmt.Sprintf(f, a...)) }
func OK(f string, a ...any) {
	fmt.Fprintf(Out, "  %s %s\n", paint("32", "[ ok ]"), fmt.Sprintf(f, a...))
}
func Warn(f string, a ...any) {
	fmt.Fprintf(Out, "  %s %s\n", paint("33", "[warn]"), fmt.Sprintf(f, a...))
}
func Fail(f string, a ...any) {
	fmt.Fprintf(Out, "  %s %s\n", paint("31", "[FAIL]"), fmt.Sprintf(f, a...))
}
func KV(k string, v any)       { fmt.Fprintf(Out, "  %-22s %v\n", k, v) }
func Plain(f string, a ...any) { fmt.Fprintf(Out, f+"\n", a...) }
func Dim(s string) string      { return paint("2", s) }

// Confirm asks a yes/no question on the console; default is no.
func Confirm(q string) bool {
	fmt.Fprintf(Out, "\n  %s [y/N] ", q)
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "s", "sim", "y", "yes":
		return true
	}
	return false
}
