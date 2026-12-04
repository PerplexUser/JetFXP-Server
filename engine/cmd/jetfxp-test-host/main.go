//go:build testfixture

// Test-only host for sandboxed TCP tests when local Unix-domain IPC is unavailable.
// This executable is never included in the Windows distributions.
package main

import (
	"flag"
	"fmt"
	"jetfxp/server/internal/config"
	"jetfxp/server/internal/server"
	"jetfxp/server/internal/sftp"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	dir := flag.String("data", "", "synthetic test data directory")
	ready := flag.String("ready", "", "test readiness marker")
	flag.Parse()
	if *dir == "" || *ready == "" {
		panic("test fixture arguments required")
	}
	store, e := config.Open(*dir)
	if e != nil {
		panic(e)
	}
	engine := server.New(store)
	if e = sftp.Init(); e != nil {
		panic(e)
	}
	if e = engine.Start(); e != nil {
		panic(e)
	}
	if e = os.WriteFile(*ready, []byte("ready"), 0600); e != nil {
		panic(e)
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	if e = engine.Stop(); e != nil {
		panic(e)
	}
	fmt.Println("stopped")
}
