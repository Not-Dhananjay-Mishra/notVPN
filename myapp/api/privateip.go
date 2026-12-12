package api

import (
	"encoding/json"
	"net/http"
	"time"
)

type PrivateIPResponse struct {
	PrivateIP     string `json:"private_ip"`
	PrivateIPv6   string `json:"private_ipv6"`
	Token         string `json:"token"`
	EncryptionKey string `json:"encryption_key"`
}

func GetPrivateIP(serverIP string) (string, string, string, string) {
	httpClient := &http.Client{
		Timeout: 10 * time.Second,
	}
	req, err := http.NewRequest("GET", "http://"+serverIP+":8080/private-ip", nil)
	if err != nil {
		return "", "", "", ""
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", "", "", ""
	}
	defer resp.Body.Close()
	var privateIPResponse PrivateIPResponse
	json.NewDecoder(resp.Body).Decode(&privateIPResponse)
	return privateIPResponse.PrivateIP, privateIPResponse.Token, privateIPResponse.EncryptionKey, privateIPResponse.PrivateIPv6
}

func DeletePrivateIP(serverIP, privateIP, token string) {
	httpClient := &http.Client{
		Timeout: 10 * time.Second,
	}
	req, err := http.NewRequest("DELETE", "http://"+serverIP+":8080/disconnect?private_ip="+privateIP+"&token="+token, nil)
	if err != nil {
		return
	}

	httpClient.Do(req)
}
