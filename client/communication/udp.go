package communication

import (
	"fmt"
	"log"
	"net"

	"github.com/songgao/water"
)

type Config struct {
	Ifce       *water.Interface
	TunnelName string
}

func GetConfig() *Config {
	ifce, err := water.New(water.Config{
		DeviceType: water.TUN,
	})
	if err != nil {
		log.Fatal(err)
	}
	return &Config{
		Ifce:       ifce,
		TunnelName: ifce.Name(),
	}
}

func SendPacket(packet []byte) {
	conn, err := net.Dial("udp", "129.212.226.226:9434")
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()
	_, err = conn.Write(packet)
	if err != nil {
		log.Fatal(err)
	}

}

func RecivePacket(cfg *Config) {
	address, err := net.ResolveUDPAddr("udp", ":4637")
	if err != nil {
		log.Fatal(err)
	}

	conn, err := net.ListenUDP("udp", address)
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()

	buffer := make([]byte, 65535)
	for {
		n, _, err := conn.ReadFromUDP(buffer)
		if err != nil {
			fmt.Printf("Error: %v\n", err)
			continue
		}

		log.Println("Server response received")
		//fmt.Printf("Received %s from %s\n", string(buffer[:n]), addr)
		_, err = cfg.Ifce.Write(buffer[:n])
		if err != nil {
			log.Fatal(err)
		}
	}
}
