package sds

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/joho/godotenv"
)

func RegisterStorage() {
	if err := godotenv.Load(); err != nil {
		log.Fatal("Failed to load .env: ", err)
	}

	go DeleteEveryDecryptedFile()

	http.HandleFunc("POST /upload", uploadHandler)
	http.HandleFunc("GET /read/{filename}", readFile)
}

func decrypt(data []byte) ([]byte, error) {
	key, err := hex.DecodeString(os.Getenv("ENCRYPTION_KEY"))
	if err != nil {
		return nil, err
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	if len(data) < gcm.NonceSize() {
		return nil, fmt.Errorf("encrypted file is too small")
	}

	nonce := data[:gcm.NonceSize()]
	encrypted := data[gcm.NonceSize():]

	return gcm.Open(nil, nonce, encrypted, nil)
}

func encrypt(data []byte) ([]byte, error) {
	key, err := hex.DecodeString(os.Getenv("ENCRYPTION_KEY"))
	if err != nil {
		return nil, err
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}

	return gcm.Seal(nonce, nonce, data, nil), nil
}

func readFile(w http.ResponseWriter, r *http.Request) {
	filename := r.PathValue("filename")
	data, err := os.ReadFile("./uploads/" + filename)
	if err != nil {
		log.Fatal(err)
	}

	decrypted, err := decrypt(data)
	if err != nil {
		log.Fatal(err)
	}

	os.WriteFile("./decrypted/"+filename, decrypted, 0644)
	http.ServeFile(w, r, "./decrypted/"+filename)
}

func DeleteEveryDecryptedFile() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		path := "./decrypted/"

		files, err := os.ReadDir(path)
		if err != nil {
			log.Println(err)
			continue
		}

		for _, file := range files {
			os.RemoveAll(filepath.Join(path, file.Name()))
		}
	}
}

func uploadHandler(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)

	if err := r.ParseMultipartForm(10 << 20); err != nil {
		http.Error(w, "Invalid or oversized file", 400)
		return
	}

	file, handler, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "Failed to get file", 400)
		return
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		http.Error(w, "Failed to read file", 500)
		return
	}

	encrypted, err := encrypt(data)
	if err != nil {
		http.Error(w, "Encryption failed", 500)
		return
	}

	if err := os.MkdirAll("./uploads", 0755); err != nil {
		http.Error(w, "Failed to create upload directory", 500)
		return
	}

	filename := filepath.Base(handler.Filename)

	if err := os.WriteFile("./uploads/"+filename, encrypted, 0600); err != nil {
		http.Error(w, "Failed to save file", 500)
		return
	}

	fmt.Fprintln(w, "File uploaded successfully")
}
