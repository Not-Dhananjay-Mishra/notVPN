package main

import (
	"client/api"
	"client/cmd"
	"client/communication"
	"context"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
)

func main() {
	cfg := communication.GetConfig()

	log.Println("Interface Name:", cfg.TunnelName)
	log.Println("Server IP:", cfg.ServerIP)
	log.Println("Private IP:", cfg.PrivateIP)
	if cfg.PrivateIP == "" {
		cfg.Conn.Close()
		cfg.Ifce.Close()
		log.Fatal("Failed to obtain private IP from server")
	}

	_, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	var once sync.Once

	shutdown := func() {
		once.Do(func() {
			stop(cfg)
		})
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	err := cmd.StartClient(cfg.PrivateIP, cfg.TunnelName, cfg.ServerIP)
	if err != nil {
		shutdown()
		log.Fatal("Failed to start client:", err)
	}

	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		communication.RecivePacket(cfg)
	}()

	go func() {
		defer wg.Done()
		communication.ReadInTunnel(cfg)
	}()

	sig := <-sigCh
	log.Println("Received signal:", sig)
	signal.Stop(sigCh)
	cancel()
	shutdown()
	wg.Wait()
	log.Println("Client stopped")
}

func stop(cfg *communication.Config) {
	cmd.StopClient(cfg.PrivateIP, cfg.TunnelName, cfg.ServerIP)
	api.DeletePrivateIP(cfg.ServerIP, cfg.PrivateIP, cfg.Token)
	cfg.Conn.Close()
	cfg.Ifce.Close()
}
