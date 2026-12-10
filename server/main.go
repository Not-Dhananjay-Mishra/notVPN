package main

import (
	"fmt"
	"log"
	"server/api"
	"server/cmd"
	"server/communication"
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
	go api.Handler(cfg)

	fmt.Println("Reciver Started at :9434")
	communication.Process(cfg)
}
