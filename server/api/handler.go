package api

import (
	"log"
	"net"
	"server/communication"

	"github.com/nottechdm/notnet/pkg/notnet"
)

type PrivateIPResponse struct {
	PrivateIP     string `json:"private_ip"`
	PrivateIPv6   string `json:"private_ipv6"`
	Token         string `json:"token"`
	EncryptionKey string `json:"encryption_key"`
}

func Handler(cfg *communication.Config) {
	app := notnet.New(nil)
	app.Use(notnet.Logger())
	app.Use(notnet.Recovery())

	app.GET("/ping", func(req *notnet.Request, res *notnet.Response) error {
		return res.String(200, "pong")
	})

	app.GET("/private-ip", func(req *notnet.Request, res *notnet.Response) error {
		host, _, err := net.SplitHostPort(req.HTTPRequest.RemoteAddr)
		if err != nil {
			host = req.HTTPRequest.RemoteAddr
		}
		clientip := host
		cfg.Mu.Lock()
		ip, tkn, ipv6, err := communication.GeneratePrivateIP(cfg, clientip)
		defer cfg.Mu.Unlock()
		if err != nil {
			return res.JSON(400, map[string]string{"error": err.Error()})
		}

		return res.JSON(200, PrivateIPResponse{
			PrivateIP:     ip,
			Token:         tkn,
			EncryptionKey: cfg.ClientConfigs[tkn].EncryptionSalt,
			PrivateIPv6:   ipv6,
		})
	})

	app.DELETE("/disconnect", func(req *notnet.Request, res *notnet.Response) error {
		privateIP := req.Query("private_ip")
		tkn := req.Query("token")
		encryptionKey := req.Query("encryption_key")

		if privateIP == "" || tkn == "" || encryptionKey == "" {
			return res.JSON(400, map[string]string{"error": "private_ip, token, and encryption_key query parameters are required"})
		}
		host, _, err := net.SplitHostPort(req.HTTPRequest.RemoteAddr)
		if err != nil {
			host = req.HTTPRequest.RemoteAddr
		}
		ip := host

		if privateIP == "" {
			return res.JSON(400, map[string]string{"error": "private_ip query parameter is required"})
		}

		cfg.Mu.Lock()
		defer cfg.Mu.Unlock()
		if clientConfig, exists := cfg.ClientConfigs[tkn]; !exists || clientConfig.EncryptionSalt != encryptionKey {
			return res.JSON(401, map[string]string{"error": "unauthorized"})
		}

		if clientConfig, exists := cfg.ClientConfigs[tkn]; !exists || clientConfig.Token != tkn {
			return res.JSON(401, map[string]string{"error": "unauthorized"})
		}

		if _, exists := cfg.ReciverAddr[privateIP]; !exists {
			return res.JSON(404, map[string]string{"error": "private_ip not found"})
		}

		if cfg.ClientConfigs[tkn].PrivateIP != privateIP {
			return res.JSON(403, map[string]string{
				"error": "unauthorized",
			})
		}

		delete(cfg.PvtIPv6ToToken, cfg.ClientConfigs[tkn].PrivateIPv6)
		delete(cfg.ReciverAddr, cfg.ClientConfigs[tkn].PrivateIP)
		delete(cfg.ReciverAddr, cfg.ClientConfigs[tkn].PrivateIPv6)
		delete(cfg.ClientToPvt, ip)
		delete(cfg.ClientConfigs, tkn)
		delete(cfg.PvtIPToToken, privateIP)

		log.Printf("Disconnected client with private IP: %s\n", privateIP)
		return res.JSON(200, map[string]string{"message": "disconnected"})
	})

	log.Println("Server running on :8080")
	log.Fatal(app.Listen(":8080"))
}
