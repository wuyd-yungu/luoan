package main

import (
	"flag"
	"log"

	"luoan/internal/backend"
	"luoan/internal/battle"
)

var configPath = flag.String("config", "configs/battle/battle.yaml", "config file path")

func main() {
	flag.Parse()
	if err := backend.New(battle.New()).Run(*configPath); err != nil {
		log.Fatalf("battle server exit: %v", err)
	}
}
