package app

import (
	"errors"
	"fmt"
	"log/slog"
	"math"

	"shield/internal/agent"
	"shield/internal/agent/chatcompletions"
	"shield/internal/agent/generatecontent"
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

// openaiConfig turns on OpenAI's Chat Completions API (ADR 40). Model ids
// and prices change too often for a default to be safe: with the key set,
// the model and every price are required.
type openaiConfig struct {
	APIKey          string `env:"OPENAI_API_KEY"`
	BaseURL         string `env:"OPENAI_BASE_URL"` // another compatible endpoint, or a local stub
	Model           string `env:"OPENAI_MODEL"`
	ReasoningEffort string `env:"OPENAI_REASONING_EFFORT"` // for reasoning models; unset sends none
	// Prices are USD per million tokens. Each input token is billed at one
	// rate: uncached, cached read, or cache write (1.25x input on GPT-5.6
	// and later, for the default 30-minute lifetime).
	PriceIn         *float64 `env:"OPENAI_PRICE_IN_PER_MTOK"`
	PriceOut        *float64 `env:"OPENAI_PRICE_OUT_PER_MTOK"`
	PriceCacheRead  *float64 `env:"OPENAI_PRICE_CACHE_READ_PER_MTOK"`
	PriceCacheWrite *float64 `env:"OPENAI_PRICE_CACHE_WRITE_PER_MTOK"`
}

func (c *openaiConfig) price() (agent.Price, error) {
	if c.Model == "" {
		return agent.Price{}, errors.New("OPENAI_MODEL is required with OPENAI_API_KEY")
	}
	if err := requirePrices("OPENAI_API_KEY", map[string]*float64{
		"OPENAI_PRICE_IN_PER_MTOK": c.PriceIn, "OPENAI_PRICE_OUT_PER_MTOK": c.PriceOut,
		"OPENAI_PRICE_CACHE_READ_PER_MTOK": c.PriceCacheRead, "OPENAI_PRICE_CACHE_WRITE_PER_MTOK": c.PriceCacheWrite,
	}); err != nil {
		return agent.Price{}, err
	}
	return agent.Price{Input: *c.PriceIn, Output: *c.PriceOut, CacheRead: *c.PriceCacheRead, CacheWrite: *c.PriceCacheWrite}, nil
}

// geminiConfig turns on the Gemini API (ADR 40). As with OpenAI, the model
// and every price are required with the key. The key must belong to a
// paid-tier project: the free tier lets Google use prompts.
type geminiConfig struct {
	APIKey  string `env:"GEMINI_API_KEY"`
	BaseURL string `env:"GEMINI_BASE_URL"` // local stub servers only
	Model   string `env:"GEMINI_MODEL"`
	// ThinkingLevel is sent only when set; Google advises medium or more
	// for tool use on Flash-Lite, whose default is minimal.
	ThinkingLevel string `env:"GEMINI_THINKING_LEVEL"`
	// Prices are USD per million tokens. Thinking is billed as output;
	// implicit caching bills cached reads and no writes.
	PriceIn        *float64 `env:"GEMINI_PRICE_IN_PER_MTOK"`
	PriceOut       *float64 `env:"GEMINI_PRICE_OUT_PER_MTOK"`
	PriceCacheRead *float64 `env:"GEMINI_PRICE_CACHE_READ_PER_MTOK"`
}

func (c *geminiConfig) price() (agent.Price, error) {
	if c.Model == "" {
		return agent.Price{}, errors.New("GEMINI_MODEL is required with GEMINI_API_KEY")
	}
	if err := requirePrices("GEMINI_API_KEY", map[string]*float64{
		"GEMINI_PRICE_IN_PER_MTOK": c.PriceIn, "GEMINI_PRICE_OUT_PER_MTOK": c.PriceOut, "GEMINI_PRICE_CACHE_READ_PER_MTOK": c.PriceCacheRead,
	}); err != nil {
		return agent.Price{}, err
	}
	return agent.Price{Input: *c.PriceIn, Output: *c.PriceOut, CacheRead: *c.PriceCacheRead}, nil
}

// requirePrices fails unless every price is set to a number, 0 or more.
func requirePrices(key string, prices map[string]*float64) error {
	for name, v := range prices {
		if v == nil || *v < 0 || math.IsNaN(*v) || math.IsInf(*v, 0) {
			return fmt.Errorf("%s is required with %s, 0 or more", name, key)
		}
	}
	return nil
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

	gc, err := config.Load[geminiConfig]()
	if err != nil {
		return nil, nil, fmt.Errorf("gemini config: %w", err)
	}
	if gc.APIKey != "" {
		price, err := gc.price()
		if err != nil {
			return nil, nil, err
		}
		p, err := generatecontent.New(generatecontent.Options{
			APIKey: gc.APIKey, BaseURL: gc.BaseURL, Model: gc.Model, ThinkingLevel: gc.ThinkingLevel,
		})
		if err != nil {
			return nil, nil, err
		}
		providers = append(providers, p)
		prices[generatecontent.ID] = price
		logger.Info("agent provider on", "provider", generatecontent.ID, "model", gc.Model, "thinking", gc.ThinkingLevel, "stub", gc.BaseURL != "")
	}

	oc, err := config.Load[openaiConfig]()
	if err != nil {
		return nil, nil, fmt.Errorf("openai config: %w", err)
	}
	if oc.APIKey != "" {
		price, err := oc.price()
		if err != nil {
			return nil, nil, err
		}
		p, err := chatcompletions.New(chatcompletions.Options{
			APIKey: oc.APIKey, BaseURL: oc.BaseURL, Model: oc.Model, ReasoningEffort: oc.ReasoningEffort,
		})
		if err != nil {
			return nil, nil, err
		}
		providers = append(providers, p)
		prices[chatcompletions.ID] = price
		logger.Info("agent provider on", "provider", chatcompletions.ID, "model", oc.Model, "effort", oc.ReasoningEffort, "base url set", oc.BaseURL != "")
	}
	return providers, prices, nil
}
