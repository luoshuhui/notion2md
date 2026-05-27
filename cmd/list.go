package cmd

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/luoshuhui/notion2md/internal/notion"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List accessible Notion pages and databases",
	Long:  `List all pages and databases accessible to your Notion Integration. Use the IDs with the sync command.`,
	RunE:  runList,
}

func init() {
	listCmd.Flags().Bool("ids-only", false, "Only print IDs (useful for scripting)")
	rootCmd.AddCommand(listCmd)
}

func runList(cmd *cobra.Command, args []string) error {
	token := viper.GetString("token")
	if token == "" {
		return fmt.Errorf("NOTION_TOKEN is required (set env var, .env file, or pass --token)")
	}

	baseURL := viper.GetString("base-url")
	idsOnly, _ := cmd.Flags().GetBool("ids-only")

	cfg := &notion.Config{
		APIKey:  token,
		BaseURL: baseURL,
	}

	ctx := context.Background()
	syncer := notion.NewSyncer()

	slog.Info("connecting to Notion API...", "base_url", cfg.BaseURL)
	resources, err := syncer.ListResources(ctx, cfg)
	if err != nil {
		return fmt.Errorf("failed to list resources: %w", err)
	}

	slog.Info("list completed", "total", len(resources))

	if idsOnly {
		for _, r := range resources {
			fmt.Println(r.ExternalID)
		}
		return nil
	}

	if len(resources) == 0 {
		fmt.Println("No accessible pages or databases found.")
		fmt.Println("Make sure your Notion Integration has been granted access to pages.")
		return nil
	}

	fmt.Printf("\nFound %d accessible resources:\n\n", len(resources))
	for i, r := range resources {
		icon := "📄"
		if r.Type == "database" {
			icon = "📊"
		}
		fmt.Printf("%d. %s %s\n", i+1, icon, r.Name)
		fmt.Printf("   ID: %s\n", r.ExternalID)
		fmt.Printf("   Type: %s\n", r.Type)
		fmt.Printf("   URL: %s\n", r.URL)
		if r.ParentID != "" {
			fmt.Printf("   Parent: %s\n", r.ParentID)
		}
		fmt.Println()
	}

	fmt.Println("Use the IDs with: notion2md sync -p <PAGE_ID> or notion2md sync -d <DATABASE_ID>")

	return nil
}
