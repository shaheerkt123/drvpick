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

func (grandParentNode *node) evalParents() tea.Cmd {
	var cmds []tea.Cmd
	for _, parentNode := range grandParentNode.children {
		if parentNode.loaded {
			continue
		} else {
			cmds = append(cmds, func() tea.Msg {
				return parentMsg{
					parent:   parentNode,
					children: getChildNodeAmount(parentNode.data.inputs),
				}
			})
		}
	}
	return tea.Batch(cmds...)
}

func (parentNode *node) evaluateChild(drvPath, output string, flags flags) tea.Cmd {
	return func() tea.Msg {
		evalQueue <- struct{}{}

		defer func() { <-evalQueue }()
		var err error
		drvData, err := EvaluateDrv(drvPath, output, flags.caches, flags.publicKeys)
		if err != nil {
			return evalMsg{err: fmt.Errorf("error evaluating derivation: %w", err)}
		}

		childNode := node{
			data:       *drvData,
			parent:     parentNode,
			expanded:   false,
			children:   make([]*node, 0, 20),
			depth:      parentNode.depth + 1,
			loaded:     false,
			Installing: false,
		}
		return evalMsg{parent: parentNode, child: &childNode, err: err}
	}
}

func getChildNodeAmount(inputs map[string][]string) int {
	total := 0
	for _, value := range inputs {
		for range value {
			total++
		}
	}

	return total
}

func (node *node) install(flags flags) tea.Cmd {
	return func() tea.Msg {
		var err error
		drvPath := node.data.drvPath
		drvOutput := node.data.output
		err = BuildDerivation(drvPath, drvOutput, flags.caches, flags.publicKeys)
		if err != nil {
			return installMsg{err: fmt.Errorf("error building drv from node: %v", err)}
		}
		return installMsg{err: err, node: node}
	}
}
