package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/xmapst/xslog"

	"github.com/xmapst/fancyindex/internal"
)

func init() {
	xslog.SetLevel(slog.LevelDebug)
}

func main() {
	configFile := flag.String("config", "fancyindex.yaml", "path to the YAML configuration file")
	flag.Parse()

	if err := run(*configFile); err != nil {
		slog.LogAttrs(context.Background(), slog.LevelError, "FancyIndex stopped", slog.Any("error", err))
		os.Exit(1)
	}
}

func run(configFile string) error {
	var conf internal.Config
	if err := conf.Load(configFile); err != nil {
		return err
	}

	handler, err := conf.Handler()
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              conf.Listen,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	listener, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		return err
	}
	slog.LogAttrs(ctx, slog.LevelInfo, "FancyIndex is listening", slog.String("address", listener.Addr().String()))
	shutdown := make(chan error, 1)
	go func() {
		<-ctx.Done()
		timeout, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		shutdown <- srv.Shutdown(timeout)
	}()
	if err := srv.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return <-shutdown
}
