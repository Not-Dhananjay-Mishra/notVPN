package api

import (
	"encoding/json"
	"net/http"
	"time"
)

type PrivateIPResponse struct {
	PrivateIP string `json:"private_ip"`
	Token     string `json:"token"`
}

func GetPrivateIP(serverIP string) (string, string) {
	httpClient := &http.Client{
		Timeout: 10 * time.Second,
	}
	req, err := http.NewRequest("GET", "http://"+serverIP+":8080/private-ip", nil)
	if err != nil {
		return "", ""
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", ""
	}
	defer resp.Body.Close()
	var privateIPResponse PrivateIPResponse
	json.NewDecoder(resp.Body).Decode(&privateIPResponse)
	return privateIPResponse.PrivateIP, privateIPResponse.Token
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

func GetEncryptionKey(serverIP, token string) (string, error) {
	httpClient := &http.Client{
		Timeout: 10 * time.Second,
	}
	req, err := http.NewRequest("GET", "http://"+serverIP+":8080/encryption-key?token="+token, nil)
	if err != nil {
		return "", err
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var encryptionKeyResponse struct {
		Key string `json:"encryption_key"`
	}
	json.NewDecoder(resp.Body).Decode(&encryptionKeyResponse)
	return encryptionKeyResponse.Key, nil
}
