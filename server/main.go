package main

import (
	"fmt"
	"log"
	"server/communication"
)

func main() {
	cfg := communication.GetConfig()
	defer cfg.Ifce.Close()
	defer cfg.Conn.Close()

	log.Printf("Interface Name: %s\n", cfg.TunnelName)

	go communication.Reciver(cfg)
	go communication.ReadInTunnel(cfg)
	fmt.Println("Reciver Started at :9434")
	communication.Process(cfg)
}
