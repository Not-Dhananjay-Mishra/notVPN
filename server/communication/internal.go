package communication

import "log"

func Process(cfg *Config) {
	for {
		msg := <-cfg.queue
		log.Println("Packet in tunnel")
		_, err := cfg.Ifce.Write(msg)
		if err != nil {
			log.Println(err)
		}
	}
}

func ReadInTunnel(cfg *Config) {
	buf := make([]byte, 65535)
	for {
		n, err := cfg.Ifce.Read(buf)
		if err != nil {
			log.Fatal(err)
		}
		log.Println("Response received")
		// log.Printf("Response received: %x\n", buf[:n])
		SendResponse(buf[:n], cfg)
	}
}
