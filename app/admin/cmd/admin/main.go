//go:generate wire
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/atreus-go/atreus"
	"github.com/atreus-go/atreus/config"
	"github.com/atreus-go/atreus/log"
	agrpc "github.com/atreus-go/atreus/transport/grpc"
	ahttp "github.com/atreus-go/atreus/transport/http"
)

var flagConf = flag.String("conf", "configs/config.yaml", "path to config file")

func newApp(logger log.Logger, hs *ahttp.Server, gs *agrpc.Server) *atreus.App {
	hostname, _ := os.Hostname()
	return atreus.New(
		atreus.WithID(hostname),
		atreus.WithName("admin"),
		atreus.WithVersion("v0.1.0"),
		atreus.WithLogger(logger),
		atreus.WithStopTimeout(10*time.Second),
		atreus.WithServer(hs, gs),
	)
}

func run(confPath string) error {
	cfg, err := config.LoadFile(confPath)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	defer cfg.Close()

	hostname, _ := os.Hostname()
	logger := log.New(
		log.WithLevel("info"),
		log.WithFormat("console"),
		log.WithService(hostname, "admin", "v0.1.0"),
	)
	log.SetLogger(logger)
	app, cleanup, err := wireApp(logger)
	if err != nil {
		return fmt.Errorf("wire app: %w", err)
	}
	defer cleanup()

	return app.Run()
}

func main() {
	flag.Parse()
	if err := run(*flagConf); err != nil {
		fmt.Fprintf(os.Stderr, "admin server exited with error: %v\n", err)
		os.Exit(1)
	}
}
