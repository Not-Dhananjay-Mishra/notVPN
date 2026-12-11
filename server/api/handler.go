package api

import (
	"log"
	"net"
	"server/communication"

	"github.com/nottechdm/notnet/pkg/notnet"
)

type PrivateIPResponse struct {
	PrivateIP string `json:"private_ip"`
	Token     string `json:"token"`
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
		ip, tkn, err := communication.GeneratePrivateIP(cfg, clientip)
		cfg.Mu.Unlock()
		if err != nil {
			return res.JSON(400, map[string]string{"error": err.Error()})
		}

		return res.JSON(200, PrivateIPResponse{PrivateIP: ip, Token: tkn})
	})

	app.DELETE("/disconnect", func(req *notnet.Request, res *notnet.Response) error {
		privateIP := req.Query("private_ip")
		tkn := req.Query("token")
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
		if clientConfig, exists := cfg.ClientConfigs[tkn]; !exists || clientConfig.Token != tkn {
			return res.JSON(401, map[string]string{"error": "unauthorized"})
		}

		if _, exists := cfg.ReciverAddr[privateIP]; !exists {
			return res.JSON(404, map[string]string{"error": "private_ip not found"})
		}
		delete(cfg.ReciverAddr, privateIP)
		delete(cfg.ClientToPvt, ip)
		delete(cfg.ClientConfigs, tkn)
		log.Printf("Disconnected client with private IP: %s\n", privateIP)
		return res.JSON(200, map[string]string{"message": "disconnected"})
	})

	app.GET("/encryption-key", func(req *notnet.Request, res *notnet.Response) error {
		tkn := req.Query("token")
		cfg.Mu.RLock()
		clientConfig, exists := cfg.ClientConfigs[tkn]
		cfg.Mu.RUnlock()

		if !exists || clientConfig.Token != tkn {
			return res.JSON(401, map[string]string{"error": "unauthorized"})
		}

		return res.JSON(200, map[string]string{"encryption_key": clientConfig.EncryptionSalt})
	})

	log.Println("Server running on :8080")
	log.Fatal(app.Listen(":8080"))
}
