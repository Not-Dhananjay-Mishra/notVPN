package main

import (
	"fmt"
	"log"
	"server/api"
	"server/cmd"
	"server/communication"
	"time"
)

func main() {
	cfg := communication.GetConfig()
	defer cfg.Ifce.Close()
	defer cfg.Conn.Close()

	log.Printf("Interface Name: %s\n", cfg.TunnelName)
	err := cmd.StartServer(cfg.TunnelName)
	if err != nil {
		log.Fatal("Failed to start server:", err)
	}
	go communication.Reciver(cfg)
	go communication.ReadInTunnel(cfg)
	go communication.CleanInactiveClients(cfg, 10*time.Minute)

	fmt.Println("Reciver Started at :9434")
	api.Handler(cfg)
}
