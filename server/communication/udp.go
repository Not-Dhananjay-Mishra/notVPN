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
	buffer := make([]byte, 65535)

	for {
		n, addr, err := cfg.Conn.ReadFromUDP(buffer)
		if err != nil {
			log.Println(err)
			continue
		}
		if n < 20 || buffer[0]>>4 != 4 {
			continue
		}
		token := string(buffer[:64])
		packet := make([]byte, n)
		copy(packet, buffer[64:n])

		log.Printf(
			"Received %d bytes from %s",
			n, addr,
		)

		srcPvt := net.IPv4(buffer[12], buffer[13], buffer[14], buffer[15]).String()

		cfg.Mu.Lock()
		log.Printf("Client IP: %s, Assigned Private IP: %s\n", addr.IP.String(), srcPvt)
		assigned, ok := cfg.ClientToPvt[addr.IP.String()]
		if !ok || assigned != srcPvt || cfg.ClientConfigs[addr.IP.String()].Token != token {
			cfg.Mu.Unlock()
			continue
		}

		if cfg.ReciverAddr[srcPvt] == nil && token == cfg.ClientConfigs[addr.IP.String()].Token {
			cfg.ReciverAddr[srcPvt] = addr
		} else {
			cfg.Mu.Unlock()
			continue
		}
		cfg.Mu.Unlock()

		_, err = cfg.Ifce.Write(packet)
		if err != nil {
			log.Println(err)
		}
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
