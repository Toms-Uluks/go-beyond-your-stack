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

	"github.com/Toms-Uluks/go-beyond-your-stack/internal/httpapi"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/skillgraph"
	"github.com/Toms-Uluks/go-beyond-your-stack/internal/store"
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
	flag.Parse()

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))

	graph, err := skillgraph.LoadFile(*skillsPath)
	if err != nil {
		return err
	}
	log.Info("skill graph loaded", "skills", graph.Len(), "roots", len(graph.Roots()))

	profiles, err := store.Open(*dataPath)
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           httpapi.New(graph, profiles, log).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", *addr)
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
