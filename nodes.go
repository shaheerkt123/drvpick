package main

import (
	"fmt"
	"log"

	tea "charm.land/bubbletea/v2"
)

type node struct {
	data          *DrvData
	parent        *node
	children      []*node
	expanded      bool
	depth         int
	loaded        bool
	installing    bool
	cancelInstall chan struct{}
}

func createRootNode(drvPath string, flags flags) *node {
	var err error
	rootDrvData, err := EvaluateDrv(drvPath, "out", flags)
	if err != nil {
		log.Fatalf("error evaluating root derivarion: %v", err)
	}

	rootNode := node{
		data:          rootDrvData,
		parent:        nil,
		children:      make([]*node, 0, 20),
		expanded:      false,
		depth:         0,
		loaded:        false,
		installing:    false,
		cancelInstall: make(chan struct{}),
	}
	return &rootNode
}

func (m model) makeRootsParents() tea.Cmd {
	var cmds []tea.Cmd
	for _, root := range m.roots {
		cmds = append(cmds, func() tea.Msg {
			return parentMsg{
				parent:   root,
				children: getChildNodeAmount(root.data.inputs),
			}
		})
	}
	return tea.Batch(cmds...)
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
		drvData, err := EvaluateDrv(drvPath, output, flags)
		if err != nil {
			return evalMsg{err: fmt.Errorf("error evaluating derivation: %w", err)}
		}

		childNode := node{
			data:          drvData,
			parent:        parentNode,
			expanded:      false,
			children:      make([]*node, 0, 20),
			depth:         parentNode.depth + 1,
			loaded:        false,
			installing:    false,
			cancelInstall: make(chan struct{}),
		}
		return evalMsg{parent: parentNode, child: &childNode, err: err}
	}
}

func (node *node) revaluateNodeData(flags flags) tea.Cmd {
	return func() tea.Msg {
		drvPath := node.data.drvPath
		output := node.data.output

		drvData, err := EvaluateDrv(drvPath, output, flags)
		if err != nil {
			return evalMsg{err: fmt.Errorf("error re-evaluating node data: %w", err)}
		}
		node.data = drvData
		return redrawMsg{}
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
		err = BuildDerivation(drvPath, drvOutput, flags, node.cancelInstall)
		if err != nil {
			return installMsg{err: fmt.Errorf("error building drv from node: %v", err)}
		}
		return installMsg{err: err, node: node}
	}
}
