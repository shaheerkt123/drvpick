package main

import (
	"flag"
	"fmt"
	"log"

	tea "charm.land/bubbletea/v2"
)

func main() {
	fmt.Println("Evaluating the nix code...")
	target, isFlake, isSystem, caches, publicKeys := getFlags()
	drvPath, err := GetDrvPath(target, isFlake, isSystem)
	if err != nil {
		log.Fatalf("error evaluating nix: %v", err)
	}

	fmt.Println("Starting Tui...")
	m := newModel(drvPath, target, caches, publicKeys, isFlake, isSystem)

	p := tea.NewProgram(m)
	if _, err := p.Run(); err != nil {
		log.Fatal(err)
	}
}

func getFlags() (string, bool, bool, string, string) {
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
	return target, *isFlake, *isSystem, *caches, *publicKeys
}
