package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/paynezheng/ai-review-v2/internal/config"
	"github.com/paynezheng/ai-review-v2/internal/llm"
)

func main() {
	// Load config
	cfg, err := config.Load("config/config.yaml")
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// Convert config.LLMConfig to llm.Config
	llmCfg := &llm.Config{
		DefaultProvider:    cfg.LLM.DefaultProvider,
		LogFile:            cfg.LLM.LogFile,
		StatsFlushInterval: cfg.LLM.StatsFlushInterval,
		Providers:          make([]llm.ProviderConfig, len(cfg.LLM.Providers)),
	}
	for i, p := range cfg.LLM.Providers {
		llmCfg.Providers[i] = llm.ProviderConfig{
			Name:         p.Name,
			Endpoint:     p.Endpoint,
			APIKey:       p.APIKey,
			DefaultModel: p.DefaultModel,
			Timeout:      p.Timeout,
			MaxRetries:   p.MaxRetries,
		}
	}

	// Create LLM client
	client, err := llm.NewClient(llmCfg)
	if err != nil {
		log.Fatalf("Failed to create LLM client: %v", err)
	}
	defer client.Close()

	// Test request
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	fmt.Println("Sending request to Moonshot...")
	resp, err := client.Complete(ctx, &llm.Request{
		Model: "kimi-k2-thinking",
		Messages: []llm.Message{
			{Role: "user", Content: "你好，请用一句话介绍你自己"},
		},
		TaskID:   "test-001",
		TaskType: "test",
	})

	if err != nil {
		log.Fatalf("LLM call failed: %v", err)
	}

	fmt.Println("=== Response ===")
	fmt.Printf("Model: %s\n", resp.Model)
	fmt.Printf("Content: %s\n", resp.Content)
	fmt.Printf("Tokens: prompt=%d, completion=%d, total=%d\n",
		resp.Usage.PromptTokens, resp.Usage.CompletionTokens, resp.Usage.TotalTokens)
	fmt.Printf("Duration: %dms\n", resp.DurationMs)
	fmt.Printf("Finish Reason: %s\n", resp.FinishReason)
}
