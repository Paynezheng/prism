// Package llm provides LLM client interfaces and implementations.
package llm

import (
	"context"
	"sync"
	"time"
)

// StatsKey is the grouping key for token statistics.
type StatsKey struct {
	Provider string
	Model    string
	TaskType string
}

// StatsValue holds aggregated statistics for a key.
type StatsValue struct {
	RequestCount     int64 // Total request count
	PromptTokens     int64 // Total prompt tokens
	CompletionTokens int64 // Total completion tokens
	TotalTokens      int64 // Total tokens
	ErrorCount       int64 // Error count
	TotalDurationMs  int64 // Total duration in milliseconds
}

// StatsEntry represents a single stats entry for API response.
type StatsEntry struct {
	Provider         string  `json:"provider"`
	Model            string  `json:"model"`
	TaskType         string  `json:"task_type"`
	RequestCount     int64   `json:"request_count"`
	PromptTokens     int64   `json:"prompt_tokens"`
	CompletionTokens int64   `json:"completion_tokens"`
	TotalTokens      int64   `json:"total_tokens"`
	ErrorCount       int64   `json:"error_count"`
	AvgDurationMs    float64 `json:"avg_duration_ms"`
}

// StatsResponse represents the stats API response.
type StatsResponse struct {
	Stats []StatsEntry `json:"stats"`
	Since time.Time    `json:"since"`
}

// Stats tracks token usage statistics in memory.
type Stats struct {
	mu     sync.RWMutex
	stats  map[StatsKey]*StatsValue
	since  time.Time
	logger *Logger

	// For periodic flush
	flushInterval time.Duration
	cancel        context.CancelFunc
	done          chan struct{}
}

// NewStats creates a new Stats tracker.
func NewStats(flushInterval time.Duration, logger *Logger) *Stats {
	return &Stats{
		stats:         make(map[StatsKey]*StatsValue),
		since:         time.Now(),
		logger:        logger,
		flushInterval: flushInterval,
	}
}

// Record records a request's statistics.
func (s *Stats) Record(req *Request, resp *Response, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	key := StatsKey{
		Provider: req.Provider,
		Model:    req.Model,
		TaskType: req.TaskType,
	}

	value, ok := s.stats[key]
	if !ok {
		value = &StatsValue{}
		s.stats[key] = value
	}

	value.RequestCount++

	if err != nil {
		value.ErrorCount++
	}

	if resp != nil {
		value.PromptTokens += int64(resp.Usage.PromptTokens)
		value.CompletionTokens += int64(resp.Usage.CompletionTokens)
		value.TotalTokens += int64(resp.Usage.TotalTokens)
		value.TotalDurationMs += resp.DurationMs
	}
}

// Get returns the current statistics.
func (s *Stats) Get() *StatsResponse {
	s.mu.RLock()
	defer s.mu.RUnlock()

	entries := make([]StatsEntry, 0, len(s.stats))
	for key, value := range s.stats {
		avgDuration := float64(0)
		if value.RequestCount > 0 {
			avgDuration = float64(value.TotalDurationMs) / float64(value.RequestCount)
		}

		entries = append(entries, StatsEntry{
			Provider:         key.Provider,
			Model:            key.Model,
			TaskType:         key.TaskType,
			RequestCount:     value.RequestCount,
			PromptTokens:     value.PromptTokens,
			CompletionTokens: value.CompletionTokens,
			TotalTokens:      value.TotalTokens,
			ErrorCount:       value.ErrorCount,
			AvgDurationMs:    avgDuration,
		})
	}

	return &StatsResponse{
		Stats: entries,
		Since: s.since,
	}
}

// StartPeriodicFlush starts the periodic flush goroutine.
func (s *Stats) StartPeriodicFlush(ctx context.Context) {
	if s.flushInterval <= 0 {
		return
	}

	ctx, s.cancel = context.WithCancel(ctx)
	s.done = make(chan struct{})

	go func() {
		defer close(s.done)
		ticker := time.NewTicker(s.flushInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				s.flush()
				return
			case <-ticker.C:
				s.flush()
			}
		}
	}()
}

// Stop stops the periodic flush goroutine.
func (s *Stats) Stop() {
	if s.cancel != nil {
		s.cancel()
		<-s.done
	}
}

// flush writes current stats to the log and resets.
func (s *Stats) flush() {
	s.mu.Lock()
	snapshot := s.stats
	s.stats = make(map[StatsKey]*StatsValue)
	s.since = time.Now()
	s.mu.Unlock()

	if s.logger != nil && len(snapshot) > 0 {
		s.logger.LogStats(snapshot)
	}
}

// Reset resets all statistics.
func (s *Stats) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stats = make(map[StatsKey]*StatsValue)
	s.since = time.Now()
}
