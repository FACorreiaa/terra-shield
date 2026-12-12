// Command ask-stub stands in for Anthropic's Messages API with a scripted
// model, so the Ask panels can be built against a real Shield server with
// no key and no cost (ADR 40, docs/agent.md "Local development").
// Development only:
//
//	go run ./cmd/ask-stub                    # listens on 127.0.0.1:18092
//	ANTHROPIC_API_KEY=stub ANTHROPIC_BASE_URL=http://127.0.0.1:18092 ANTHROPIC_MODEL=ask-stub make run
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"shield/internal/agent/messages/stub"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:18092", "listen address")
	delay := flag.Duration("delay", 60*time.Millisecond, "pause between streamed words")
	flag.Parse()
	srv := &http.Server{Addr: *addr, Handler: stub.Handler(*delay), ReadHeaderTimeout: 5 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		// Open streams end when their clients do; give them a moment, then go.
		shutdown, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	log.Printf("Ask stub on http://%s (scripted, no model, no key)", *addr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
