package main

import (
	"client/cmd"
	"client/communication"
	"log"
)

func main() {
	cfg := communication.GetConfig()

	defer cfg.Conn.Close()
	defer cfg.Ifce.Close()

	log.Println("Interface Name:", cfg.TunnelName)
	log.Println("Server IP:", cfg.ServerIP)
	log.Println("Private IP:", cfg.PrivateIP)

	err := cmd.StartClient(cfg.PrivateIP, cfg.TunnelName, cfg.ServerIP)
	if err != nil {
		log.Fatal("Failed to start client:", err)
	}

	defer cmd.StopClient(cfg.PrivateIP, cfg.TunnelName, cfg.ServerIP)

	go communication.RecivePacket(cfg)

	communication.ReadInTunnel(cfg)
}
