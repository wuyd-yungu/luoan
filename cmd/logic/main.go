package main

import (
	"flag"
	"log"

	"luoan/internal/backend"
	"luoan/internal/logic"
)

var configPath = flag.String("config", "configs/logic/logic.yaml", "config file path")

func main() {
	flag.Parse()
	if err := backend.New(logic.New()).Run(*configPath); err != nil {
		log.Fatalf("logic server exit: %v", err)
	}
}
