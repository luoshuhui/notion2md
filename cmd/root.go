package cmd

import (
	"bufio"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/luoshuhui/notion2md/internal/notion"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var rootCmd = &cobra.Command{
	Use:   "notion2md",
	Short: "Export Notion pages and databases to local Markdown files",
	Long: `notion2md exports pages, databases, and attachments from Notion workspaces
into local Markdown files with incremental update support.

Set NOTION_TOKEN environment variable, pass --token flag, or use .env file.`,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		loadDotEnv()

		verbose, _ := cmd.Flags().GetBool("verbose")
		notion.SetupLogging(verbose)

		slog.Info("starting notion2md", "command", cmd.Name(), "verbose", verbose)
		return nil
	},
}

func init() {
	rootCmd.PersistentFlags().String("token", "", "Notion Integration Token (env: NOTION_TOKEN)")
	rootCmd.PersistentFlags().String("base-url", "https://api.notion.com", "Notion API base URL (env: NOTION_BASE_URL)")
	rootCmd.PersistentFlags().BoolP("verbose", "v", false, "Enable verbose (debug) logging")

	viper.BindPFlag("token", rootCmd.PersistentFlags().Lookup("token"))
	viper.BindPFlag("base-url", rootCmd.PersistentFlags().Lookup("base-url"))

	viper.BindEnv("token", "NOTION_TOKEN")
	viper.BindEnv("base-url", "NOTION_BASE_URL")
}

// Execute runs the root command.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// loadDotEnv reads a .env file from the current directory and sets
// environment variables for any keys not already defined in the environment.
// Priority: command-line flag > OS environment variable > .env file.
func loadDotEnv() {
	dir, err := os.Getwd()
	if err != nil {
		return
	}
	envPath := filepath.Join(dir, ".env")
	f, err := os.Open(envPath)
	if err != nil {
		return // no .env file, silently skip
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := parseEnvLine(line)
		if !ok {
			continue
		}
		// Only set if not already present in the OS environment
		if os.Getenv(key) == "" {
			os.Setenv(key, value)
		}
	}
}

// parseEnvLine splits a "KEY=VALUE" line, handling quoted values.
func parseEnvLine(line string) (key, value string, ok bool) {
	idx := strings.Index(line, "=")
	if idx < 1 {
		return "", "", false
	}
	key = strings.TrimSpace(line[:idx])
	value = strings.TrimSpace(line[idx+1:])

	// Strip surrounding quotes
	if len(value) >= 2 {
		if (value[0] == '"' && value[len(value)-1] == '"') ||
			(value[0] == '\'' && value[len(value)-1] == '\'') {
			value = value[1 : len(value)-1]
		}
	}
	return key, value, true
}
