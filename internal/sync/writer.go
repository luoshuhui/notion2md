package sync

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/luoshuhui/notion2md/internal/notion"
)

// FileDownloader is the interface for downloading files from URLs.
type FileDownloader interface {
	DownloadFile(ctx context.Context, url string) ([]byte, error)
}

// Writer writes exported pages to disk, downloading attachments and rewriting URLs.
type Writer struct {
	outputDir      string
	downloader     FileDownloader
	downloadImages bool
	downloadFiles  bool
}

// NewWriter creates a new Writer for the given output directory.
func NewWriter(outputDir string, downloader FileDownloader, downloadImages, downloadFiles bool) *Writer {
	return &Writer{
		outputDir:      outputDir,
		downloader:     downloader,
		downloadImages: downloadImages,
		downloadFiles:  downloadFiles,
	}
}

// WritePages writes all pages to the output directory.
func (w *Writer) WritePages(ctx context.Context, pages []notion.PageOutput) (written int, errors []error) {
	slog.Info("writing pages", "total", len(pages), "output_dir", w.outputDir)
	for i, page := range pages {
		if page.IsDeleted {
			w.HandleDeleted(page)
			continue
		}

		if err := w.WritePage(ctx, page); err != nil {
			errors = append(errors, fmt.Errorf("write page %s (%s): %w", page.Title, page.ExternalID, err))
			continue
		}
		written++
		slog.Info("wrote page", "progress", fmt.Sprintf("%d/%d", i+1, len(pages)), "title", page.Title)
	}
	slog.Info("writing complete", "written", written, "errors", len(errors))
	return written, errors
}

// WritePage writes a single page to disk, downloading attachments and rewriting URLs.
// If page.SubDir is set (database record), the file is written under <output>/<SubDir>/.
func (w *Writer) WritePage(ctx context.Context, page notion.PageOutput) error {
	if len(page.Content) == 0 {
		return nil
	}

	// Determine effective output directory (with optional SubDir for database records)
	effectiveOutputDir := w.outputDir
	if page.SubDir != "" {
		safeSubDir := sanitizeFilename(page.SubDir)
		if safeSubDir != "" {
			effectiveOutputDir = filepath.Join(w.outputDir, safeSubDir)
		}
	}

	// Ensure output directory exists
	if err := os.MkdirAll(effectiveOutputDir, 0755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}

	safeName := sanitizeFilename(page.Title)
	if safeName == "" {
		safeName = page.ExternalID
	}

	// Handle filename collisions by appending short page ID
	filePath := filepath.Join(effectiveOutputDir, safeName+".md")
	if _, err := os.Stat(filePath); err == nil {
		shortID := page.ExternalID
		if len(shortID) > 8 {
			shortID = shortID[:8]
		}
		safeName = safeName + "-" + shortID
		filePath = filepath.Join(effectiveOutputDir, safeName+".md")
	}

	// Process attachments: download and rewrite URLs in markdown
	markdown := string(page.Content)
	attachDir := safeName

	if len(page.Attachments) > 0 {
		var downloadErrors []string
		for _, att := range page.Attachments {
			if att.URL == "" {
				continue
			}

			if att.Type == "image" && !w.downloadImages {
				continue
			}
			if att.Type != "image" && !w.downloadFiles {
				continue
			}

			data, err := w.downloader.DownloadFile(ctx, att.URL)
			if err != nil {
				downloadErrors = append(downloadErrors, fmt.Sprintf("%s: %v", att.FileName, err))
				slog.Warn("failed to download attachment", "file", att.FileName, "error", err)
				continue
			}
			slog.Debug("downloaded attachment", "file", att.FileName, "size_bytes", len(data))

			attDirPath := filepath.Join(effectiveOutputDir, attachDir)
			if err := os.MkdirAll(attDirPath, 0755); err != nil {
				return fmt.Errorf("create attachment directory: %w", err)
			}

			attFilePath := filepath.Join(attDirPath, att.FileName)
			if err := os.WriteFile(attFilePath, data, 0644); err != nil {
				return fmt.Errorf("write attachment %s: %w", att.FileName, err)
			}

			// Rewrite URL in markdown: replace absolute S3 URL with relative path
			relPath := "./" + attachDir + "/" + att.FileName
			markdown = strings.ReplaceAll(markdown, att.URL, relPath)
		}

		if len(downloadErrors) > 0 {
			fmt.Fprintf(os.Stderr, "Warning: some attachments failed to download for %s:\n  %s\n",
				page.Title, strings.Join(downloadErrors, "\n  "))
		}
	}

	// Write the markdown file
	if err := os.WriteFile(filePath, []byte(markdown), 0644); err != nil {
		return fmt.Errorf("write markdown file: %w", err)
	}

	return nil
}

// HandleDeleted removes the file for a deleted page.
// If page.SubDir is set, removes from the database subdirectory.
func (w *Writer) HandleDeleted(page notion.PageOutput) {
	safeName := sanitizeFilename(page.Title)
	if safeName == "" {
		return
	}

	effectiveOutputDir := w.outputDir
	if page.SubDir != "" {
		safeSubDir := sanitizeFilename(page.SubDir)
		if safeSubDir != "" {
			effectiveOutputDir = filepath.Join(w.outputDir, safeSubDir)
		}
	}

	filePath := filepath.Join(effectiveOutputDir, safeName+".md")
	os.Remove(filePath)

	attDir := filepath.Join(effectiveOutputDir, safeName)
	os.RemoveAll(attDir)
}

// sanitizeFilename cleans a string for use as a file/directory name.
func sanitizeFilename(name string) string {
	replacer := strings.NewReplacer(
		"/", "-",
		"\\", "-",
		":", "-",
		"*", "-",
		"?", "-",
		"\"", "-",
		"<", "-",
		">", "-",
		"|", "-",
		"\n", " ",
		"\r", "",
	)
	name = replacer.Replace(name)

	for strings.Contains(name, "  ") {
		name = strings.ReplaceAll(name, "  ", " ")
	}
	for strings.Contains(name, "--") {
		name = strings.ReplaceAll(name, "--", "-")
	}

	name = strings.TrimSpace(name)
	name = strings.Trim(name, "-. ")

	if len(name) > 200 {
		name = name[:200]
	}

	return name
}
