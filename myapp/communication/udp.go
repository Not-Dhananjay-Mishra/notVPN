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

// Config holds the configuration for the VPN connection.
type Config struct {
	// Ifce is the TUN interface used for the VPN connection.
	Ifce       *water.Interface
	TunnelName string
	Conn       *net.UDPConn
	// ServerIP is the public IP address of the server.
	ServerIP      string
	PrivateIP     string
	PrivateIPv6   string
	Token         string
	EncryptionKey string
	// Counter is a monotonically increasing counter used for packet encryption.
	Counter atomic.Uint64
	Window  *ReplayWindow
	// DataInBytes is a channel used to track the number of bytes sent and received.
	DataInBytes chan int
}

func GetConfig(serverIP string) *Config {
	if serverIP == "" {
		log.Println("SERVER_IP environment variable is not set")
	}
	privateIP, token, encryptionKey, privateIPv6 := api.GetPrivateIP(serverIP)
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
	log.Println("Private IPv6 address:", privateIPv6)
	log.Println("Private IPv4 address:", privateIP)

	return &Config{
		Ifce:          ifce,
		TunnelName:    ifce.Name(),
		Conn:          conn,
		ServerIP:      serverIP,
		PrivateIP:     privateIP,
		PrivateIPv6:   privateIPv6,
		Token:         token,
		EncryptionKey: encryptionKey,
		Window: &ReplayWindow{
			Highest: 0,
			Bitmap:  [4]uint64{0, 0, 0, 0},
		},
		DataInBytes: make(chan int, 300),
	}
}

const (
	HeaderSize      = 25
	TokenSize       = 16
	ProtocolVersion = 1
)

func EncryptPacket(packet []byte, token, keyHex string, counter uint32, typeOfService uint32) ([]byte, error) {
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
	binary.BigEndian.PutUint32(header[21:25], typeOfService)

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
		0, // typeOfService is currently set to 0; can be modified as needed
	)

	if err != nil {
		log.Println("Encryption error:", err)
		return
	}

	n, err := cfg.Conn.Write(payload)
	if err != nil {
		log.Println("UDP write error:", err)
	}
	log.Printf("Sent %d bytes to server", n)
	cfg.DataInBytes <- -n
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
		_, counter, typeOfService, token, payload, err := Split(buffer[:n], cfg)
		if err != nil {
			log.Println("split error:", err)
		}

		_ = typeOfService // Currently unused, but can be used for future enhancements

		if token != cfg.Token {
			log.Println("Invalid token received, ignoring packet")
			continue
		}

		if cfg.Window.IsReplay(counter) {
			log.Println("Replay attack detected, ignoring packet")
			continue
		}

		n, err = cfg.Ifce.Write(payload)
		if err != nil {
			log.Println("TUN write error:", err)
		}

		log.Printf("Forwarded %d bytes from server to TUN", n)
		cfg.DataInBytes <- n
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

	var nonce [12]byte
	nonce[0] = 1

	copy(nonce[8:], header[17:21])

	return aead.Open(
		nil,
		nonce[:],
		ciphertext,
		header,
	)
}

func Split(data []byte, cfg *Config) (int, uint32, uint32, string, []byte, error) {
	if len(data) < HeaderSize+chacha20poly1305.Overhead {
		return 0, 0, 0, "", nil, errors.New("data too short")
	}

	version := int(data[0])
	typeOfService := binary.BigEndian.Uint32(data[21:25])

	if version != ProtocolVersion {
		return 0, 0, 0, "", nil, errors.New("unsupported version")
	}

	// Convert 16 raw bytes into the 32-character hex map key.
	token := hex.EncodeToString(data[1:17])
	counterVal := binary.BigEndian.Uint32(data[17:21])

	if cfg.Token != token {
		return 0, 0, 0, "", nil, errors.New("invalid session")
	}

	key := cfg.EncryptionKey

	payload, err := DecryptPacket(data, key)
	if err != nil {
		return 0, 0, 0, "", nil, err
	}

	return version, counterVal, typeOfService, token, payload, nil
}
