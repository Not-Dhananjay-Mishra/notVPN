package communication

import (
	"io"

	"golang.zx2c4.com/wireguard/tun"
)

type WindowsTunnel struct {
	device tun.Device
	name   string
}

func NewTunnel() (Tunnel, error) {
	device, err := tun.CreateTUN("notVPN", 1400)
	if err != nil {
		return nil, err
	}

	name, err := device.Name()
	if err != nil {
		device.Close()
		return nil, err
	}

	return &WindowsTunnel{
		device: device,
		name:   name,
	}, nil
}

func (t *WindowsTunnel) Read(buf []byte) (int, error) {
	sizes := make([]int, 1)

	n, err := t.device.Read(
		[][]byte{buf}, sizes, 0,
	)

	if n == 0 {
		return 0, err
	}

	return sizes[0], err
}

func (t *WindowsTunnel) Write(buf []byte) (int, error) {
	n, err := t.device.Write([][]byte{buf}, 0)

	if err != nil {
		return 0, err
	}

	if n != 1 {
		return 0, io.ErrShortWrite
	}

	return len(buf), nil
}

func (t *WindowsTunnel) Close() error {
	return t.device.Close()
}

func (t *WindowsTunnel) Name() string {
	return t.name
}
