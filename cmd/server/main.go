package main

import (
	"log"
	"net/http"
	"os"

	"rate-limiter/internal/httpapi"
	"rate-limiter/internal/limiter"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	server := httpapi.NewServer(limiter.NewService())
	addr := ":" + port
	log.Printf("rate limiter listening on http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, server.Routes()))
}
