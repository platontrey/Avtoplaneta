package printbad

import (
	"fmt"
	"log"
	"log/slog"
)

func Bad() {
	fmt.Println("hi") // want "noplainprint: use structured log/slog"
	log.Println("hi") // want "noplainprint: use structured log/slog"
}

func Good() {
	slog.Info("hi")
}
