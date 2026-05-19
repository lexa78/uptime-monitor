# 🚀 Uptime Monitor

A lightweight, concurrent Terminal User Interface (TUI) application written in Go for real-time website status tracking and uptime monitoring. 

Built for developers and sysadmins who prefer keeping an eye on their infrastructure directly from the command line.

## ✨ Features

* **Real-time Monitoring:** Continuously checks website availability, response times, and status codes.
* **High Concurrency:** Leverages Go's native concurrency model (**Goroutines & Channels**) to perform non-blocking parallel HTTP probes.
* **Interactive TUI:** Easy-to-use terminal interface to manage and view your monitored targets on the fly.
* **Timeout & Context Management:** Uses Go `context` to handle network timeouts gracefully without hanging the UI.

## 🛠️ Tech Stack

* **Language:** Go (Golang)
* **Concurrency:** Goroutines, Channels, `sync` package, `context`
* **UI Engine:** Terminal User Interface library

## 🚀 Getting Started

### Prerequisites

Make sure you have Go installed (version 1.18 or higher is recommended).

```bash
go version
```

### Installation & Running

1. Clone the repository:
```bash
git clone https://github.com
cd uptime-monitor
```

2. Run the application directly:
```bash
go run main.go
```

## 📝 License

This project is open-source and available under the [MIT License](LICENSE).
