package api

import (
	"log"
	"server/communication"

	"github.com/nottechdm/notnet/pkg/notnet"
)

type PrivateIPResponse struct {
	PrivateIP string `json:"private_ip"`
}

func Handler(cfg *communication.Config) {
	app := notnet.New(nil)
	app.Use(notnet.Logger())
	app.Use(notnet.Recovery())

	app.GET("/ping", func(req *notnet.Request, res *notnet.Response) error {
		return res.String(200, "pong")
	})

	app.GET("/private-ip", func(req *notnet.Request, res *notnet.Response) error {
		cfg.Mu.Lock()
		ip, err := communication.GeneratePrivateIP(cfg)
		if err != nil {
			return res.JSON(400, map[string]string{"error": err.Error()})
		}
		cfg.Mu.Unlock()
		return res.JSON(200, PrivateIPResponse{PrivateIP: ip})
	})

	app.DELETE("/disconnect", func(req *notnet.Request, res *notnet.Response) error {
		privateIP := req.Query("private_ip")
		if privateIP == "" {
			return res.JSON(400, map[string]string{"error": "private_ip query parameter is required"})
		}

		cfg.Mu.Lock()
		defer cfg.Mu.Unlock()
		if _, exists := cfg.ReciverAddr[privateIP]; !exists {
			return res.JSON(404, map[string]string{"error": "private_ip not found"})
		}
		delete(cfg.ReciverAddr, privateIP)
		log.Printf("Disconnected client with private IP: %s\n", privateIP)
		return res.JSON(200, map[string]string{"message": "disconnected"})
	})

	log.Println("Server running on :8080")
	log.Fatal(app.Listen(":8080"))
}
