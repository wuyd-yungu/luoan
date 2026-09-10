package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	svr := NewServer(":8080")

	err := svr.Start()
	if err != nil {
		log.Fatalf("gate start failed: %v", err)
	}
	log.Println("gate server started, listen on :8080")

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("shutdown gate server ...")

	err = svr.Stop()
	if err != nil {
		log.Printf("gate stop err: %v", err)
	}
	log.Println("gate server exit success")
}
