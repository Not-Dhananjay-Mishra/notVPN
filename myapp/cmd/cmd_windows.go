package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/netip"
	"os"
	"os/exec"
	"sync"
)

type Route struct {
	DestinationPrefix string
	InterfaceIndex    uint32
	NextHop           string
}

var (
	mu          sync.Mutex
	addedRoutes []Route
)

func powershell(script string, env ...string) ([]byte, error) {
	cmd := exec.Command(
		"powershell.exe",
		"-NoProfile",
		"-NonInteractive",
		"-Command",
		"$ErrorActionPreference = 'Stop'; "+script,
	)

	cmd.Env = append(os.Environ(), env...)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("%w: %s", err, output)
	}

	return output, nil
}

func StartClient(
	pvtIP string,
	pvtIPv6 string,
	tunnelName string,
	serverIP string,
) error {
	mu.Lock()
	defer mu.Unlock()

	if len(addedRoutes) != 0 {
		return errors.New("VPN routes already configured")
	}

	ip4, err := netip.ParseAddr(pvtIP)
	if err != nil || !ip4.Is4() {
		return errors.New("invalid private IPv4")
	}

	ip6, err := netip.ParseAddr(pvtIPv6)
	if err != nil || !ip6.Is6() || ip6.Is4In6() {
		return errors.New("invalid private IPv6")
	}

	server, err := netip.ParseAddr(serverIP)
	if err != nil || !server.Is4() {
		return errors.New("invalid server IPv4")
	}

	// Find the existing route before redirecting traffic.
	output, err := powershell(`
		$route = Find-NetRoute -RemoteIPAddress $env:VPN_SERVER |
			Where-Object { $_.DestinationPrefix } |
			Select-Object -First 1

		$tun = Get-NetIPInterface `+`-InterfaceAlias $env:VPN_TUN -AddressFamily IPv4

		if (!$route -or !$tun) {
			throw "Gateway or tunnel interface not found"
		}

		@{
			OriginalRoute = @{
				DestinationPrefix = $route.DestinationPrefix
				InterfaceIndex = $route.InterfaceIndex
				NextHop = $route.NextHop
			}
			TunnelIndex = $tun.InterfaceIndex
		} | ConvertTo-Json -Compress
	`,
		"VPN_SERVER="+server.String(),
		"VPN_TUN="+tunnelName,
	)

	if err != nil {
		return err
	}

	var info struct {
		OriginalRoute Route
		TunnelIndex   uint32
	}

	if err := json.Unmarshal(output, &info); err != nil {
		return err
	}

	if info.OriginalRoute.InterfaceIndex == info.TunnelIndex {
		return errors.New("server route already points to VPN")
	}

	routes := make([]Route, 0, 5)

	// Keep the UDP connection to the server outside the tunnel.
	hostPrefix := server.String() + "/32"

	if info.OriginalRoute.DestinationPrefix != hostPrefix {
		routes = append(routes, Route{
			DestinationPrefix: hostPrefix,
			InterfaceIndex:    info.OriginalRoute.InterfaceIndex,
			NextHop:           info.OriginalRoute.NextHop,
		})
	}

	// IPv4 and IPv6 split-default routes.
	for _, prefix := range []string{
		"0.0.0.0/1",
		"128.0.0.0/1",
		"::/1",
		"8000::/1",
	} {
		nextHop := "0.0.0.0"

		if prefix == "::/1" || prefix == "8000::/1" {
			nextHop = "::"
		}

		routes = append(routes, Route{
			DestinationPrefix: prefix,
			InterfaceIndex:    info.TunnelIndex,
			NextHop:           nextHop,
		})
	}

	routeJSON, err := json.Marshal(routes)
	if err != nil {
		return err
	}

	_, err = powershell(`
		$idx = [uint32]$env:VPN_INDEX
		$routes = ConvertFrom-Json -InputObject $env:VPN_ROUTES

		$createdRoutes = @()
		$createdIPs = @()

		try {
			Set-NetIPInterface -InterfaceIndex $idx -AddressFamily IPv4 -NlMtuBytes 1400 -PolicyStore ActiveStore

			Set-NetIPInterface -InterfaceIndex $idx -AddressFamily IPv6 -NlMtuBytes 1400 -PolicyStore ActiveStore

			$createdIPs += New-NetIPAddress -InterfaceIndex $idx -IPAddress $env:VPN_IPV4 -PrefixLength 24 -PolicyStore ActiveStore

			$createdIPs += New-NetIPAddress -InterfaceIndex $idx -IPAddress $env:VPN_IPV6 -PrefixLength 64 -PolicyStore ActiveStore

			foreach ($route in $routes) {
				$createdRoutes += New-NetRoute -DestinationPrefix $route.DestinationPrefix -InterfaceIndex $route.InterfaceIndex -NextHop $route.NextHop -RouteMetric 1 -PolicyStore ActiveStore
			}

			Set-DnsClientServerAddress -InterfaceIndex $idx -ServerAddresses @("1.1.1.1", "1.0.0.1")

		} catch {
			foreach ($route in $createdRoutes) {
				$route | Remove-NetRoute -Confirm:$false -ErrorAction SilentlyContinue
			}

			foreach ($ip in $createdIPs) {
				$ip | Remove-NetIPAddress -Confirm:$false -ErrorAction SilentlyContinue
			}

			throw
		}
	`,
		fmt.Sprintf("VPN_INDEX=%d", info.TunnelIndex),
		"VPN_IPV4="+ip4.String(),
		"VPN_IPV6="+ip6.String(),
		"VPN_ROUTES="+string(routeJSON),
	)

	if err != nil {
		return err
	}

	addedRoutes = routes

	return nil
}

func StopClient(
	pvtIP string,
	pvtIPv6 string,
	tunnelName string,
	serverIP string,
) {
	mu.Lock()
	defer mu.Unlock()

	if len(addedRoutes) == 0 {
		return
	}

	routeJSON, err := json.Marshal(addedRoutes)
	if err != nil {
		log.Println(err)
		return
	}

	_, err = powershell(`
		$routes = ConvertFrom-Json -InputObject $env:VPN_ROUTES

		for ($i = $routes.Count - 1; $i -ge 0; $i--) {
			$route = $routes[$i]

			Get-NetRoute -DestinationPrefix $route.DestinationPrefix -InterfaceIndex $route.InterfaceIndex -NextHop $route.NextHop -PolicyStore ActiveStore -ErrorAction SilentlyContinue |
				Remove-NetRoute -Confirm:$false
		}
	`, "VPN_ROUTES="+string(routeJSON))

	if err != nil {
		log.Println("Route cleanup error:", err)
		return
	}

	addedRoutes = nil
}
