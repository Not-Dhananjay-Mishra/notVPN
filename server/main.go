package main

import (
	"fmt"
	"server/communication"
)

func main() {
	cfg := communication.GetConfig()
	go communication.Reciver(cfg)
	fmt.Println("Reciver Started at :9434")
	communication.Process(cfg)
}
