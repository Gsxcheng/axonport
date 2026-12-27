//go:build !windows

package desktop

import (
	"os"
	"os/signal"
	"syscall"
)

func Wait(quit <-chan struct{}) {
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	select {
	case <-sig:
	case <-quit:
	}
}
