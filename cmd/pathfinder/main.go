// Command pathfinder serves personal learning paths over HTTP.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Toms-Uluks/go-beyond-your-stack/internal/advisor"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/app"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/catalog"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/httpapi"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/importer"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/skillgraph"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/store"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/web"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "pathfinder:", err)
		os.Exit(1)
	}
}

func run() error {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	skillsPath := flag.String("skills", "skills.json", "path to the skill graph JSON")
	dataPath := flag.String("data", "pathfinder-data.json", "path to the profile data file")
	model := flag.String("model", advisor.DefaultModel, "Claude model for the agent")
	llmTimeout := flag.Duration("llm-timeout", 20*time.Second, "how long to wait for the LLM before falling back to rules")
	llmOff := flag.Bool("llm-off", false, "start with the LLM switched off (rules only)")
	demo := flag.Bool("demo", true, "show demo controls (move the clock forward to see missed days)")
	flag.Parse()

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))

	graph, err := skillgraph.LoadFile(*skillsPath)
	if err != nil {
		return err
	}
	log.Info("skill graph loaded", "skills", graph.Len(), "roots", len(graph.Roots()))

	cat, err := catalog.New(graph)
	if err != nil {
		return fmt.Errorf("catalog: %w", err)
	}
	profiles, err := store.Open(*dataPath)
	if err != nil {
		return err
	}

	// The API key comes from the environment only, never from flags or files in the repo.
	var llm advisor.Advisor
	if key := os.Getenv("ANTHROPIC_API_KEY"); key != "" {
		// ANTHROPIC_BASE_URL is optional: for a proxy or gateway in front of the API.
		llm = advisor.NewClaude(cat, advisor.ClaudeConfig{APIKey: key, Model: *model, BaseURL: os.Getenv("ANTHROPIC_BASE_URL")})
		log.Info("agent: Claude enabled", "model", *model, "timeout", *llmTimeout)
	} else {
		log.Warn("agent: ANTHROPIC_API_KEY not set, answering with rules only")
	}
	agent := advisor.NewFallback(llm, advisor.NewRules(cat), *llmTimeout, log)
	if *llmOff {
		agent.SetEnabled(false)
	}

	clock := &web.Clock{}
	svc := app.New(cat, profiles, agent, importer.NewFetcher())
	svc.SetClock(clock.Now)

	mux := http.NewServeMux()
	httpapi.New(svc, agent, log).Register(mux)
	ui, err := web.New(svc, agent, clock, *demo, log)
	if err != nil {
		return fmt.Errorf("templates: %w", err)
	}
	ui.Register(mux)

	srv := &http.Server{
		Addr:              *addr,
		Handler:           web.SameOrigin(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "url", "http://localhost"+*addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return <-errCh
}
