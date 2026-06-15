package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/cleor/cleor/internal/project"
)

func main() {
	port := flag.Int("port", 8080, "HTTP port")
	reviewDir := flag.String("review-dir", "review", "Review Center static files")
	projectsDir := flag.String("projects-dir", "projects", "Projects storage directory")
	quiet := flag.Bool("quiet", false, "Suppress startup log lines (used by serve.sh)")
	flag.Parse()

	wd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "cleor-review: %v\n", err)
		os.Exit(1)
	}

	reviewPath := filepath.Join(wd, *reviewDir)
	if _, err := os.Stat(reviewPath); err != nil {
		fmt.Fprintf(os.Stderr, "cleor-review: review dir not found: %s\n", reviewPath)
		os.Exit(1)
	}

	srv := project.NewServer(wd, reviewPath, *projectsDir)
	addr := fmt.Sprintf(":%d", *port)

	server := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	if !*quiet {
		fmt.Fprintf(os.Stderr, "listening on http://localhost%s/review/\n", addr)
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	errCh := make(chan error, 1)
	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			fmt.Fprintf(os.Stderr, "cleor-review: %v\n", err)
			os.Exit(1)
		}
	case sig := <-stop:
		if !*quiet {
			fmt.Fprintf(os.Stderr, "received %s, shutting down...\n", sig)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "cleor-review: shutdown: %v\n", err)
			os.Exit(1)
		}
	}
}
