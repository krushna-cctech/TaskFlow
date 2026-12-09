package main

import (
	"context"
	"errors"
	"flag"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-kit/log"

	"github.com/krushna-cctech/TaskFlow/endpoint"
	"github.com/krushna-cctech/TaskFlow/repository"
	"github.com/krushna-cctech/TaskFlow/service"
	"github.com/krushna-cctech/TaskFlow/transport"
)

func main() {
	// The port can be changed with: go run . -http.addr :9090
	httpAddr := flag.String("http.addr", ":8080", "HTTP listen address")
	flag.Parse()

	// One key=value log line per event, with time and source line.
	var logger log.Logger
	{
		logger = log.NewLogfmtLogger(os.Stderr)
		logger = log.With(logger, "ts", log.DefaultTimestampUTC)
		logger = log.With(logger, "caller", log.DefaultCaller)
	}

	// Wire the layers from the bottom up:
	// repositories -> service -> endpoints -> HTTP handler.
	svc := service.NewService(repository.NewBoardRepository(), repository.NewTaskRepository())
	endpoints := endpoint.MakeServerEndpoints(svc)
	handler := transport.MakeHTTPHandler(endpoints, log.With(logger, "component", "HTTP"))

	// Our own http.Server (instead of http.ListenAndServe) so we can set
	// timeouts and shut it down gracefully.
	server := &http.Server{
		Addr:              *httpAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// Run the server in the background; its error comes back on errs.
	errs := make(chan error, 1)
	go func() {
		_ = logger.Log("transport", "HTTP", "addr", *httpAddr)
		errs <- server.ListenAndServe()
	}()

	// Ctrl+C or a kill/docker stop arrives on stop.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	// Wait for whichever comes first.
	select {
	case err := <-errs:
		// The server could not start or crashed (e.g. port already in use).
		if !errors.Is(err, http.ErrServerClosed) {
			_ = logger.Log("exit", err)
			os.Exit(1)
		}
	case sig := <-stop:
		// Stop taking new requests and give running ones 10 s to finish.
		_ = logger.Log("signal", sig, "msg", "shutting down")
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			_ = logger.Log("shutdown", err)
		}
	}
}
