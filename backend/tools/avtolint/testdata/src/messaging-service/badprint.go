package main

import "log"

func handleBad() {
	log.Println("bad") // want "noplainprint: use structured log/slog"
}
