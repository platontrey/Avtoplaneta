package service

import "context"

func MissingContextParam() {
	_ = context.Background() // want "contextloss: context.Background\\(\\) called in example/internal/service without ctx parameter"
}

func NewService() {
	_ = context.Background()
}

func GoodService(ctx context.Context) {
	_ = ctx
}
