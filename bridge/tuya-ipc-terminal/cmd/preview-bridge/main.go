package main

import (
	"os"

	"github.com/spf13/cobra"
	"tuya-ipc-terminal/cmd/rtsp"
	"tuya-ipc-terminal/pkg/core"
)

func main() {
	core.InitLogger()
	cmd := &cobra.Command{
		Use:   "tuya-ipc-terminal",
		Short: "Monai-RTC paired LAN bridge",
	}
	cmd.AddCommand(rtsp.NewPairedRTSPCmd())
	if err := cmd.Execute(); err != nil {
		os.Exit(1)
	}
}
