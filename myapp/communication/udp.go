package communication

import (
	"changeme/api"
	"log"
	"net"

	"github.com/songgao/water"
)

type Config struct {
	Ifce       *water.Interface
	TunnelName string
	Conn       *net.UDPConn
	ServerIP   string
	PrivateIP  string
	Token      string
}

func GetConfig(serverIP string) *Config {

	if serverIP == "" {
		log.Printf("SERVER_IP environment variable is not set")
	}
	privateIP, token := api.GetPrivateIP(serverIP)
	ifce, err := water.New(water.Config{
		DeviceType: water.TUN,
	})
	if err != nil {
		log.Printf("Error creating TUN interface: %v", err)
	}

	address, err := net.ResolveUDPAddr(
		"udp",
		serverIP+":9434",
	)
	if err != nil {
		log.Printf("Error resolving UDP address: %v", err)
	}

	conn, err := net.DialUDP("udp", nil, address)
	if err != nil {
		log.Printf("Error dialing UDP: %v", err)
	}

	log.Println("Local UDP address:", conn.LocalAddr())
	log.Println("Server UDP address:", conn.RemoteAddr())

	return &Config{
		Ifce:       ifce,
		TunnelName: ifce.Name(),
		Conn:       conn,
		ServerIP:   serverIP,
		PrivateIP:  privateIP,
		Token:      token,
	}
}

func SendPacket(packet []byte, cfg *Config) {
	payload := make([]byte, len(cfg.Token)+len(packet))

	copy(payload, cfg.Token)
	copy(payload[len(cfg.Token):], packet)

	if _, err := cfg.Conn.Write(payload); err != nil {
		log.Println("UDP write error:", err)
	}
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
