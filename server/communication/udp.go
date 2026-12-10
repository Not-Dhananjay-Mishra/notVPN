package communication

import (
	"fmt"
	"log"
	"net"
)

type Config struct {
	queue chan ([]byte)
}

func GetConfig() *Config {
	return &Config{
		queue: make(chan []byte),
	}
}

func Reciver(cfg *Config) {
	address, err := net.ResolveUDPAddr("udp", ":9434")
	if err != nil {
		log.Fatal(err)
	}

	conn, err := net.ListenUDP("udp", address)
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()

	buffer := make([]byte, 1024)
	for {
		n, addr, err := conn.ReadFromUDP(buffer)
		if err != nil {
			fmt.Printf("Error: %v\n", err)
			continue
		}

		fmt.Printf("Received %s from %s\n", string(buffer[:n]), addr)
		cfg.queue <- buffer[:n]
	}
}

func SendResponse(packet []byte) {
	conn, err := net.Dial("udp", "localhost:4637")
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()
	_, err = conn.Write(packet)
	if err != nil {
		log.Fatal(err)
	}
}
