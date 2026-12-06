package main

import (
	"fmt"
	"log"

	tea "charm.land/bubbletea/v2"
)

type node struct {
	data       DrvData
	parent     *node
	children   []*node
	expanded   bool
	depth      int
	loaded     bool
	Installing bool
}

func createRootNode(drvPath, caches, publicKeys string) *node {
	var err error
	rootDrvData, err := EvaluateDrv(drvPath, "out", caches, publicKeys)
	if err != nil {
		log.Fatalf("error evaluating root derivarion: %v", err)
	}

	rootNode := node{
		data:     *rootDrvData,
		parent:   nil,
		children: make([]*node, 0, 20),
		expanded: false,
		depth:    0,
	}

	for drvPath, outputs := range rootDrvData.inputs {
		for _, output := range outputs {
			childDrv, err := EvaluateDrv(drvPath, output, caches, publicKeys)
			if err != nil {
				log.Fatalf("error evaluating derivarion: %v", err)
			}
			childNode := node{
				data:       *childDrv,
				parent:     &rootNode,
				children:   make([]*node, 0, 20),
				expanded:   false,
				depth:      rootNode.depth + 1,
				loaded:     false,
				Installing: false,
			}
			rootNode.children = append(rootNode.children, &childNode)
		}
	}

	rootNode.loaded = true

	return &rootNode
}

func (m model) evalGrandChildren(parantNode *node) tea.Cmd {
	return func() tea.Msg {
		var err error
		for _, childNode := range parantNode.children {
			if childNode.loaded {
				continue
			}
			for drvPath, outputs := range childNode.data.inputs {
				for _, output := range outputs {
					drvData, err := EvaluateDrv(drvPath, output, m.flags.caches, m.flags.publicKeys)
					if err != nil {
						return evalMsg{err: fmt.Errorf("error evaluating derivation: %w", err)}
					}

					grandChildNode := node{
						data:       *drvData,
						parent:     childNode,
						expanded:   false,
						children:   make([]*node, 0, 20),
						depth:      childNode.depth + 1,
						loaded:     false,
						Installing: false,
					}
					childNode.children = append(childNode.children, &grandChildNode)
				}
			}
			childNode.loaded = true
		}
		return evalMsg{err: err}
	}
}

func (m model) installNode(n *node) tea.Cmd {
	return func() tea.Msg {
		var err error
		drvPath := n.data.drvPath
		drvOutput := n.data.output
		err = BuildDerivation(drvPath, drvOutput, m.flags.caches, m.flags.publicKeys)
		if err != nil {
			fmt.Printf("error building drv from node: %v", err)
			return tea.Quit
		}
		return evalMsg{err: err}
	}
}
