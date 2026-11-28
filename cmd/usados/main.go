// Command usados watches used-hardware listings and alerts on good deals.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/duck1201/monitor-de-usados/internal/config"
	"github.com/duck1201/monitor-de-usados/internal/crawler"
	"github.com/duck1201/monitor-de-usados/internal/domain/hardware"
	"github.com/duck1201/monitor-de-usados/internal/notify/discord"
	"github.com/duck1201/monitor-de-usados/internal/rules"
	"github.com/duck1201/monitor-de-usados/internal/scheduler"
	"github.com/duck1201/monitor-de-usados/internal/source/olx"
	"github.com/duck1201/monitor-de-usados/internal/storage"
)

const usage = `usados: avisa quando aparece bom negócio em hardware usado.

Uso:
  usados run    --config config.yaml [--health-addr endereço]
  usados health [--addr endereço]
  usados help

Comandos:
  run     modo arquivo: lê o config.yaml, roda o radar de cada produto e
          alerta no webhook do Discord; serve o /health até receber SIGINT
          ou SIGTERM. O webhook pode vir da variável USADOS_DISCORD_WEBHOOK
  health  consulta o /health de um processo em execução; sai com 0 se ele
          responde ok, para o healthcheck do contêiner
`

const defaultHealthAddr = "127.0.0.1:8484"

func main() { os.Exit(mainCode()) }

// mainCode exists so the deferred signal cleanup runs before os.Exit.
func mainCode() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return run(ctx, os.Args[1:], os.Stdout, os.Stderr)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	case "run":
		return cmdRun(ctx, args[1:], stderr)
	case "health":
		return cmdHealth(ctx, args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "comando desconhecido: %q\n\n%s", args[0], usage)
		return 2
	}
}

func cmdRun(ctx context.Context, args []string, stderr io.Writer) int {
	fl := flag.NewFlagSet("run", flag.ContinueOnError)
	fl.SetOutput(stderr)
	cfgPath := fl.String("config", "", "caminho do config.yaml (modo arquivo)")
	healthAddr := fl.String("health-addr", defaultHealthAddr, "endereço local do /health")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	logger := log.New(stderr, "", log.LstdFlags)
	if *cfgPath == "" {
		logger.Printf("erro: falta --config; o modo bot ainda não existe (etapa 3)")
		return 2
	}
	cfg, err := config.Load(*cfgPath, nil)
	if err != nil {
		logger.Printf("erro: %v", err)
		return 1
	}

	db, err := storage.Open(ctx, cfg.Database)
	if err != nil {
		logger.Printf("erro: %v", err)
		return 1
	}
	defer func() {
		if err := db.Close(); err != nil {
			logger.Printf("erro: fechar banco: %v", err)
		}
	}()

	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", *healthAddr)
	if err != nil {
		logger.Printf("erro: escutar %s: %v", *healthAddr, err)
		return 1
	}
	sched, err := newScheduler(cfg, db, logger)
	if err != nil {
		logger.Printf("erro: %v", err)
		return 1
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		sched.Run(ctx, cfg.Products)
	}()
	noun := "produtos"
	if len(cfg.Products) == 1 {
		noun = "produto"
	}
	logger.Printf("modo arquivo: %d %s, banco %s", len(cfg.Products), noun, cfg.Database)
	code := serve(ctx, ln, db, logger)
	cancel()
	<-done
	return code
}

func newScheduler(cfg config.Config, db *storage.DB, logger *log.Logger) (*scheduler.Scheduler, error) {
	c, err := crawler.New(crawler.Config{Store: db, Logger: logger})
	if err != nil {
		return nil, err
	}
	hook, err := discord.New(cfg.Webhook, nil)
	if err != nil {
		return nil, err
	}
	return &scheduler.Scheduler{
		Source:    olx.Name,
		Reader:    olx.New(c),
		Store:     db,
		Notifier:  hook,
		Evaluator: rules.Evaluator{Domain: hardware.Domain{}},
		Warnings:  hardware.Warnings,
		Logger:    logger,
	}, nil
}

func serve(ctx context.Context, ln net.Listener, db *storage.DB, logger *log.Logger) int {
	srv := &http.Server{Handler: healthHandler(db), ReadHeaderTimeout: 5 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	logger.Printf("no ar; /health em http://%s/health", ln.Addr())

	select {
	case <-ctx.Done():
		logger.Printf("encerrando")
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			logger.Printf("erro: servidor do /health: %v", err)
			return 1
		}
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Printf("erro: encerrar /health: %v", err)
		return 1
	}
	return 0
}

func healthHandler(db *storage.DB) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		if err := db.Ping(r.Context()); err != nil {
			http.Error(w, "banco não responde: "+err.Error(), http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintln(w, "ok")
	})
	return mux
}

func cmdHealth(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("health", flag.ContinueOnError)
	fl.SetOutput(stderr)
	addr := fl.String("addr", defaultHealthAddr, "endereço do /health")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+*addr+"/health", nil)
	if err != nil {
		fmt.Fprintf(stderr, "erro: %v\n", err)
		return 1
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Fprintf(stderr, "fora do ar: %v\n", err)
		return 1
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(stderr, "não saudável (%d): %s", resp.StatusCode, body)
		return 1
	}
	fmt.Fprintf(stdout, "%s", body)
	return 0
}
