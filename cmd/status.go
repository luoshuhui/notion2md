package cmd

import (
	"fmt"

	syncpkg "github.com/luoshuhui/notion2md/internal/sync"
	"github.com/spf13/cobra"
)

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show sync state information",
	RunE:  runStatus,
}

func init() {
	statusCmd.Flags().StringP("output", "o", "./notion-export", "Output directory (where .notion2md/ lives)")
	rootCmd.AddCommand(statusCmd)
}

func runStatus(cmd *cobra.Command, args []string) error {
	outputDir, _ := cmd.Flags().GetString("output")

	stateService := syncpkg.NewStateService(outputDir)
	if err := stateService.Load(); err != nil {
		return fmt.Errorf("failed to load sync state: %w", err)
	}

	totalPages, lastSyncTime, lastFullSyncTime, totalSyncs := stateService.GetStats()

	fmt.Println("\n=== Notion2md Sync State ===")
	fmt.Printf("Output directory: %s\n", outputDir)
	fmt.Printf("State file: %s/.notion2md/sync-state.json\n", outputDir)
	fmt.Printf("Total pages tracked: %d\n", totalPages)
	fmt.Printf("Total syncs: %d\n", totalSyncs)
	if lastSyncTime.IsZero() {
		fmt.Println("Last sync: Never")
	} else {
		fmt.Printf("Last sync: %s\n", lastSyncTime.Format("2006-01-02 15:04:05"))
	}
	if lastFullSyncTime.IsZero() {
		fmt.Println("Last full sync: Never")
	} else {
		fmt.Printf("Last full sync: %s\n", lastFullSyncTime.Format("2006-01-02 15:04:05"))
	}

	return nil
}
