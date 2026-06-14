//go:build !windows

package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/docker-navigator/docker-session/config"
)

func setupConfigReload(mgr *configManager, configPath *string) {
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGHUP)
	go func() {
		for range sigs {
			newCfg, err := config.Load(*configPath)
			if err != nil {
				log.Printf("[config] reload failed: %v", err)
				continue
			}
			mgr.Reload(newCfg)
			log.Printf("[config] reloaded successfully")
		}
	}()
}
