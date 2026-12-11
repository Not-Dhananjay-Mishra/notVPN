package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

// ServerLocation describes the approximate public-IP location of a VPN server.
type ServerLocation struct {
	IP          string  `json:"ip"`
	Country     string  `json:"country"`
	CountryCode string  `json:"country_code"`
	City        string  `json:"city"`
	Region      string  `json:"region"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
}

// GetActiveServerIP lets the UI recover the actual configured server after reload.
func (g *VPNService) GetActiveServerIP() string {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.cfg == nil {
		return ""
	}
	return g.cfg.ServerIP
}

// GetServerLocation queries a fixed, HTTPS public-IP geolocation endpoint.
// It is independent of the VPN session and never terminates the application.
func (g *VPNService) GetServerLocation(serverIP string) (ServerLocation, error) {
	ip, err := netip.ParseAddr(strings.TrimSpace(serverIP))
	if err != nil || !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsPrivate() ||
		ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return ServerLocation{}, fmt.Errorf("a public IPv4 address is required")
	}

	client := &http.Client{Timeout: 5 * time.Second}

	// The host is fixed; only a validated numeric IPv4 is appended.
	resp, err := client.Get("https://ipwho.is/" + ip.String())
	if err != nil {
		return ServerLocation{}, fmt.Errorf("location lookup failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ServerLocation{}, fmt.Errorf("location provider returned HTTP %d", resp.StatusCode)
	}

	var result struct {
		Success     bool     `json:"success"`
		Message     string   `json:"message"`
		Country     string   `json:"country"`
		CountryCode string   `json:"country_code"`
		City        string   `json:"city"`
		Region      string   `json:"region"`
		Latitude    *float64 `json:"latitude"`
		Longitude   *float64 `json:"longitude"`
	}

	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil {
		return ServerLocation{}, fmt.Errorf("invalid location response: %w", err)
	}
	if !result.Success {
		return ServerLocation{}, fmt.Errorf("location unavailable: %s", result.Message)
	}
	if result.Latitude == nil || result.Longitude == nil ||
		*result.Latitude < -90 || *result.Latitude > 90 ||
		*result.Longitude < -180 || *result.Longitude > 180 {
		return ServerLocation{}, fmt.Errorf("location provider returned invalid coordinates")
	}

	return ServerLocation{
		IP:          ip.String(),
		Country:     result.Country,
		CountryCode: result.CountryCode,
		City:        result.City,
		Region:      result.Region,
		Latitude:    *result.Latitude,
		Longitude:   *result.Longitude,
	}, nil
}
