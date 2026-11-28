package main

import (
	"bytes"
	"context"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/duck1201/monitor-de-usados/internal/storage"
)

func TestHelpPrintsUsage(t *testing.T) {
	var out bytes.Buffer
	if code := run(context.Background(), []string{"--help"}, &out, io.Discard); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if !strings.Contains(out.String(), "usados run") {
		t.Fatalf("usage missing commands:\n%s", out.String())
	}
}

func TestUnknownCommandFails(t *testing.T) {
	var errOut bytes.Buffer
	if code := run(context.Background(), []string{"nope"}, io.Discard, &errOut); code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errOut.String(), "comando desconhecido") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestNoArgsFails(t *testing.T) {
	if code := run(context.Background(), nil, io.Discard, io.Discard); code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
}

// The health command is what the container healthcheck runs, so it is
// exercised against a real serve loop over a real database.
func TestHealthAgainstRunningServer(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	db, err := storage.Open(ctx, filepath.Join(t.TempDir(), "usados.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})

	ln, err := listenLocal(t)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() { done <- serve(ctx, ln, db, log.New(io.Discard, "", 0)) }()

	var out bytes.Buffer
	if code := run(context.Background(), []string{"health", "--addr", ln.Addr().String()}, &out, io.Discard); code != 0 {
		t.Fatalf("health exit = %d", code)
	}
	if strings.TrimSpace(out.String()) != "ok" {
		t.Fatalf("health body = %q", out.String())
	}

	cancel()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("serve exit = %d", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve did not stop after cancel")
	}
}

func TestHealthReportsUnhealthyWhenDatabaseClosed(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	db, err := storage.Open(ctx, filepath.Join(t.TempDir(), "usados.db"))
	if err != nil {
		t.Fatal(err)
	}
	ln, err := listenLocal(t)
	if err != nil {
		t.Fatal(err)
	}
	go serve(ctx, ln, db, log.New(io.Discard, "", 0))
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	if code := run(context.Background(), []string{"health", "--addr", ln.Addr().String()}, io.Discard, io.Discard); code != 1 {
		t.Fatalf("health exit = %d, want 1", code)
	}
}

func TestHealthFailsWhenNothingListens(t *testing.T) {
	ln, err := listenLocal(t)
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	if code := run(context.Background(), []string{"health", "--addr", addr}, io.Discard, io.Discard); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
}

func listenLocal(t *testing.T) (net.Listener, error) {
	t.Helper()
	var lc net.ListenConfig
	return lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
}

func TestRunRequiresConfig(t *testing.T) {
	var errOut bytes.Buffer
	if code := run(context.Background(), []string{"run"}, io.Discard, &errOut); code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errOut.String(), "--config") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestRunRejectsInvalidConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("produtos: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("USADOS_DISCORD_WEBHOOK", "")
	var errOut bytes.Buffer
	if code := run(context.Background(), []string{"run", "--config", path}, io.Discard, &errOut); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "produtos") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}
