package cmd

import (
	"log"
	"net/http"
)

// runREST запускает HTTP-сервер.
// TODO: заменить на Echo v4 (github.com/labstack/echo/v4), когда добавятся зависимости.
func runREST() {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	// Префикс /api/v1 — сюда модули будут регистрировать свои контроллеры.

	log.Println("starting REST server on :8080")
	if err := http.ListenAndServe(":8080", mux); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server stopped: %v", err)
	}
}
