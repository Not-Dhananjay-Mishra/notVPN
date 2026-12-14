package communication

import "log"

type Tunnel interface {
	Read([]byte) (int, error)
	Write([]byte) (int, error)
	Close() error
	Name() string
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

func WriteToTunnel(packet []byte, cfg *Config) {
	_, err := cfg.Ifce.Write(packet)
	if err != nil {
		log.Println("TUN write error:", err)
		return
	}
}
