package cmd

import (
	"fmt"
	"os/exec"
)

func run(name string, args ...string) error {
	output, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, output)
	}
	return nil
}

func StartServer(tunnelName string) error {
	cmds := [][]string{
		// IPv4 configuration
		{"ip", "addr", "replace", "10.4.0.1/24",
			"dev", tunnelName},

		{"ip", "link", "set", "dev", tunnelName,
			"mtu", "1400", "up"},

		// {"sysctl", "-w", "net.ipv4.ip_forward=1"},

		{"iptables", "-t", "nat", "-A", "POSTROUTING",
			"-s", "10.4.0.0/24", "-o", "eth0",
			"-j", "MASQUERADE"},

		{"iptables", "-A", "FORWARD",
			"-i", tunnelName, "-o", "eth0",
			"-s", "10.4.0.0/24", "-j", "ACCEPT"},

		{"iptables", "-A", "FORWARD",
			"-i", "eth0", "-o", tunnelName,
			"-d", "10.4.0.0/24",
			"-m", "conntrack",
			"--ctstate", "ESTABLISHED,RELATED",
			"-j", "ACCEPT"},
		// IPv6 configuration
		{"ip", "-6", "addr", "replace",
			"fd12:3456:789a::1/64", "dev", tunnelName},

		// {"sysctl", "-w", "net.ipv6.conf.all.forwarding=1"},

		{"ip6tables", "-t", "nat", "-A", "POSTROUTING",
			"-s", "fd12:3456:789a::/64",
			"-o", "eth0", "-j", "MASQUERADE"},
		{"ip6tables", "-A", "FORWARD",
			"-i", tunnelName, "-o", "eth0",
			"-s", "fd12:3456:789a::/64",
			"-j", "ACCEPT"},

		{"ip6tables", "-A", "FORWARD",
			"-i", "eth0", "-o", tunnelName,
			"-d", "fd12:3456:789a::/64",
			"-m", "conntrack",
			"--ctstate", "ESTABLISHED,RELATED",
			"-j", "ACCEPT"},
	}

	for _, cmd := range cmds {
		if err := run(cmd[0], cmd[1:]...); err != nil {
			return err
		}
	}

	return nil
}
