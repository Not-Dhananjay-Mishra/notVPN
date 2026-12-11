package communication

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"net"
	"strconv"
	"sync"

	"golang.org/x/crypto/chacha20poly1305"

	"github.com/songgao/water"
)

type ClientConfig struct {
	EncryptionSalt string
	PrivateIP      string
	PublicIP       string
	Token          string
}

type Config struct {
	Ifce          *water.Interface
	TunnelName    string
	Conn          *net.UDPConn
	ReciverAddr   map[string]*net.UDPAddr
	ClientToPvt   map[string]string
	ClientConfigs map[string]*ClientConfig

	Mu sync.RWMutex
}

func GetToken(clientIP string, privateIP string) string {
	var token [16]byte
	rand.Read(token[:])

	return hex.EncodeToString(token[:])
}

func generateSalt() string {
	var salt [32]byte
	rand.Read(salt[:])

	return hex.EncodeToString(salt[:])
}

const (
	HeaderSize      = 21
	TokenSize       = 16
	ProtocolVersion = 1
)

func DecryptPacket(packet []byte, keyHex string) ([]byte, error) {
	if len(packet) < HeaderSize+chacha20poly1305.Overhead {
		return nil, errors.New("invalid packet size")
	}

	key, err := hex.DecodeString(keyHex)
	if err != nil {
		return nil, err
	}

	aead, err := chacha20poly1305.New(key)
	if err != nil {
		return nil, err
	}

	header := packet[:HeaderSize]
	ciphertext := packet[HeaderSize:]

	// 8 zero bytes + 4-byte packet counter.
	var nonce [12]byte
	copy(nonce[8:], header[17:21])

	return aead.Open(
		nil,
		nonce[:],
		ciphertext,
		header,
	)
}

func Split(data []byte, cfg *Config) (int, string, []byte, error) {
	if len(data) < HeaderSize+chacha20poly1305.Overhead {
		return 0, "", nil, errors.New("data too short")
	}

	version := int(data[0])

	if version != ProtocolVersion {
		return 0, "", nil, errors.New("unsupported version")
	}

	// Convert 16 raw bytes into the 32-character hex map key.
	token := hex.EncodeToString(data[1:17])

	cfg.Mu.RLock()

	client, exists := cfg.ClientConfigs[token]

	if !exists || client == nil {
		cfg.Mu.RUnlock()
		return 0, "", nil, errors.New("invalid session")
	}

	key := client.EncryptionSalt

	cfg.Mu.RUnlock()

	payload, err := DecryptPacket(data, key)
	if err != nil {
		return 0, "", nil, err
	}

	return version, token, payload, nil
}

func GeneratePrivateIP(cfg *Config, Clientip string) (string, string, error) {
	log.Printf("Clinet IP: %s Requested", Clientip)
	if len(cfg.ReciverAddr) == 0 {
		cfg.ReciverAddr["10.4.0.2"] = nil
		cfg.ClientToPvt[Clientip] = "10.4.0.2"
		salt := generateSalt()
		tkn := GetToken(Clientip, "10.4.0.2")
		config := &ClientConfig{
			PrivateIP:      "10.4.0.2",
			PublicIP:       Clientip,
			Token:          tkn,
			EncryptionSalt: salt,
		}
		cfg.ClientConfigs[tkn] = config
		return "10.4.0.2", tkn, nil
	}

	for i := 2; i < 255; i++ {
		ip := "10.4.0." + strconv.Itoa(i)
		if _, exists := cfg.ReciverAddr[ip]; !exists {
			cfg.ReciverAddr[ip] = nil
			cfg.ClientToPvt[Clientip] = ip
			tkn := GetToken(Clientip, ip)
			salt := generateSalt()
			config := &ClientConfig{
				PrivateIP:      ip,
				PublicIP:       Clientip,
				Token:          tkn,
				EncryptionSalt: salt,
			}
			cfg.ClientConfigs[tkn] = config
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
			return
		}

		if n == 1 {
			cfg.Conn.WriteToUDP(buffer[:n], addr)
			continue
		}

		if n < HeaderSize+chacha20poly1305.Overhead+20 {
			continue
		}
		_, token, packet, err := Split(buffer[:n], cfg)
		if err != nil {
			log.Println("Error splitting packet:", err)
			continue
		}

		// TODO: Add support for IPv6 packets
		if packet[0]>>4 != 4 {
			continue
		}

		srcPvt := net.IP(packet[12:16]).String()

		cfg.Mu.Lock()

		client, exists := cfg.ClientConfigs[token]

		if !exists || client == nil || client.PrivateIP != srcPvt {
			cfg.Mu.Unlock()
			continue
		}

		cfg.ReciverAddr[srcPvt] = addr

		cfg.Mu.Unlock()

		_, err = cfg.Ifce.Write(packet)
		if err != nil {
			log.Println("TUN write error:", err)
			continue
		}

		// log.Printf("Forwarded %d bytes from %s", len(packet), srcPvt)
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

	_, err := cfg.Conn.WriteToUDP(packet, addr)
	if err != nil {
		log.Println(err)
		return
	}

	// log.Printf("Sent %d bytes to %s", n, addr)
}
