package communication

import (
	"log"
	"time"
)

func CleanInactiveClients(cfg *Config, timeout time.Duration) {
	if timeout <= 0 {
		return
	}

	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		now := time.Now()

		cfg.Mu.Lock()

		for tkn, client := range cfg.ClientConfigs {
			if now.Sub(client.LastSeen) <= timeout {
				continue
			}

			log.Printf("Removing inactive client: %s", client.PrivateIP)

			delete(cfg.ClientConfigs, tkn)
			delete(cfg.PvtIPToToken, client.PrivateIP)
			delete(cfg.PvtIPv6ToToken, client.PrivateIPv6)
			delete(cfg.ReciverAddr, client.PrivateIP)
			delete(cfg.ReciverAddr, client.PrivateIPv6)

			if cfg.ClientToPvt[client.PublicIP] == client.PrivateIP {
				delete(cfg.ClientToPvt, client.PublicIP)
			}
		}

		cfg.Mu.Unlock()
	}
}
