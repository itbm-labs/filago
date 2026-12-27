// Package report sends errors to the error log of the application.
package report

import (
	"context"

	laravel "go.laravel.com"
)

// Error reports err through the application in ctx. It does nothing when ctx has no
// application, for example in a unit test, because laravel.Report panics then.
func Error(ctx context.Context, err error) {
	if err == nil {
		return
	}
	defer func() { _ = recover() }()
	laravel.Report(ctx, err)
}
