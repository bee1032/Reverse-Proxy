# Reverse-Proxy

A simple reverse proxy written in Go.

## Features

- Forwards HTTP requests to a backend server.
- Supports a single backend connection.
- Returns `503 Service Unavailable` if the backend is offline.
- Automatically resumes forwarding when the backend comes back online.

## How It Works

![Example](https://github.com/bee1032/Reverse-Proxy/blob/main/Example.png)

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
