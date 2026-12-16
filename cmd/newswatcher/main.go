package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"newswatcher/internal/config"
	"newswatcher/internal/db"
	"newswatcher/internal/llm"
	"newswatcher/internal/pipeline"
	"newswatcher/internal/server"
	"newswatcher/web"
)

const version = "0.1.0-dev"

func main() {
	if err := runCLI(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "newswatcher: %v\n", err)
		os.Exit(1)
	}
}

func runCLI(args []string) error {
	if len(args) == 0 {
		printUsage()
		return errors.New("missing subcommand")
	}

	switch args[0] {
	case "run":
		return runPipelineCmd(args[1:])
	case "serve":
		return runServeCmd(args[1:])
	case "version", "-v", "--version":
		fmt.Println("newswatcher", version)
		return nil
	case "-h", "--help", "help":
		printUsage()
		return nil
	default:
		printUsage()
		return fmt.Errorf("unknown subcommand %q", args[0])
	}
}

func printUsage() {
	fmt.Fprintln(os.Stderr, `Usage: newswatcher <command> [flags]

Commands:
  run       Generate a daily edition via the configured LLM provider
  serve     Start the HTTP API and web UI server
  version   Print version information`)
}

func runPipelineCmd(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	configPath := fs.String("config", "config/config.jsonc", "Path to config.jsonc")
	profilePath := fs.String("profile", "config/profile.md", "Path to editorial profile.md")
	dbPath := fs.String("db", "data/newswatcher.db", "Path to SQLite database file")
	domain := fs.String("domain", "", "Domain ID to generate (defaults to config.default_domain)")
	date := fs.String("date", "", "Edition date YYYY-MM-DD (defaults to today in configured timezone)")
	topicFilter := fs.String("topic", "", "Optional comma-separated topic IDs to run (e.g. secu or ia,dev)")
	dryRun := fs.Bool("dry-run", false, "Generate and print briefing without persisting to SQLite")
	jsonOut := fs.Bool("json", false, "Print full RunResult as JSON")

	if err := fs.Parse(args); err != nil {
		return err
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	profile, err := config.LoadProfile(*profilePath)
	if err != nil {
		return err
	}

	provider, err := buildProvider(cfg)
	if err != nil {
		return err
	}

	var store *db.Store
	if !*dryRun {
		store, err = db.Open(*dbPath)
		if err != nil {
			return err
		}
		defer store.Close()
	} else if _, statErr := os.Stat(*dbPath); statErr == nil {
		// In dry-run mode, read recent titles if a DB already exists without mutating it.
		store, err = db.Open(*dbPath)
		if err != nil {
			return err
		}
		defer store.Close()
	}

	runner, err := pipeline.NewRunner(pipeline.RunnerOptions{
		Config:   cfg,
		Profile:  profile,
		Store:    store,
		Provider: provider,
		Logger:   logger,
	})
	if err != nil {
		return err
	}

	var topics []string
	if strings.TrimSpace(*topicFilter) != "" {
		for _, part := range strings.Split(*topicFilter, ",") {
			if t := strings.TrimSpace(part); t != "" {
				topics = append(topics, t)
			}
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	res, err := runner.Run(ctx, pipeline.RunOptions{
		Domain: *domain,
		Date:   *date,
		Topics: topics,
		DryRun: *dryRun,
	})
	if err != nil {
		return err
	}

	if *jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(res)
	}

	printRunSummary(res)
	return nil
}

func runServeCmd(args []string) error {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	configPath := flags.String("config", "config/config.jsonc", "Path to config.jsonc")
	dbPath := flags.String("db", "data/newswatcher.db", "Path to SQLite database file")
	listenOverride := flags.String("listen", "", "Override HTTP listen address (defaults to config.server.listen_addr)")
	staticDir := flags.String("static-dir", "", "Optional directory containing built SPA static files")

	if err := flags.Parse(args); err != nil {
		return err
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}

	staticFS := web.DistFS()
	if dir := strings.TrimSpace(*staticDir); dir != "" {
		info, err := os.Stat(dir)
		if err != nil {
			return fmt.Errorf("stat --static-dir %q: %w", dir, err)
		}
		if !info.IsDir() {
			return fmt.Errorf("--static-dir %q is not a directory", dir)
		}
		staticFS = os.DirFS(dir)
	}

	store, err := db.Open(*dbPath)
	if err != nil {
		return err
	}
	defer store.Close()

	srv, err := server.New(server.Options{
		Config:   cfg,
		Store:    store,
		StaticFS: staticFS,
		Logger:   logger,
	})
	if err != nil {
		return err
	}

	addr := cfg.Server.ListenAddr
	if override := strings.TrimSpace(*listenOverride); override != "" {
		addr = override
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return srv.ListenAndServe(ctx, addr)
}

func buildProvider(cfg *config.Config) (llm.Provider, error) {
	switch strings.ToLower(cfg.LLM.Provider) {
	case "gemini", "":
		apiKey, err := llm.ResolveGeminiAPIKey()
		if err != nil {
			return nil, err
		}
		return llm.NewGeminiProvider(llm.GeminiOptions{
			APIKey:        apiKey,
			ThinkingLevel: cfg.LLM.ThinkingLevel,
			HTTPClient:    &http.Client{Timeout: time.Duration(cfg.LLM.TimeoutSeconds) * time.Second},
		})
	default:
		return nil, fmt.Errorf("unsupported LLM provider %q", cfg.LLM.Provider)
	}
}

func printRunSummary(res *pipeline.RunResult) {
	mode := "saved"
	if res.DryRun {
		mode = "dry-run"
	}
	fmt.Printf("\n=== Newswatcher | %s | %s (%s, %s) ===\n", res.Domain, res.Date, res.Status, mode)
	if res.EditionID > 0 {
		fmt.Printf("Edition ID : %d\n", res.EditionID)
	}
	fmt.Printf("Model      : %s\n", res.ModelUsed)
	fmt.Printf("Stories    : %d | Raw sources: %d (resolve failures: %d)\n",
		len(res.Stories), res.RawItemsCount, res.URLResolveErrors)
	fmt.Printf("Tokens     : total=%d (prompt=%d, out=%d, thoughts=%d) | Search queries=%d | Duration=%s\n",
		res.Usage.TotalTokens, res.Usage.PromptTokens, res.Usage.CandidateTokens,
		res.Usage.ThoughtTokens, res.Usage.SearchQueries, res.Duration.Round(time.Millisecond))

	if len(res.Errors) > 0 {
		fmt.Println("\nWarnings:")
		for _, e := range res.Errors {
			fmt.Printf("  - %s\n", e)
		}
	}

	for _, tier := range []struct {
		key   string
		label string
	}{
		{"top", "L'essentiel (Top)"},
		{"standard", "À lire (Standard)"},
		{"brief", "En bref (Brief)"},
	} {
		printedHeader := false
		for _, st := range res.Stories {
			if st.Importance != tier.key {
				continue
			}
			if !printedHeader {
				fmt.Printf("\n--- %s ---\n", tier.label)
				printedHeader = true
			}
			fmt.Printf("[%s #%d] %s\n", st.Topic, st.Rank, st.Title)
			fmt.Printf("  %s\n", st.Hook)
			for _, src := range st.Sources {
				fmt.Printf("  -> %s (%s)\n", src.URL, src.Domain)
			}
		}
	}
}
