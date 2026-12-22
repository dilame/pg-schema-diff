package main

import (
	"os"

	"github.com/spf13/cobra"
)

func buildRootCmd() *cobra.Command {
	rootCmd := &cobra.Command{
		Use:   "pgmp",
		Short: "Plan PostgreSQL migrations from a declared schema",
	}
	rootCmd.AddCommand(buildPlanCmd())
	rootCmd.AddCommand(buildApplyCmd())
	rootCmd.AddCommand(buildDumpCmd())
	rootCmd.AddCommand(buildVersionCmd())
	return rootCmd
}

func main() {
	if err := buildRootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}
