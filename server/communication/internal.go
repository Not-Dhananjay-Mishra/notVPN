package communication

func Process(cfg *Config) {
	for {
		msg := <-cfg.queue
		SendResponse(msg)
	}
}
