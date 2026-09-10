package main

import (
	"flag"
	"log"

	"luoan/internal/backend"
	"luoan/internal/chat"
)

var configPath = flag.String("config", "configs/chat/chat.yaml", "config file path")

func main() {
	flag.Parse()
	if err := backend.New(chat.New()).Run(*configPath); err != nil {
		log.Fatalf("chat server exit: %v", err)
	}
}
