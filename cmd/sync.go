package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/luoshuhui/notion2md/internal/notion"
	syncpkg "github.com/luoshuhui/notion2md/internal/sync"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var syncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Sync Notion pages and databases to local Markdown files",
	Long: `Sync exports pages and databases from Notion to local Markdown files.
Supports incremental sync — only changed pages are re-exported.

At least one of --page, --database, or --all must be provided.`,
	RunE: runSync,
}

func init() {
	syncCmd.Flags().StringP("output", "o", "./notion-export", "Output directory")
	syncCmd.Flags().String("mode", "incremental", "Sync mode: full or incremental")
	syncCmd.Flags().StringSliceP("page", "p", nil, "Page ID(s) to sync (repeatable)")
	syncCmd.Flags().StringSliceP("database", "d", nil, "Database ID(s) to sync (repeatable)")
	syncCmd.Flags().Bool("all", false, "Sync all accessible pages and databases")
	syncCmd.Flags().Bool("download-images", true, "Download images to local files")
	syncCmd.Flags().Bool("download-files", true, "Download PDFs/files to local files")

	rootCmd.AddCommand(syncCmd)
}

func runSync(cmd *cobra.Command, args []string) error {
	token := viper.GetString("token")
	if token == "" {
		return fmt.Errorf("NOTION_TOKEN is required (set env var, .env file, or pass --token)")
	}

	baseURL := viper.GetString("base-url")
	outputDir, _ := cmd.Flags().GetString("output")
	mode, _ := cmd.Flags().GetString("mode")
	pageIDs, _ := cmd.Flags().GetStringSlice("page")
	databaseIDs, _ := cmd.Flags().GetStringSlice("database")
	syncAll, _ := cmd.Flags().GetBool("all")
	downloadImages, _ := cmd.Flags().GetBool("download-images")
	downloadFiles, _ := cmd.Flags().GetBool("download-files")

	// Collect resource IDs
	resourceIDs := append(pageIDs, databaseIDs...)
	if !syncAll && len(resourceIDs) == 0 {
		return fmt.Errorf("at least one of --page, --database, or --all must be provided")
	}

	cfg := &notion.Config{
		APIKey:      token,
		BaseURL:     baseURL,
		ResourceIDs: resourceIDs,
	}

	ctx := context.Background()
	syncer := notion.NewSyncer()

	// Validate connection
	slog.Info("validating Notion connection...")
	if err := syncer.Validate(ctx, cfg); err != nil {
		return fmt.Errorf("validation failed: %w", err)
	}
	slog.Info("connection valid")

	// Load sync state
	stateService := syncpkg.NewStateService(outputDir)
	if err := stateService.Load(); err != nil {
		slog.Warn("failed to load sync state, starting fresh", "error", err)
	}

	// Prepare writer
	client := notion.NewClient(token, baseURL)
	writer := syncpkg.NewWriter(outputDir, client, downloadImages, downloadFiles)

	isFullSync := mode == "full"
	var totalWritten int
	var totalErrors []error

	// --all + full sync: use streaming mode — fetch and write each item immediately
	// to avoid accumulating all page content in memory.
	if syncAll && (isFullSync || stateService.GetState() == nil || len(stateService.GetState().PageEditTimes) == 0) {
		slog.Info("running full sync (--all, streaming mode)")
		isFullSync = true

		totalItems, err := syncer.FetchAllStreaming(ctx, cfg, func(item notion.PageOutput) error {
			if item.IsDeleted {
				writer.HandleDeleted(item)
				stateService.UpdatePage(item.ExternalID, item.UpdatedAt)
				return nil
			}

			if err := writer.WritePage(ctx, item); err != nil {
				totalErrors = append(totalErrors, fmt.Errorf("write page %s (%s): %w", item.Title, item.ExternalID, err))
				return nil // continue processing other items
			}
			totalWritten++
			stateService.UpdatePage(item.ExternalID, item.UpdatedAt)

			if totalWritten%50 == 0 {
				slog.Info("progress", "written", totalWritten, "errors", len(totalErrors))
			}
			return nil
		})
		if err != nil {
			return fmt.Errorf("streaming sync failed: %w", err)
		}

		slog.Info("streaming sync complete", "total_items", totalItems, "written", totalWritten)
	} else if isFullSync || stateService.GetState() == nil || len(stateService.GetState().PageEditTimes) == 0 {
		// Specific resources + full sync: batch mode (fetch all then write)
		slog.Info("running full sync", "resources", len(cfg.ResourceIDs))
		items, err := syncer.FetchAll(ctx, cfg)
		if err != nil {
			return fmt.Errorf("full sync failed: %w", err)
		}
		isFullSync = true

		slog.Info("fetch complete", "total_items", len(items))
		written, writeErrors := writer.WritePages(ctx, items)
		totalWritten = written
		totalErrors = writeErrors

		// Update sync state
		for _, item := range items {
			if !item.IsDeleted && item.UpdatedAt.After(time.Time{}) {
				stateService.UpdatePage(item.ExternalID, item.UpdatedAt)
			}
		}
	} else {
		// Incremental sync
		slog.Info("running incremental sync")

		state := stateService.GetState()
		cursor := &notion.SyncCursor{
			LastSyncTime: state.LastSyncTime,
		}
		if len(state.PageEditTimes) > 0 {
			cursorBytes, _ := json.Marshal(state.PageEditTimes)
			var cursorMap map[string]any
			json.Unmarshal(cursorBytes, &cursorMap)
			cursor.ConnectorCursor = cursorMap
		}

		items, newCursor, err := syncer.FetchIncremental(ctx, cfg, cursor)
		if err != nil {
			return fmt.Errorf("incremental sync failed: %w", err)
		}

		slog.Info("incremental fetch complete", "total_items", len(items))
		written, writeErrors := writer.WritePages(ctx, items)
		totalWritten = written
		totalErrors = writeErrors

		// Update sync state with page edit times
		for _, item := range items {
			if !item.IsDeleted && item.UpdatedAt.After(time.Time{}) {
				stateService.UpdatePage(item.ExternalID, item.UpdatedAt)
			}
		}

		// If we got a new cursor, also update with its edit times
		if newCursor != nil && newCursor.ConnectorCursor != nil {
			cursorBytes, _ := json.Marshal(newCursor.ConnectorCursor)
			var editTimes map[string]time.Time
			json.Unmarshal(cursorBytes, &editTimes)
			for id, t := range editTimes {
				stateService.UpdatePage(id, t)
			}
		}
	}

	if len(totalErrors) > 0 {
		slog.Warn("some pages failed to write", "errors", len(totalErrors))
		for _, e := range totalErrors {
			slog.Warn("write error", "detail", e.Error())
		}
	}

	if err := stateService.MarkComplete(isFullSync); err != nil {
		slog.Warn("failed to save sync state", "error", err)
	}

	fmt.Printf("\n=== Sync Complete ===\n")
	fmt.Printf("Written: %d\n", totalWritten)
	fmt.Printf("Errors: %d\n", len(totalErrors))
	fmt.Printf("Output: %s\n", outputDir)

	return nil
}
