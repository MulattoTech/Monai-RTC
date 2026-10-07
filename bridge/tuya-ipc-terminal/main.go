package main

// [AI-CONTRIBUTION]
// Agent / Persona: Codex
// Model: gpt-6.1-sol
// Date: 2026-10-07
// Task / Issue: #7
// Objective: Allow the Windows service build to embed its version metadata.

import (
	"fmt"
	"os"

	"tuya-ipc-terminal/cmd"
	"tuya-ipc-terminal/pkg/core"
)

var version = "dev"

func main() {
	core.InitLogger()

	if err := cmd.Execute(version); err != nil {
		fmt.Println("Command execution failed")
		os.Exit(1)
	}
}
