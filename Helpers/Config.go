package Helpers

import (
	"fmt"
	"log"
	"os"

	"github.com/joho/godotenv"
)

var (
	TARGETPORT      string
	PROXYPORT       string
	SECRETKEY       string
	LOADKEY         string
	BACKEND_SERVERS string
)

func LoadConfig() {
	err := godotenv.Load()
	if err != nil {
		log.Fatal("Error loading .env file")
	}

	TARGETPORT = os.Getenv("TARGETPORT")
	PROXYPORT = os.Getenv("PROXYPORT")
	SECRETKEY = os.Getenv("SECRETKEY")
	LOADKEY = os.Getenv("LOADKEY")
	BACKEND_SERVERS = os.Getenv("BACKEND_SERVERS")

	if BACKEND_SERVERS == "" {
		BACKEND_SERVERS = fmt.Sprintf("http://localhost:%s", TARGETPORT)
	}
}
