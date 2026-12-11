package communication

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"net"
	"strconv"
	"sync"

	"github.com/songgao/water"
)

type ClientConfig struct {
	PrivateIP string
	PublicIP  string
	Token     string
}

type Config struct {
	Ifce          *water.Interface
	TunnelName    string
	Conn          *net.UDPConn
	ReciverAddr   map[string]*net.UDPAddr
	ClientToPvt   map[string]string
	ClientConfigs map[string]*ClientConfig
	Mu            sync.RWMutex
}

func GetToken(clientIP string, privateIP string) string {
	var token [32]byte
	rand.Read(token[:])

	return hex.EncodeToString(token[:])
}

func GeneratePrivateIP(cfg *Config, Clientip string) (string, string, error) {
	log.Printf("Clinet IP: %s Requested", Clientip)
	if len(cfg.ReciverAddr) == 0 {
		cfg.ReciverAddr["10.4.0.2"] = nil
		cfg.ClientToPvt[Clientip] = "10.4.0.2"
		tkn := GetToken(Clientip, "10.4.0.2")
		config := &ClientConfig{
			PrivateIP: "10.4.0.2",
			PublicIP:  Clientip,
			Token:     tkn,
		}
		cfg.ClientConfigs[Clientip] = config
		return "10.4.0.2", tkn, nil
	}
	if pvt, ok := cfg.ClientToPvt[Clientip]; ok {
		return pvt, cfg.ClientConfigs[Clientip].Token, nil
	}
	for i := 2; i < 255; i++ {
		ip := "10.4.0." + strconv.Itoa(i)
		if _, exists := cfg.ReciverAddr[ip]; !exists {
			cfg.ReciverAddr[ip] = nil
			cfg.ClientToPvt[Clientip] = ip
			tkn := GetToken(Clientip, ip)
			config := &ClientConfig{
				PrivateIP: ip,
				PublicIP:  Clientip,
				Token:     tkn,
			}
			cfg.ClientConfigs[Clientip] = config
			return ip, tkn, nil
		}
	}

	return "", "", errors.New("no available private IPs")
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
		Ifce:          ifce,
		TunnelName:    ifce.Name(),
		Conn:          conn,
		ReciverAddr:   make(map[string]*net.UDPAddr),
		ClientToPvt:   make(map[string]string),
		ClientConfigs: make(map[string]*ClientConfig),
	}
}

func Reciver(cfg *Config) {
	const TokenSize = 64

	buffer := make([]byte, 65535)

	for {
		n, addr, err := cfg.Conn.ReadFromUDP(buffer)
		if err != nil {
			log.Println(err)
			return
		}
		if n < TokenSize+20 {
			continue
		}

		token := string(buffer[:TokenSize])
		packet := buffer[TokenSize:n]

		if packet[0]>>4 != 4 {
			continue
		}

		srcPvt := net.IP(packet[12:16]).String()
		clientIP := addr.IP.String()

		cfg.Mu.Lock()

		assigned, exists := cfg.ClientToPvt[clientIP]
		client, clientExists := cfg.ClientConfigs[clientIP]

		if !exists || !clientExists ||
			assigned != srcPvt || client.Token != token {

			cfg.Mu.Unlock()
			log.Println("Unauthorized packet from:", addr)
			continue
		}
		cfg.ReciverAddr[srcPvt] = addr

		cfg.Mu.Unlock()

		_, err = cfg.Ifce.Write(packet)
		if err != nil {
			log.Println("TUN write error:", err)
			continue
		}

		log.Printf("Forwarded %d bytes from %s", len(packet), srcPvt)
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
