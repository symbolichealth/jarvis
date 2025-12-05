package main

import (
	"log"

	"github.com/joho/godotenv"
	jarvis "github.com/symbolichealth/jarvis/backend"
)

func main() {
	// Load environment variables from .env file
	if err := godotenv.Load(); err != nil {
		log.Printf("Warning: Error loading .env file: %v", err)
	}

	log.Println("Starting Jarvis web server...")

	server := jarvis.NewServer()
	if err := server.StartServer("7070"); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
