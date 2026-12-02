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
	httpAddr := flag.String("http.addr", ":8080", "HTTP listen address")
	flag.Parse()

	var logger log.Logger
	{
		logger = log.NewLogfmtLogger(os.Stderr)
		logger = log.With(logger, "ts", log.DefaultTimestampUTC)
		logger = log.With(logger, "caller", log.DefaultCaller)
	}

	svc := service.NewService(repository.NewTaskRepository())
	endpoints := endpoint.MakeServerEndpoints(svc)
	handler := transport.MakeHTTPHandler(endpoints, log.With(logger, "component", "HTTP"))

	server := &http.Server{
		Addr:              *httpAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errs := make(chan error, 1)
	go func() {
		_ = logger.Log("transport", "HTTP", "addr", *httpAddr)
		errs <- server.ListenAndServe()
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errs:
		if !errors.Is(err, http.ErrServerClosed) {
			_ = logger.Log("exit", err)
			os.Exit(1)
		}
	case sig := <-stop:
		_ = logger.Log("signal", sig, "msg", "shutting down")
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			_ = logger.Log("shutdown", err)
		}
	}
}
