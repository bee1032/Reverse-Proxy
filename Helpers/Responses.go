package Helpers

import (
	"encoding/json"
	"log"
	"net/http"
)

var unavailableBody []byte

func InitResponses() {
	var err error
	unavailableBody, err = json.Marshal(ErrorFormat{
		Code:    http.StatusBadGateway,
		Message: "Backend server is unavailable",
		Status:  false,
	})

	if err != nil {
		log.Fatal(err)
	}
}

func WriteUnavailable(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadGateway)
	w.Write(unavailableBody)
}

func Response(w http.ResponseWriter, Code int, Message string, Status bool) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(Code)

	json.NewEncoder(w).Encode(ErrorFormat{
		Code:    Code,
		Message: Message,
		Status:  Status,
	})
}
