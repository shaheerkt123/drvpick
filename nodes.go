package main

import (
	"fmt"
	"log"

	tea "charm.land/bubbletea/v2"
)

func createRootNode(drvPath, caches, publicKeys string) *node {
	var err error
	rootDrvData, err := EvaluateDrv(drvPath, "out", caches, publicKeys)
	if err != nil {
		log.Fatalf("error evaluating root derivarion: %v", err)
	}

	rootNode := node {
		data     : *rootDrvData,
		parent   : nil,
		children : make([]*node, 0, 20),
		expanded : false,
		depth    : 0,
	}

	for drvPath, outputs := range rootDrvData.inputs {
		for _, output := range outputs {
			childDrv, err := EvaluateDrv(drvPath, output, caches, publicKeys)
			if err != nil {
				log.Fatalf("error evaluating derivarion: %v", err)
			}
			childNode := node {
				data     : *childDrv,
				parent   : &rootNode,
				children : make([]*node, 0, 20),
				expanded : false,
				depth    : rootNode.depth + 1,
				loaded: false,
			}
			rootNode.children = append(rootNode.children, &childNode)
		}
	}

	rootNode.loaded = true

	return &rootNode
}

