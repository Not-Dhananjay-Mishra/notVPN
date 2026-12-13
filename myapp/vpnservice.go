package main

import (
	"changeme/api"
	"changeme/cmd"
	"changeme/communication"
	"log"
	"net"
	"sync"
	"time"
)

type VPNService struct {
	cfg          *communication.Config
	mu           sync.Mutex
	wg           sync.WaitGroup
	dataTransfer *communication.DataTransfer
}

func (g *VPNService) Start(serverIP string) string {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.cfg != nil {
		return "VPN is already running"
	}

	cfg := communication.GetConfig(serverIP)

	if cfg.PrivateIP == "" {
		cfg.Conn.Close()
		cfg.Ifce.Close()
		return "Failed to obtain private IP"
	}

	// Configure TUN interface and routing table.
	err := cmd.StartClient(
		cfg.PrivateIP,
		cfg.PrivateIPv6,
		cfg.TunnelName,
		cfg.ServerIP,
	)

	if err != nil {
		cfg.Conn.Close()
		cfg.Ifce.Close()

		api.DeletePrivateIP(
			cfg.ServerIP,
			cfg.PrivateIP,
			cfg.Token,
		)

		return "Failed to start VPN: " + err.Error()
	}
	g.dataTransfer = &communication.DataTransfer{
		OutBytes: 0,
		InBytes:  0,
	}

	g.cfg = cfg
	g.wg.Add(3)

	go func() {
		defer g.wg.Done()
		defer log.Println("Data transfer logger stopped")

		log.Println("Data transfer logger started")
		communication.CountInOutBoundBytes(g.dataTransfer, cfg)
	}()

	go func() {
		defer g.wg.Done()
		defer log.Println("UDP receiver stopped")

		log.Println("UDP receiver started")
		communication.RecivePacket(cfg)
	}()

	go func() {
		defer g.wg.Done()
		defer log.Println("TUN reader stopped")

		log.Println("TUN reader started")
		communication.ReadInTunnel(cfg)
	}()

	return "VPN connected successfully"
}

func (g *VPNService) Stop() string {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.cfg == nil {
		return "VPN is not running"
	}

	cfg := g.cfg

	cmd.StopClient(
		cfg.PrivateIP,
		cfg.PrivateIPv6,
		cfg.TunnelName,
		cfg.ServerIP,
	)

	cfg.Conn.Close()
	cfg.Ifce.Close()
	close(cfg.DataInBytes)

	g.wg.Wait()

	api.DeletePrivateIP(
		cfg.ServerIP,
		cfg.PrivateIP,
		cfg.Token,
	)

	g.cfg = nil

	return "VPN disconnected successfully"
}

func (g *VPNService) IsRunning() bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	return g.cfg != nil
}

func (g *VPNService) GetPrivateIP() string {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.cfg == nil {
		return ""
	}

	return g.cfg.PrivateIP
}

func (g *VPNService) GetPrivateIPv6() string {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.cfg == nil {
		return ""
	}

	return g.cfg.PrivateIPv6
}

func (g *VPNService) PingInMS(serverIP string) int {
	address := net.JoinHostPort(serverIP, "9434")

	conn, err := net.DialTimeout("udp", address, 2*time.Second)
	if err != nil {
		return -1
	}
	defer conn.Close()

	err = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if err != nil {
		return -1
	}

	packet := []byte{0x01}
	buffer := make([]byte, 1)

	start := time.Now()

	_, err = conn.Write(packet)
	if err != nil {
		return -1
	}

	n, err := conn.Read(buffer)
	if err != nil || n != 1 || buffer[0] != packet[0] {
		return -1
	}

	return int(time.Since(start).Milliseconds()) / 2
}

func (g *VPNService) GetDataTransfer() (uint64, uint64) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.cfg == nil || g.dataTransfer == nil {
		return 0, 0
	}
	return g.dataTransfer.Snapshot()
}
