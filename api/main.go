package main

import (
	"log/slog"
	"os"

	"example.com/gomarket/api/internal/apiserver"
)

func main() {
	if err := apiserver.Run(); err != nil {
		slog.Default().Error("api_stopped", "error", err)
		os.Exit(1)
	}
}
