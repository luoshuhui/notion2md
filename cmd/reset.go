package cmd

import (
	"fmt"

	syncpkg "github.com/luoshuhui/notion2md/internal/sync"
	"github.com/spf13/cobra"
)

var resetCmd = &cobra.Command{
	Use:   "reset-state",
	Short: "Reset sync state (forces full resync on next run)",
	RunE:  runReset,
}

func init() {
	resetCmd.Flags().StringP("output", "o", "./notion-export", "Output directory")
	resetCmd.Flags().Bool("force", false, "Force reset without confirmation")
	rootCmd.AddCommand(resetCmd)
}

func runReset(cmd *cobra.Command, args []string) error {
	force, _ := cmd.Flags().GetBool("force")
	outputDir, _ := cmd.Flags().GetString("output")

	if !force {
		fmt.Println("Warning: This will clear all sync tracking records.")
		fmt.Println("The next sync will be a full sync.")
		fmt.Println("Use --force to confirm.")
		return nil
	}

	stateService := syncpkg.NewStateService(outputDir)
	if err := stateService.Load(); err != nil {
		// State file doesn't exist yet — nothing to reset
		fmt.Println("No sync state found. Nothing to reset.")
		return nil
	}

	if err := stateService.Reset(); err != nil {
		return fmt.Errorf("failed to reset sync state: %w", err)
	}

	fmt.Println("Sync state has been reset. The next sync will be a full sync.")
	return nil
}
