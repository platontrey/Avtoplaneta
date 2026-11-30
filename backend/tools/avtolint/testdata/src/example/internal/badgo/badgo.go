package badgo

func SpawnBare() {
	go func() {}() // want "untrackedgo: raw 'go' goroutine outside errgroup"
}

func SpawnAllowed() {
	//avtolint:allow-go tracked by root shutdown
	go func() {}()
}
