package main

import (
	"client/communication"
	"log"
)

func main() {
	cfg := communication.GetConfig()
	defer cfg.Ifce.Close()

	log.Printf("Interface Name: %s\n", cfg.TunnelName)

	go communication.RecivePacket(cfg)

	packet := make([]byte, 2000)
	for {
		n, err := cfg.Ifce.Read(packet)
		if err != nil {
			log.Fatal(err)
		}

		log.Println("Packet received")
		//log.Printf("Packet Received: % x\n", packet[:n])

		communication.SendPacket(packet[:n])
	}
}
