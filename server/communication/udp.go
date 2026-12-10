package communication

import (
	"errors"
	"log"
	"net"
	"strconv"
	"sync"

	"github.com/songgao/water"
)

type Config struct {
	queue       chan []byte
	Ifce        *water.Interface
	TunnelName  string
	Conn        *net.UDPConn
	ReciverAddr map[string]*net.UDPAddr
	Mu          sync.RWMutex
}

func GeneratePrivateIP(cfg *Config) (string, error) {
	if len(cfg.ReciverAddr) == 0 {
		cfg.ReciverAddr["10.4.0.2"] = nil
		return "10.4.0.2", nil
	}
	for i := 2; i < 255; i++ {
		ip := "10.4.0." + strconv.Itoa(i)
		if _, exists := cfg.ReciverAddr[ip]; !exists {
			cfg.ReciverAddr[ip] = nil
			return ip, nil
		}
	}

	return "", errors.New("no available private IPs")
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
		queue:       make(chan []byte),
		Ifce:        ifce,
		TunnelName:  ifce.Name(),
		Conn:        conn,
		ReciverAddr: make(map[string]*net.UDPAddr),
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

		privateIp := net.IPv4(buffer[16], buffer[17], buffer[18], buffer[19]).String()

		packet := make([]byte, n)
		copy(packet, buffer[:n])

		log.Printf(
			"Received %d bytes from %s",
			n, addr,
		)

		if cfg.ReciverAddr[privateIp] == nil {
			cfg.Mu.Lock()
			cfg.ReciverAddr[privateIp] = addr
			cfg.Mu.Unlock()
		}

		cfg.queue <- packet
	}
}

func SendResponse(packet []byte, cfg *Config) {
	privateIp := net.IPv4(packet[16], packet[17], packet[18], packet[19]).String()
	cfg.Mu.RLock()
	addr := cfg.ReciverAddr[privateIp]
	cfg.Mu.RUnlock()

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
