package main

import (
	"flag"
	"fmt"
	"log"

	tea "charm.land/bubbletea/v2"
)

const maxConcurrentEvals = 10

var evalQueue = make(chan struct{}, maxConcurrentEvals)

func main() {
	flags := getFlags()
	fmt.Println("Evaluating the nix code...")
	drvPath, err := GetDrvPath(flags)
	if err != nil {
		log.Fatalf("error evaluating nix: %v", err)
	}

	fmt.Println("making model...")
	m := newModel(drvPath, flags)

	fmt.Println("Starting Tui...")
	p := tea.NewProgram(m)
	if _, err := p.Run(); err != nil {
		log.Fatal(err)
	}
	if m, ok := m.(model); ok && m.err != nil {
		log.Fatalf("TUI exited with error: %v", m.err)
	}
}

func getFlags() flags {
	isSystem := flag.Bool("nixos", false, "specify if the nix code is a nixos")
	isFlake := flag.Bool("flake", false, "specify if the nix code is a flake")
	caches := flag.String("c", "https://cache.nixos.org", "specify caches as a single string splitted by space")
	publicKeys := flag.String("pk", "cache.nixos.org-1:6NCHdD59X431o0gWypbMrAURkbJ16ZPMQFGspcDShjY=",
		"specify the public keys of caches as a single string splitted by space")

	flag.Parse()

	target := flag.Arg(0)
	if target == "" {
		log.Fatal("please provide Nix target")
	}
	return flags{
		target:     target,
		caches:     *caches,
		publicKeys: *publicKeys,
		isFlake:    *isFlake,
		isSystem:   *isSystem,
	}
}
