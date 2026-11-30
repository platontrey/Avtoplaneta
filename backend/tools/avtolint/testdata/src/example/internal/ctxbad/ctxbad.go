package ctxbad

import "context"

func BadWithCtx(ctx context.Context) {
	_ = context.Background() // want "contextloss: context.Background\\(\\) called inside function that already has context.Context"
}

func BadNested(ctx context.Context) {
	fn := func() {
		_ = context.TODO() // want "contextloss: context.TODO\\(\\) called inside function that already has context.Context"
	}
	fn()
}

func GoodDefer(ctx context.Context) {
	defer func() {
		_ = context.Background()
	}()
}

func GoodDirective(ctx context.Context) {
	//avtolint:allow-bg detached audit
	_ = context.Background()
}

func GoodRoot() {
	_ = context.Background()
}
