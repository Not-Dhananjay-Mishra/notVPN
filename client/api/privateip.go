package api

import (
	"encoding/json"
	"net/http"
)

type PrivateIPResponse struct {
	PrivateIP string `json:"private_ip"`
}

func GetPrivateIP(serverIP string) string {
	httpClient := &http.Client{}
	req, err := http.NewRequest("GET", "http://"+serverIP+":8080/private-ip", nil)
	if err != nil {
		return ""
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var privateIPResponse PrivateIPResponse
	json.NewDecoder(resp.Body).Decode(&privateIPResponse)
	return privateIPResponse.PrivateIP
}
