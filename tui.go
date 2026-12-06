package main

import (

	tea "charm.land/bubbletea/v2"
)

type evalMsg struct {
	err error
}

type model struct {
	roots   []*node
	visible []*node // rebuilt after any expand/collapse/load
	cursor  int
	offset  int // scroll
	height  int
	flags   flags
}

type flags struct {
	target     string
	caches     string
	publicKeys string
	isFlake    bool
	isSystem   bool
}

func newModel(drvPath, target, caches, publicKeys string, isFlake, isSystem bool) tea.Model {

	rootNode := createRootNode(drvPath, caches, publicKeys)

	m := model{
		roots:   []*node{rootNode},
		visible: make([]*node, 0, 50),
		cursor:  0,
		offset:  0,
		height:  50,
		flags: flags{
			target:     target,
			caches:     caches,
			publicKeys: publicKeys,
			isFlake:    isFlake,
			isSystem:   isSystem,
		},
	}

	m.redraw()
	return m
}

func (m *model) redraw() {
	m.visible = m.visible[:0]
	var walk func(*node)
	walk = func(n *node) {
		m.visible = append(m.visible, n)
		if n.expanded {
			for _, c := range n.children {
				walk(c)
			}
		}
	}
	for _, r := range m.roots {
		walk(r)
	}
}

