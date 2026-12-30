package main

import (
	"os"

	"github.com/spf13/cobra"
	"github.com/wangzhezhidao/robot-agent/cmd/agent/apis"
)

func main() {
	var rootCmd = &cobra.Command{
		Use:   "agent",
		Short: "Agent CLI",
		Long:  `Agent is a command-line tool for managing robot (ROS2/Lerobot) operations.`,
	}

	apis.RegisterSyncCommand(rootCmd)

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
