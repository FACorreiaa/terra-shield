package app

import (
	"io"
	"log/slog"
	"maps"
	"strings"
	"testing"

	"shield/internal/agent/chatcompletions"
	"shield/internal/agent/messages"
)

// Fake keys only: nothing here calls a provider.
func TestAgentProviders(t *testing.T) {
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	openai := map[string]string{
		"OPENAI_API_KEY": "test-key", "OPENAI_MODEL": "gpt-test",
		"OPENAI_PRICE_IN_PER_MTOK": "0.25", "OPENAI_PRICE_OUT_PER_MTOK": "2", "OPENAI_PRICE_CACHE_READ_PER_MTOK": "0.025",
		"OPENAI_PRICE_CACHE_WRITE_PER_MTOK": "0.3125",
	}
	for _, tc := range []struct {
		name    string
		env     map[string]string
		unset   []string
		want    string // provider ids, or the error's start
		wantErr bool
	}{
		{name: "none", want: ""},
		{name: "anthropic", env: map[string]string{"ANTHROPIC_API_KEY": "test-key"}, want: "anthropic"},
		{name: "openai", env: openai, want: "openai"},
		{name: "both", env: merge(openai, map[string]string{"ANTHROPIC_API_KEY": "test-key"}), want: "anthropic,openai"},
		{name: "openai without a model", env: openai, unset: []string{"OPENAI_MODEL"}, want: "OPENAI_MODEL", wantErr: true},
		{name: "openai without a price", env: openai, unset: []string{"OPENAI_PRICE_CACHE_READ_PER_MTOK"}, want: "OPENAI_PRICE_CACHE_READ_PER_MTOK", wantErr: true},
		{name: "openai without a cache-write price", env: openai, unset: []string{"OPENAI_PRICE_CACHE_WRITE_PER_MTOK"}, want: "OPENAI_PRICE_CACHE_WRITE_PER_MTOK", wantErr: true},
		{name: "openai with a negative price", env: merge(openai, map[string]string{"OPENAI_PRICE_OUT_PER_MTOK": "-1"}), want: "OPENAI_PRICE_OUT_PER_MTOK", wantErr: true},
		{name: "openai with a bad effort", env: merge(openai, map[string]string{"OPENAI_REASONING_EFFORT": "extreme"}), want: "chatcompletions: reasoning effort", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, k := range []string{
				"ANTHROPIC_API_KEY", "OPENAI_API_KEY", "OPENAI_MODEL", "OPENAI_BASE_URL", "OPENAI_REASONING_EFFORT",
				"OPENAI_PRICE_IN_PER_MTOK", "OPENAI_PRICE_OUT_PER_MTOK", "OPENAI_PRICE_CACHE_READ_PER_MTOK", "OPENAI_PRICE_CACHE_WRITE_PER_MTOK",
			} {
				t.Setenv(k, "")
			}
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			for _, k := range tc.unset {
				t.Setenv(k, "")
			}
			ps, prices, err := agentProviders(quiet)
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("err = %v, want one naming %s", err, tc.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var ids []string
			for _, p := range ps {
				ids = append(ids, p.ID())
				if _, ok := prices[p.ID()]; !ok {
					t.Errorf("%s has no price", p.ID())
				}
			}
			if got := strings.Join(ids, ","); got != tc.want {
				t.Errorf("providers = %q, want %q", got, tc.want)
			}
			if p, ok := prices[chatcompletions.ID]; ok && (p.Input != 0.25 || p.Output != 2 || p.CacheRead != 0.025 || p.CacheWrite != 0.3125) {
				t.Errorf("openai price = %+v", p)
			}
			if _, ok := prices[messages.ID]; ok && prices[messages.ID].Input != 0.10 {
				t.Errorf("anthropic price = %+v", prices[messages.ID])
			}
		})
	}
}

func merge(a, b map[string]string) map[string]string {
	out := maps.Clone(a)
	maps.Copy(out, b)
	return out
}
