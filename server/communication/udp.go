package communication

import (
	"fmt"
	"log"
	"net"
	"sync"

	"github.com/songgao/water"
)

type Config struct {
	queue       chan ([]byte)
	Ifce        *water.Interface
	TunnelName  string
	Conn        *net.UDPConn
	ReciverAddr *net.UDPAddr
	mu          sync.Mutex
}

func GetConfig() *Config {
	ifce, err := water.New(water.Config{
		DeviceType: water.TUN,
	})
	if err != nil {
		log.Fatal(err)
	}
	address, err := net.ResolveUDPAddr("udp", ":9434")
	if err != nil {
		log.Fatal(err)
	}

	conn, err := net.ListenUDP("udp", address)
	if err != nil {
		log.Fatal(err)
	}

	return &Config{
		queue:      make(chan []byte),
		Ifce:       ifce,
		TunnelName: ifce.Name(),
		Conn:       conn,
	}
}

func Reciver(cfg *Config) {
	conn := cfg.Conn

	buffer := make([]byte, 1024)
	for {
		n, addr, err := conn.ReadFromUDP(buffer)

		if err != nil {
			fmt.Printf("Error: %v\n", err)
			continue
		}

		cfg.mu.Lock()
		cfg.ReciverAddr = addr
		cfg.mu.Unlock()

		log.Println("Client request received")
		//fmt.Printf("Received %s from %s\n", string(buffer[:n]), addr)
		cfg.queue <- buffer[:n]
	}
}

func SendResponse(packet []byte, cfg *Config) {
	conn := cfg.Conn
	if cfg.ReciverAddr == nil {
		return
	}
	_, err := conn.WriteToUDP(packet, cfg.ReciverAddr)
	if err != nil {
		log.Println(err)
	}
	defer conn.Close()
	_, err = conn.Write(packet)
	if err != nil {
		log.Println(err)
	}
}
