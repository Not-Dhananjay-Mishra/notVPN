package communication

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"log"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/chacha20poly1305"

	"github.com/songgao/water"
)

type ClientConfig struct {
	EncryptionSalt string
	PrivateIP      string
	PrivateIPv6    string
	PublicIP       string
	Token          string
	Counter        atomic.Uint64
	LastSeen       time.Time
	Window         *ReplayWindow
}

type Config struct {
	Ifce           *water.Interface
	TunnelName     string
	Conn           *net.UDPConn
	ReciverAddr    map[string]*net.UDPAddr  // PvtIP to UDPAddr mapping
	ClientToPvt    map[string]string        // Client IP to PvtIP mapping
	ClientConfigs  map[string]*ClientConfig // Token to ClientConfig mapping
	PvtIPToToken   map[string]string        // PvtIP to Token mapping
	PvtIPv6ToToken map[string]string        // PvtIPv6 to Token mapping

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
	HeaderSize      = 25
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

// Split the packet into its components: version, counter, typeOfService, token, and payload.
// version: 1 byte
// token: 16 bytes
// counter: 4 bytes
// typeOfService: 4 bytes
// payload: variable length
// Auth tag: 16 bytes (added by AEAD)
func Split(data []byte, cfg *Config) (int, uint32, uint32, string, []byte, error) {
	if len(data) < HeaderSize+chacha20poly1305.Overhead {
		return 0, 0, 0, "", nil, errors.New("data too short")
	}

	version := int(data[0])

	if version != ProtocolVersion {
		return 0, 0, 0, "", nil, errors.New("unsupported version")
	}

	// Convert 16 raw bytes into the 32-character hex map key.
	token := hex.EncodeToString(data[1:17])

	cfg.Mu.RLock()

	client, exists := cfg.ClientConfigs[token]

	if !exists || client == nil {
		cfg.Mu.RUnlock()
		return 0, 0, 0, "", nil, errors.New("invalid session")
	}

	key := client.EncryptionSalt
	counterVal := binary.BigEndian.Uint32(data[17:21])
	typeOfService := binary.BigEndian.Uint32(data[21:25])

	cfg.Mu.RUnlock()

	payload, err := DecryptPacket(data, key)
	if err != nil {
		return 0, 0, 0, "", nil, err
	}

	return version, counterVal, typeOfService, token, payload, nil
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
		Ifce:           ifce,
		TunnelName:     ifce.Name(),
		Conn:           conn,
		ReciverAddr:    make(map[string]*net.UDPAddr),
		ClientToPvt:    make(map[string]string),
		ClientConfigs:  make(map[string]*ClientConfig),
		PvtIPToToken:   make(map[string]string),
		PvtIPv6ToToken: make(map[string]string),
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
		_, counter, typeOfService, token, packet, err := Split(buffer[:n], cfg)
		if err != nil {
			log.Println("Error splitting packet:", err)
			continue
		}

		_ = typeOfService // Currently unused, but can be used for future enhancements

		_, srcPvt, _, err := GetSourceAndDestinationIPs(packet)
		// fmt.Println("Version:", version, "Source Private IP:", srcPvt, "Destination Address:", destAddr)
		if err != nil {
			log.Println("Error getting source and destination IPs:", err)
			continue
		}

		cfg.Mu.Lock()

		client, exists := cfg.ClientConfigs[token]

		if client.Window.IsReplay(counter) {
			cfg.Mu.Unlock()
			log.Println("Replay attack detected for token:", token, "counter:", counter, "source private IP:", srcPvt)
			continue
		}

		if !exists || client == nil || (client.PrivateIP != srcPvt && client.PrivateIPv6 != srcPvt) {
			cfg.Mu.Unlock()
			continue
		}

		cfg.ReciverAddr[client.PrivateIP] = addr
		cfg.ReciverAddr[client.PrivateIPv6] = addr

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
	version, _, destPvt, err := GetSourceAndDestinationIPs(packet)
	if err != nil {
		log.Println("Error getting source and destination IPs:", err)
		return
	}

	cfg.Mu.RLock()

	addr := cfg.ReciverAddr[destPvt]
	var token string

	switch version {
	case 4:
		token = cfg.PvtIPToToken[destPvt]
	case 6:
		token = cfg.PvtIPv6ToToken[destPvt]
	default:
		cfg.Mu.RUnlock()
		log.Println("Unsupported IP version:", version)
		return
	}

	if token == "" {
		cfg.Mu.RUnlock()
		log.Println("No token found for destination IP:", destPvt)
		return
	}

	client, exists := cfg.ClientConfigs[token]
	if !exists || client == nil {
		cfg.Mu.RUnlock()
		log.Println("No client config found for token:", token)
		return
	}

	if addr == nil {
		cfg.Mu.RUnlock()
		return
	}

	counter := client.Counter.Add(1)

	if counter >= 1<<32 {
		cfg.Mu.RUnlock()
		log.Println("Session expired:", destPvt, "reconnect required")
		return
	}

	key := client.EncryptionSalt

	cfg.Mu.RUnlock()

	encPacket, err := EncryptPacket(
		packet,
		token,
		key,
		uint32(counter),
		0, // typeOfService is currently set to 0; can be modified as needed
	)

	if err != nil {
		log.Println("Encryption error:", err)
		return
	}

	if _, err := cfg.Conn.WriteToUDP(encPacket, addr); err != nil {
		log.Println("UDP write error:", err)
	}
	cfg.Mu.Lock()
	client.LastSeen = time.Now()
	cfg.Mu.Unlock()
}
