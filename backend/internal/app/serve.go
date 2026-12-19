package app

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"time"

	"shield/internal/aircraft"
	"shield/internal/config"
	"shield/internal/features"
	"shield/internal/features/visitors"
	"shield/internal/fetch"
	"shield/internal/realtime"
	"shield/internal/server"
	"shield/internal/sources/adsblol"
)

func serve(ctx context.Context, cfg config.Base, logger *slog.Logger) error {
	c, err := open(ctx, cfg, logger)
	if err != nil {
		return err
	}
	defer c.Close()

	hub, err := realtime.Start(ctx, c.repos.Events, logger, realtime.Options{})
	if err != nil {
		return err
	}
	// Live flights: the API calls the feed itself, on demand, through a
	// cache (the worker never polls it). Its own client, so the 1 s gap
	// the hazard feeds share does not slow a viewport's cells.
	flightsHTTP := fetch.New(fetch.Options{
		UserAgent: c.userAgent(), Timeout: 8 * time.Second, MaxBody: 8 << 20, HostGap: 200 * time.Millisecond,
		Header: adsblol.KeyHeader(cfg.AircraftFeedKey),
	})
	if cfg.AircraftFeedPerDay < 0 {
		return fmt.Errorf("AIRCRAFT_FEED_PER_DAY must be 0 or more")
	}
	flightOpts := aircraft.Options{Logger: logger, Health: c.repos.Sources, SourceID: adsblol.ID, PerDay: cfg.AircraftFeedPerDay}
	logger.Info("flights feed", "key set", cfg.AircraftFeedKey != "", "per day", cfg.AircraftFeedPerDay)
	flights := aircraft.New(adsblol.New(flightsHTTP, cfg.AircraftFeedURL), flightOpts)
	if err := c.repos.Sources.Register(ctx, adsblol.Info(flights.TTL())); err != nil {
		return fmt.Errorf("register flights source: %w", err)
	}

	providers, prices, err := agentProviders(logger)
	if err != nil {
		return err
	}
	reg, err := c.newTools(flights)
	if err != nil {
		return err
	}
	ask, askLimits, err := c.newAgent(reg, providers, prices, logger)
	if err != nil {
		return err
	}

	health := server.NewHealth()
	server.AddDatabaseCheck(health, c.pool, logger)
	origins, err := cfg.Origins()
	if err != nil {
		return err
	}
	counter := visitors.NewCounter(c.repos.Visitors, origins, logger)
	srv, err := server.New(
		&server.Deps{Config: cfg, Logger: logger, Health: health, Visits: counter.Middleware()},
		features.All(features.Deps{
			Countries: c.repos.Countries, Changes: c.repos.Changes, Events: c.repos.Events, Fires: c.repos.Fires, Sources: c.repos.Sources,
			Stream: hub, Aircraft: flights, Bases: c.repos.Bases, Historic: c.repos.Historic,
			Agent: ask, AgentLimits: askLimits, Tools: reg, Version: cfg.Version(), RequestTimeout: cfg.RequestTimeout, Logger: logger,
			Visitors: counter, MetricsSecret: cfg.MetricsSecret,
			FrontLine: c.repos.FrontLine, FrontLineOn: cfg.FrontLineEnabled,
		}),
	)
	if err != nil {
		return err
	}
	// /metrics is on its own port, as in the worker: the public port sits
	// behind the ingress, and only the cluster's scraper may read metrics.
	opsCtx, stopOps := context.WithCancel(ctx)
	defer stopOps()
	opsErr := make(chan error, 1)
	go func() { opsErr <- listen(opsCtx, logger, newHTTPServer(cfg.MetricsPort, opsMux())) }()

	logger.Info("listening", append([]any{"port", cfg.Port, "metrics port", cfg.MetricsPort, "env", cfg.Environment}, cpuAttrs()...)...)
	apiErr := listen(ctx, logger, newHTTPServer(cfg.Port, srv.Handler))
	stopOps()
	if err := <-opsErr; err != nil && apiErr == nil {
		return err
	}
	return apiErr
}

// Routes lists every registered "METHOD /path", sorted. It builds the
// server without a database, so it runs anywhere (the spec test, CI).
func Routes(cfg config.Base) ([]string, error) {
	d := &server.Deps{Config: cfg, Logger: slog.New(slog.DiscardHandler), Health: server.NewHealth()}
	srv, err := server.New(d, features.All(features.Deps{}))
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, r := range srv.Echo.Router().Routes() {
		lines = append(lines, r.Method+" "+r.Path)
	}
	sort.Strings(lines)
	return lines, nil
}

func printRoutes(cfg config.Base) error {
	lines, err := Routes(cfg)
	if err != nil {
		return err
	}
	for _, l := range lines {
		if _, err := fmt.Fprintln(os.Stdout, l); err != nil {
			return err
		}
	}
	return nil
}
