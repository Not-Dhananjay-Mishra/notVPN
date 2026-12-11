package communication

import (
	"changeme/api"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"log"
	"net"
	"sync/atomic"

	"golang.org/x/crypto/chacha20poly1305"

	"github.com/songgao/water"
)

type Config struct {
	Ifce          *water.Interface
	TunnelName    string
	Conn          *net.UDPConn
	ServerIP      string
	PrivateIP     string
	Token         string
	EncryptionKey string
	Counter       atomic.Uint64
}

func GetConfig(serverIP string) *Config {
	if serverIP == "" {
		log.Println("SERVER_IP environment variable is not set")
	}
	privateIP, token := api.GetPrivateIP(serverIP)
	encryptionKey, err := api.GetEncryptionKey(serverIP, token)
	if err != nil {
		log.Println("Error getting encryption key:", err)
	}
	ifce, err := water.New(water.Config{
		DeviceType: water.TUN,
	})
	if err != nil {
		log.Println("Error creating TUN interface:", err)
	}

	address, err := net.ResolveUDPAddr(
		"udp",
		serverIP+":9434",
	)
	if err != nil {
		log.Println("Error resolving UDP address:", err)
	}

	conn, err := net.DialUDP("udp", nil, address)
	if err != nil {
		log.Println("Error dialing UDP:", err)
	}

	log.Println("Local UDP address:", conn.LocalAddr())
	log.Println("Server UDP address:", conn.RemoteAddr())

	return &Config{
		Ifce:          ifce,
		TunnelName:    ifce.Name(),
		Conn:          conn,
		ServerIP:      serverIP,
		PrivateIP:     privateIP,
		Token:         token,
		EncryptionKey: encryptionKey,
	}
}

const (
	HeaderSize      = 21
	TokenSize       = 16
	ProtocolVersion = 1
)

func EncryptPacket(packet []byte, token, keyHex string, counter uint32) ([]byte, error) {
	key, err := hex.DecodeString(keyHex)
	if err != nil {
		return nil, err
	}

	tokenBytes, err := hex.DecodeString(token)
	if err != nil || len(tokenBytes) != TokenSize {
		return nil, errors.New("invalid session ID")
	}

	aead, err := chacha20poly1305.New(key)
	if err != nil {
		return nil, err
	}

	header := make([]byte, HeaderSize)

	header[0] = ProtocolVersion

	copy(header[1:17], tokenBytes)

	binary.BigEndian.PutUint32(header[17:21], counter)

	var nonce [12]byte
	copy(nonce[8:], header[17:21])

	return aead.Seal(
		header,
		nonce[:],
		packet,
		header,
	), nil
}

func SendPacket(packet []byte, cfg *Config) {
	counter := cfg.Counter.Add(1)

	if counter >= 1<<32 {
		log.Println("Session expired: reconnect required")
		return
	}

	payload, err := EncryptPacket(
		packet,
		cfg.Token,
		cfg.EncryptionKey,
		uint32(counter),
	)

	if err != nil {
		log.Println("Encryption error:", err)
		return
	}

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
