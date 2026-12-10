package main

import (
	"client/communication"
	"log"
)

func main() {
	cfg := communication.GetConfig()

	defer cfg.Conn.Close()
	defer cfg.Ifce.Close()

	log.Println("Interface Name:", cfg.TunnelName)

	go communication.RecivePacket(cfg)

	communication.ReadInTunnel(cfg)
}
