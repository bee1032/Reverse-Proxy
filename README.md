# Reverse-Proxy

A simple reverse proxy written in Go.

## Features

- Forwards HTTP requests to a backend server.
- Supports a single backend connection.
- Returns `503 Service Unavailable` if the backend is offline.
- Automatically resumes forwarding when the backend comes back online.

## How It Works

```text
Client
  |
  v
Reverse Proxy (:8080)
  |
  v
Backend (:3000)
```

## Requirements

- Go 1.22+
- HTTP backend server

## Running

```bash
go run .
```

## Configuration

- Backend Address: `localhost:3000`
- Proxy Port: `8080`
