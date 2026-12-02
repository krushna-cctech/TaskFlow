package transport

import (
	"log/slog"
	"net/http"

	"github.com/gorilla/mux"
	"github.com/krushna-cctech/TaskFlow/internal/endpoints"
	"github.com/krushna-cctech/TaskFlow/internal/middleware"
	"github.com/krushna-cctech/TaskFlow/internal/service"
)

func NewHandler(svc *service.Service, logger *slog.Logger) http.Handler {
	if svc == nil {
		panic("transport: service must not be nil")
	}
	if logger == nil {
		logger = slog.Default()
	}

	router := mux.NewRouter()
	endpoints.RegisterRoutes(router, svc, logger)

	var handler http.Handler = router
	handler = middleware.Recovery(logger)(handler)
	handler = middleware.Logging(logger)(handler)
	handler = middleware.RequestID(handler)
	return handler
}
