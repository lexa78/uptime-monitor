package main

import (
	"log"
	"net/http"
	"os"
	"uptime-monitor/internal/handlers"
	"uptime-monitor/internal/storage"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	mainStorage := storage.NewStorage()

	mux := http.NewServeMux()
	mux.HandleFunc("/monitors", handlers.HandleMonitors(mainStorage))
	mux.HandleFunc("/monitors/", handlers.HandleMonitorByID(mainStorage))

	server := &http.Server{
		Addr:    ":" + port,
		Handler: mux,
	}
	log.Printf("Starting server on port %s", port)
	log.Fatal(server.ListenAndServe())
}
