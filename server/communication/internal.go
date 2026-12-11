package communication

import "log"

func ReadInTunnel(cfg *Config) {
	buf := make([]byte, 65535)
	for {
		n, err := cfg.Ifce.Read(buf)
		if err != nil {
			log.Fatal(err)
		}
		if n == 0 {
			continue
		}
		// log.Println("Response received")
		// log.Printf("Response received: %x\n", buf[:n])
		SendResponse(buf[:n], cfg)
	}
}
