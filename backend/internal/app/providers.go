package app

import (
	"fmt"
	"log/slog"

	"shield/internal/agent"
	"shield/internal/agent/llm"
	"shield/internal/agent/messages"
	"shield/internal/config"
)

// anthropicConfig uses the house names (platform/infra/docs/llm-haiku-trial.md).
// The key is a sealed secret; with it unset, Anthropic is off.
type anthropicConfig struct {
	APIKey   string `env:"ANTHROPIC_API_KEY"`
	BaseURL  string `env:"ANTHROPIC_BASE_URL"` // local stub servers only
	Model    string `env:"ANTHROPIC_MODEL" envDefault:"claude-haiku-5-5"`
	Effort   string `env:"ANTHROPIC_EFFORT" envDefault:"low"`
	Thinking string `env:"ANTHROPIC_THINKING" envDefault:"adaptive"`
	// Prices are USD per million tokens. The defaults are Claude Haiku
	// 5.5's for prompts of 100K tokens or fewer; cache reads are 0.1x
	// input and 5-minute cache writes 1.25x.
	PriceIn         float64 `env:"ANTHROPIC_PRICE_IN_PER_MTOK" envDefault:"0.10"`
	PriceOut        float64 `env:"ANTHROPIC_PRICE_OUT_PER_MTOK" envDefault:"0.50"`
	PriceCacheRead  float64 `env:"ANTHROPIC_PRICE_CACHE_READ_PER_MTOK" envDefault:"0.01"`
	PriceCacheWrite float64 `env:"ANTHROPIC_PRICE_CACHE_WRITE_PER_MTOK" envDefault:"0.125"`
}

// agentProviders builds every provider whose key is set, with its price.
func agentProviders(logger *slog.Logger) ([]llm.Provider, map[string]agent.Price, error) {
	var (
		providers []llm.Provider
		prices    = map[string]agent.Price{}
	)
	ac, err := config.Load[anthropicConfig]()
	if err != nil {
		return nil, nil, fmt.Errorf("anthropic config: %w", err)
	}
	if ac.APIKey != "" {
		p, err := messages.New(messages.Options{
			APIKey: ac.APIKey, BaseURL: ac.BaseURL, Model: ac.Model, Effort: ac.Effort, Thinking: ac.Thinking,
		})
		if err != nil {
			return nil, nil, err
		}
		providers = append(providers, p)
		prices[messages.ID] = agent.Price{Input: ac.PriceIn, Output: ac.PriceOut, CacheRead: ac.PriceCacheRead, CacheWrite: ac.PriceCacheWrite}
		logger.Info("agent provider on", "provider", messages.ID, "model", ac.Model, "effort", ac.Effort, "stub", ac.BaseURL != "")
	}
	return providers, prices, nil
}
