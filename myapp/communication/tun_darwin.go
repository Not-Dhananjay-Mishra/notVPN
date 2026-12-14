package communication

import (
	"github.com/songgao/water"
)

func NewTunnel() (Tunnel, error) {
	return water.New(water.Config{
		DeviceType: water.TUN,
	})
}
