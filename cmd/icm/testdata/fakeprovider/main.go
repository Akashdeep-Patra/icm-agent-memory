// Command fakeprovider is a deterministic stand-in for an AI provider CLI.
// Tests pass fixed replies and optional files through flags. It makes no
// network call and has no other purpose.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"
)

func main() {
	reply := ""
	savePrompt, marker, argsOut := "", "", ""
	failMsg := ""
	exitCode := 0
	hasReply := false
	args := os.Args[1:]
	claudeOrCodex := false
	for _, a := range args {
		if a == "-p" || a == "exec" {
			claudeOrCodex = true
		}
	}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--reply":
			if i+1 < len(args) {
				reply = args[i+1]
				hasReply = true
				i++
			}
		case "--save-prompt":
			if i+1 < len(args) {
				savePrompt = args[i+1]
				i++
			}
		case "--marker":
			if i+1 < len(args) {
				marker = args[i+1]
				i++
			}
		case "--args-out":
			if i+1 < len(args) {
				argsOut = args[i+1]
				i++
			}
		case "--fail":
			if i+1 < len(args) {
				failMsg = args[i+1]
				i++
			}
		case "--exit":
			if i+1 < len(args) {
				fmt.Sscanf(args[i+1], "%d", &exitCode)
				i++
			}
		}
	}
	input, _ := io.ReadAll(os.Stdin)
	if savePrompt != "" {
		_ = os.WriteFile(savePrompt, input, 0o644)
	}
	if marker != "" {
		f, err := os.OpenFile(marker, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err == nil {
			_, _ = f.WriteString("ran\n")
			_ = f.Close()
		}
	}
	if argsOut != "" {
		_ = os.WriteFile(argsOut, []byte(strings.Join(args, "\n")), 0o644)
	}
	if failMsg != "" {
		fmt.Fprintln(os.Stderr, failMsg)
		os.Exit(3)
	}
	if exitCode != 0 {
		os.Exit(exitCode)
	}
	if !hasReply {
		switch {
		case claudeOrCodex:
			reply = "cli ok"
		default:
			reply = "OK"
		}
	}
	fmt.Print(reply)
}
