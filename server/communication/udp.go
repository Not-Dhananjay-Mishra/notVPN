package communication

import (
	"log"
	"net"
	"sync"

	"github.com/songgao/water"
)

type Config struct {
	queue       chan []byte
	Ifce        *water.Interface
	TunnelName  string
	Conn        *net.UDPConn
	ReciverAddr *net.UDPAddr
	mu          sync.RWMutex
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
	buffer := make([]byte, 65535)

	for {
		n, addr, err := cfg.Conn.ReadFromUDP(buffer)
		if err != nil {
			log.Println(err)
			continue
		}

		cfg.mu.Lock()
		cfg.ReciverAddr = addr
		cfg.mu.Unlock()

		packet := make([]byte, n)
		copy(packet, buffer[:n])

		log.Printf(
			"Received %d bytes from %s",
			n, addr,
		)

		cfg.queue <- packet
	}
}

func SendResponse(packet []byte, cfg *Config) {
	cfg.mu.RLock()
	addr := cfg.ReciverAddr
	cfg.mu.RUnlock()

	if addr == nil {
		return
	}

	n, err := cfg.Conn.WriteToUDP(packet, addr)
	if err != nil {
		log.Println(err)
		return
	}

	log.Printf("Sent %d bytes to %s", n, addr)
}
