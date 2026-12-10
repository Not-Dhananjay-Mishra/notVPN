package communication

import (
	"log"
	"net"

	"github.com/songgao/water"
)

type Config struct {
	Ifce       *water.Interface
	TunnelName string
	Conn       *net.UDPConn
}

func GetConfig() *Config {
	ifce, err := water.New(water.Config{
		DeviceType: water.TUN,
	})
	if err != nil {
		log.Fatal(err)
	}

	address, err := net.ResolveUDPAddr(
		"udp",
		"129.212.226.226:9434",
	)
	if err != nil {
		log.Fatal(err)
	}

	conn, err := net.DialUDP("udp", nil, address)
	if err != nil {
		log.Fatal(err)
	}

	log.Println("Local UDP address:", conn.LocalAddr())
	log.Println("Server UDP address:", conn.RemoteAddr())

	return &Config{
		Ifce:       ifce,
		TunnelName: ifce.Name(),
		Conn:       conn,
	}
}

func SendPacket(packet []byte, cfg *Config) {
	n, err := cfg.Conn.Write(packet)
	if err != nil {
		log.Println("UDP write error:", err)
		return
	}

	log.Printf("Sent %d bytes to server", n)
}

func RecivePacket(cfg *Config) {
	buffer := make([]byte, 65535)

	for {
		n, err := cfg.Conn.Read(buffer)
		if err != nil {
			log.Println("UDP read error:", err)
			return
		}

		log.Printf("Received %d bytes from server", n)

		_, err = cfg.Ifce.Write(buffer[:n])
		if err != nil {
			log.Println("TUN write error:", err)
		}
	}
}

func ReadInTunnel(cfg *Config) {
	buffer := make([]byte, 65535)

	for {
		n, err := cfg.Ifce.Read(buffer)
		if err != nil {
			log.Println("TUN read error:", err)
			return
		}

		log.Printf("Captured %d bytes from TUN", n)

		SendPacket(buffer[:n], cfg)
	}
}
