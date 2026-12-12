package communication

import (
	"errors"
	"fmt"
	"log"
	"net"
	"strconv"
	"sync/atomic"
	"time"
)

func GeneratePrivateIPv6(privateIP string) (string, error) {
	ip := net.ParseIP(privateIP).To4()

	if ip == nil {
		return "", errors.New("invalid IPv4 address")
	}

	if ip[0] != 10 || ip[1] != 4 || ip[2] != 0 ||
		ip[3] < 2 || ip[3] > 254 {
		return "", errors.New("invalid client IP")
	}

	return fmt.Sprintf("fd12:3456:789a::%x", ip[3]), nil
}

// GeneratePrivateIP generates a unique private IP address for a client based on its public IP address.
// Returns: (PrivateIPv4, Token, PrivateIPv6, error)
func GeneratePrivateIP(cfg *Config, Clientip string) (string, string, string, error) {
	log.Printf("Clinet IP: %s Requested", Clientip)
	if len(cfg.ReciverAddr) == 0 {
		cfg.ReciverAddr["10.4.0.2"] = nil
		cfg.ClientToPvt[Clientip] = "10.4.0.2"

		salt := generateSalt()
		tkn := GetToken(Clientip, "10.4.0.2")
		ipv6, _ := GeneratePrivateIPv6("10.4.0.2")

		config := &ClientConfig{
			PrivateIP:      "10.4.0.2",
			PrivateIPv6:    ipv6,
			PublicIP:       Clientip,
			Token:          tkn,
			EncryptionSalt: salt,
			Counter:        atomic.Uint64{},
			LastSeen:       time.Now(),
			Window:         &ReplayWindow{Highest: 0, Bitmap: [4]uint64{0, 0, 0, 0}},
		}

		cfg.ClientConfigs[tkn] = config
		cfg.PvtIPToToken["10.4.0.2"] = tkn
		cfg.PvtIPv6ToToken[ipv6] = tkn

		return "10.4.0.2", tkn, ipv6, nil
	}

	for i := 2; i < 255; i++ {
		ip := "10.4.0." + strconv.Itoa(i)
		if _, exists := cfg.ReciverAddr[ip]; !exists {
			cfg.ReciverAddr[ip] = nil
			cfg.ClientToPvt[Clientip] = ip

			tkn := GetToken(Clientip, ip)
			salt := generateSalt()
			ipv6, _ := GeneratePrivateIPv6(ip)

			config := &ClientConfig{
				PrivateIP:      ip,
				PublicIP:       Clientip,
				Token:          tkn,
				EncryptionSalt: salt,
				Counter:        atomic.Uint64{},
				PrivateIPv6:    ipv6,
				LastSeen:       time.Now(),
				Window:         &ReplayWindow{Highest: 0, Bitmap: [4]uint64{0, 0, 0, 0}},
			}
			cfg.ClientConfigs[tkn] = config
			cfg.PvtIPToToken[ip] = tkn
			cfg.PvtIPv6ToToken[ipv6] = tkn
			return ip, tkn, ipv6, nil
		}
	}

	return "", "", "", errors.New("no available private IPs")
}

func GetSourceAndDestinationIPs(packet []byte) (int, string, string, error) {
	if len(packet) < 20 {
		return -1, "", "", errors.New("packet too short to extract IPs")
	}
	switch packet[0] >> 4 {
	case 4:
		srcIP := net.IP(packet[12:16]).String()
		dstIP := net.IP(packet[16:20]).String()
		return 4, srcIP, dstIP, nil
	case 6:
		if len(packet) < 40 {
			return -1, "", "", errors.New("packet too short to extract IPv6 addresses")
		}
		srcIP := net.IP(packet[8:24]).String()
		dstIP := net.IP(packet[24:40]).String()
		return 6, srcIP, dstIP, nil
	default:
		return -1, "", "", errors.New("unknown IP version")
	}
}
