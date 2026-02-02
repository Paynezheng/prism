package git

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

// Cleanup removes the work directory for a specific trace ID.
func (c *Client) Cleanup(ctx context.Context, traceID string) error {
	workDir := c.WorkDir(traceID)

	c.logger.Info("cleaning up work directory",
		slog.String("trace_id", traceID),
		slog.String("work_dir", workDir),
	)

	// Check if directory exists
	if _, err := os.Stat(workDir); os.IsNotExist(err) {
		c.logger.Debug("work directory does not exist, nothing to clean",
			slog.String("trace_id", traceID),
		)
		return nil
	}

	// Remove the directory and all contents
	if err := os.RemoveAll(workDir); err != nil {
		return fmt.Errorf("%w: %v", ErrCleanupFailed, err)
	}

	c.logger.Info("cleanup completed",
		slog.String("trace_id", traceID),
	)

	return nil
}

// CleanupAll removes all work directories.
func (c *Client) CleanupAll(ctx context.Context) error {
	c.logger.Info("cleaning up all work directories",
		slog.String("repos_dir", c.config.ReposDir),
	)

	entries, err := os.ReadDir(c.config.ReposDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read repos dir: %w", err)
	}

	var lastErr error
	cleaned := 0

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		dirPath := filepath.Join(c.config.ReposDir, entry.Name())
		if err := os.RemoveAll(dirPath); err != nil {
			c.logger.Warn("failed to clean directory",
				slog.String("path", dirPath),
				slog.String("error", err.Error()),
			)
			lastErr = err
			continue
		}
		cleaned++
	}

	c.logger.Info("cleanup all completed",
		slog.Int("cleaned", cleaned),
	)

	return lastErr
}

// CleanupOlderThan removes work directories older than the specified duration.
func (c *Client) CleanupOlderThan(ctx context.Context, maxAge time.Duration) error {
	c.logger.Info("cleaning up old work directories",
		slog.String("repos_dir", c.config.ReposDir),
		slog.Duration("max_age", maxAge),
	)

	entries, err := os.ReadDir(c.config.ReposDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read repos dir: %w", err)
	}

	threshold := time.Now().Add(-maxAge)
	var lastErr error
	cleaned := 0

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		info, err := entry.Info()
		if err != nil {
			continue
		}

		if info.ModTime().Before(threshold) {
			dirPath := filepath.Join(c.config.ReposDir, entry.Name())
			if err := os.RemoveAll(dirPath); err != nil {
				c.logger.Warn("failed to clean old directory",
					slog.String("path", dirPath),
					slog.String("error", err.Error()),
				)
				lastErr = err
				continue
			}
			cleaned++
		}
	}

	c.logger.Info("cleanup old directories completed",
		slog.Int("cleaned", cleaned),
	)

	return lastErr
}

// StartCleanupRoutine starts a background goroutine that periodically cleans up old directories.
func (c *Client) StartCleanupRoutine(ctx context.Context, interval time.Duration, maxAge time.Duration) {
	if interval <= 0 {
		return
	}

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				c.logger.Info("cleanup routine stopped")
				return
			case <-ticker.C:
				if err := c.CleanupOlderThan(ctx, maxAge); err != nil {
					c.logger.Warn("cleanup routine error",
						slog.String("error", err.Error()),
					)
				}
			}
		}
	}()

	c.logger.Info("cleanup routine started",
		slog.Duration("interval", interval),
		slog.Duration("max_age", maxAge),
	)
}
