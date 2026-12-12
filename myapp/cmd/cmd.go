package cmd

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

func run(name string, args ...string) error {
	output, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, output)
	}
	return nil
}

func GetGateway() (string, error) {
	output, err := exec.Command(
		"/sbin/route", "-n", "get", "default",
	).Output()

	if err != nil {
		return "", err
	}

	for _, line := range strings.Split(string(output), "\n") {
		fields := strings.Fields(line)

		if len(fields) >= 2 && fields[0] == "gateway:" {
			return fields[1], nil
		}
	}

	return "", errors.New("gateway not found")
}

func StartClient(pvtIP string, pvtIPv6 string, tunnelName string, serverIP string) error {
	if err := run("ifconfig", tunnelName,
		"inet", pvtIP, "10.4.0.1",
		"mtu", "1400", "up"); err != nil {
		return err
	}

	if err := run("ifconfig", tunnelName,
		"inet6", pvtIPv6,
		"prefixlen", "64", "alias"); err != nil {
		return err
	}

	gateway, err := GetGateway()
	if err != nil {
		return err
	}

	routes := [][]string{
		{"-host", serverIP, gateway},
		{"-net", "0.0.0.0/1", "-interface", tunnelName},
		{"-net", "128.0.0.0/1", "-interface", tunnelName},
		{"-inet6", "::/1", "-interface", tunnelName},
		{"-inet6", "8000::/1", "-interface", tunnelName},
	}

	for i, args := range routes {
		if err := run("route", append(
			[]string{"-n", "add"}, args...)...); err != nil {

			for j := i - 1; j >= 0; j-- {
				run("route", "-n", "delete",
					routes[j][0], routes[j][1])
			}

			return err
		}
	}

	return nil
}

func StopClient(pvtIP string, pvtIPv6 string, tunnelName string, serverIP string) {
	run("route", "-n", "delete", "-net", "0.0.0.0/1")
	run("route", "-n", "delete", "-net", "128.0.0.0/1")
	run("route", "-n", "delete", "-host", serverIP)
	run("route", "-n", "delete", "-inet6", "::/1")
	run("route", "-n", "delete", "-inet6", "8000::/1")
}
