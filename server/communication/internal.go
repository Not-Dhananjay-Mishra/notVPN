package communication

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"log"

	"golang.org/x/crypto/chacha20poly1305"
)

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

func EncryptPacket(
	packet []byte,
	token, keyHex string,
	counter uint32,
	typeOfService uint32,
) ([]byte, error) {

	key, err := hex.DecodeString(keyHex)
	if err != nil {
		return nil, err
	}

	tokenBytes, err := hex.DecodeString(token)
	if err != nil || len(tokenBytes) != TokenSize {
		return nil, errors.New("invalid session ID")
	}

	aead, err := chacha20poly1305.New(key)
	if err != nil {
		return nil, err
	}

	header := make([]byte, HeaderSize)

	header[0] = ProtocolVersion
	copy(header[1:17], tokenBytes)

	binary.BigEndian.PutUint32(header[17:21], counter)
	binary.BigEndian.PutUint32(header[21:25], typeOfService)

	var nonce [12]byte

	nonce[0] = 1

	copy(nonce[8:], header[17:21])

	return aead.Seal(
		header,
		nonce[:],
		packet,
		header,
	), nil
}
