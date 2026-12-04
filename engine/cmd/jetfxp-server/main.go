package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"jetfxp/server/internal/config"
	"jetfxp/server/internal/ipc"
	"jetfxp/server/internal/platform"
	"jetfxp/server/internal/server"
	"jetfxp/server/internal/service"
	"jetfxp/server/internal/sftp"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
)

func main() {
	operator := flag.String("operator-sid", "", "authorized local Windows operator SID for installed service")
	data := flag.String("data", "Data", "configuration directory")
	start := flag.Bool("start", false, "explicitly start configured listeners")
	initOnly := flag.Bool("init", false, "create stopped defaults and exit")
	version := flag.Bool("version", false, "print build information")
	command := flag.Bool("command", false, "perform one local JSON request from stdin while engine is stopped")
	flag.Bool("background", false, "run without a desktop window")
	flag.Parse()
	if *version {
		fmt.Println("JetFXP-Server 1.0.0", runtime.GOOS, runtime.GOARCH)
		return
	}
	if e := platform.SetOperator(*operator); e != nil {
		fatal(e)
	}
	dir, e := filepath.Abs(*data)
	if e != nil {
		fatal(e)
	}
	run := func(stop <-chan struct{}) error {
		if e := os.MkdirAll(dir, 0700); e != nil {
			return e
		}
		if e := platform.SecureDir(dir); e != nil {
			return e
		}
		unlock, e := platform.Lock(dir)
		if e != nil {
			return e
		}
		defer unlock()
		store, e := config.OpenForAdministration(dir)
		if e != nil {
			return e
		}
		if *initOnly {
			return nil
		}
		if e = store.ConsumeInstallationStartup(); e != nil {
			return e
		}
		metadata, _ := json.Marshal(map[string]any{"instanceId": store.Get().InstanceID, "pid": os.Getpid()})
		if e = config.Atomic(filepath.Join(dir, "connection.json"), metadata); e != nil {
			return e
		}
		engine := server.New(store)
		adminStop := make(chan struct{})
		var shutdown sync.Once
		if !*command { engine.Shutdown = func(){ shutdown.Do(func(){ close(adminStop) }) } }
		if e = sftp.Init(); e != nil {
			return e
		}
		if *command {
			var req ipc.Request
			b, e := io.ReadAll(io.LimitReader(os.Stdin, ipc.MaxFrame+1))
			if e != nil {
				return e
			}
			if len(b) > ipc.MaxFrame {
				return fmt.Errorf("input too large")
			}
			if e = json.Unmarshal(b, &req); e != nil {
				return e
			}
			return json.NewEncoder(os.Stdout).Encode(ipc.Dispatch(engine, req))
		}
		listener, e := platform.ListenIPC(dir, store.Get().InstanceID)
		if e != nil {
			return e
		}
		defer listener.Close()
		go ipc.Serve(listener, engine)
		if *start || (store.Get().AutoStart && store.Get().SetupCompleted) {
			if e = engine.Start(); e != nil {
				fmt.Fprintln(os.Stderr, e)
			}
		}
		defer engine.Stop()
		if runtime.GOOS != "windows" {
			fmt.Fprintln(os.Stderr, "Linux build is a test harness; Windows DPAPI and NTFS are required for distribution.")
		}
		select { case <-stop: case <-adminStop: }
		return nil
	}
	if yes, e := service.Run(run); yes || e != nil {
		if e != nil {
			fatal(e)
		}
		return
	}
	stop := make(chan struct{})
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	go func() { <-signals; close(stop) }()
	if e = run(stop); e != nil {
		fatal(e)
	}
}
func fatal(e error) { fmt.Fprintln(os.Stderr, "JetFXP-Server:", e); os.Exit(1) }
