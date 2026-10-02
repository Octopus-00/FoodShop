package productimagebackfill

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

type reportDocument struct {
	DryRun        bool    `json:"dry_run"`
	Total         int     `json:"total"`
	Generated     int     `json:"generated"`
	Skipped       int     `json:"skipped"`
	WouldGenerate int     `json:"would_generate"`
	WouldSkip     int     `json:"would_skip"`
	Failed        int     `json:"failed"`
	DurationMS    int64   `json:"duration_ms"`
	Entries       []Entry `json:"entries"`
}

// WriteReport publie atomiquement un JSON stable et lisible. Il ne contient
// ni racine filesystem, ni clé Storage brute, ni configuration PostgreSQL.
func WriteReport(path string, result Result) error {
	if path == "" {
		return errors.New("report path is required")
	}
	directory := filepath.Dir(path)
	temporary, err := os.CreateTemp(directory, ".thumbnail-backfill-report-*")
	if err != nil {
		return errors.New("create report")
	}
	temporaryPath := temporary.Name()
	published := false
	defer func() {
		_ = temporary.Close()
		if !published {
			_ = os.Remove(temporaryPath)
		}
	}()
	document := reportDocument{DryRun: result.DryRun, Total: result.Total, Generated: result.Generated,
		Skipped: result.Skipped, WouldGenerate: result.WouldGenerate, WouldSkip: result.WouldSkip,
		Failed: result.Failed, DurationMS: result.Duration.Milliseconds(), Entries: result.Entries}
	encoder := json.NewEncoder(temporary)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(document); err != nil {
		return errors.New("write report")
	}
	if err := temporary.Sync(); err != nil {
		return errors.New("sync report")
	}
	if err := temporary.Close(); err != nil {
		return errors.New("close report")
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return errors.New("publish report")
	}
	published = true
	return nil
}
