// picons-update gleicht die Picons einer Enigma2-Box mit picons.vuplus-support.org ab.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"
)

var version = "dev"

// retryBackoff ist die Wartezeit vor dem ersten Retry (danach verdoppelt).
var retryBackoff = time.Second

// exitError trägt einen Exit-Code. err == nil: Meldung wurde schon ausgegeben.
type exitError struct {
	code int
	err  error
}

func (e *exitError) Error() string {
	if e.err == nil {
		return fmt.Sprintf("exit %d", e.code)
	}
	return e.err.Error()
}

func (e *exitError) Unwrap() error { return e.err }

func fatal(err error) error   { return &exitError{code: 1, err: err} }
func exitCode(code int) error { return &exitError{code: code} }

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	err := newRootCmd().ExecuteContext(ctx)
	if err == nil {
		return
	}
	code := 1
	var ee *exitError
	if errors.As(err, &ee) {
		code = ee.code
		err = ee.err
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Fehler:", err)
	}
	os.Exit(code)
}
