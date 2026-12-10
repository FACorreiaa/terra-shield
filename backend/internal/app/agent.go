package app

import (
	"fmt"
	"log/slog"
	"math"
	"time"

	"shield/internal/agent"
	"shield/internal/agent/llm"
	"shield/internal/agent/tools"
	"shield/internal/config"
	agentfeature "shield/internal/features/agent"
	aircraftfeature "shield/internal/features/aircraft"
)

// agentConfig is Ask's environment (ADR 40, docs/agent.md "Providers").
// Provider keys and models are in providers.go; with none set, Ask answers 503.
type agentConfig struct {
	DefaultProvider string   `env:"AGENT_DEFAULT_PROVIDER" envDefault:"anthropic"`
	FailoverOrder   []string `env:"AGENT_FAILOVER_ORDER" envDefault:"anthropic,gemini,openai"`
	MaxSteps        int      `env:"AGENT_MAX_STEPS" envDefault:"8"`
	// DailyBudgetUSD caps spend across every provider per UTC day; 0 means
	// no cap (the provider's own spend limit still holds).
	DailyBudgetUSD float64 `env:"AGENT_DAILY_BUDGET_USD" envDefault:"2"`
	TurnsPerHour   int     `env:"AGENT_TURNS_PER_HOUR" envDefault:"20"`
	TurnsPerDay    int     `env:"AGENT_TURNS_PER_DAY" envDefault:"60"`
}

const agentTurnTimeout = 90 * time.Second

// newTools is the one tool registry (ADR 40): Ask uses all of it, the MCP
// server its data tools.
func (c *container) newTools(flights aircraftfeature.Finder) (*tools.Registry, error) {
	return tools.NewRegistry(append(tools.DataTools(tools.Deps{
		Events: c.repos.Events, Countries: c.repos.Countries, Changes: c.repos.Changes, Fires: c.repos.Fires,
		Sources: c.repos.Sources, Aircraft: flights, Bases: c.repos.Bases, Historic: c.repos.Historic,
	}), tools.ActionTools()...)...)
}

// newAgent builds Ask on the registry. providers are the enabled ones
// (agentProviders); with none, Ask answers 503.
func (c *container) newAgent(reg *tools.Registry, providers []llm.Provider, prices map[string]agent.Price, logger *slog.Logger) (*agent.Service, agentfeature.Limits, error) {
	cfg, err := config.Load[agentConfig]()
	if err != nil {
		return nil, agentfeature.Limits{}, fmt.Errorf("agent config: %w", err)
	}
	if cfg.DailyBudgetUSD < 0 || math.IsNaN(cfg.DailyBudgetUSD) {
		return nil, agentfeature.Limits{}, fmt.Errorf("AGENT_DAILY_BUDGET_USD must be 0 or more")
	}
	svc, err := agent.New(providers, reg, c.repos.Agent, agent.Config{
		Default: cfg.DefaultProvider, Order: cfg.FailoverOrder, MaxSteps: cfg.MaxSteps, TurnTimeout: agentTurnTimeout,
		BudgetMicros: int64(math.Round(cfg.DailyBudgetUSD * 1e6)), Prices: prices,
	}, logger)
	if err != nil {
		return nil, agentfeature.Limits{}, err
	}
	limits := agentfeature.Limits{TurnsPerHour: cfg.TurnsPerHour, TurnsPerDay: cfg.TurnsPerDay, MaxSteps: cfg.MaxSteps, TurnTimeout: agentTurnTimeout}
	return svc, limits, nil
}
