package main

import (
	"os"

	"github.com/wangzhezhidao/robot-agent/cmd/capture/apis"
)

func main() {
	rootCmd := apis.NewCommand()

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
