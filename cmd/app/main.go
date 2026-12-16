package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"github.com/zondaf12/daily-newspaper/internal/env"

	_ "github.com/joho/godotenv/autoload"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	command := "serve"
	if len(os.Args) > 1 {
		command = os.Args[1]
	}

	var err error
	switch command {
	case "serve":
		err = serve()
	default:
		err = fmt.Errorf("unknown command %q, want serve", command)
	}

	if err != nil {
		slog.Error("command failed", "command", command, "err", err)
		os.Exit(1)
	}
}

func serve() error {
	address := ":" + env.String("PORT", "8080")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /up", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	slog.Info("serving", "address", address)
	return http.ListenAndServe(address, mux)
}
