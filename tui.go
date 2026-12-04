package main

import (
	tea "charm.land/bubbletea/v2"

)

type node struct {
	data     DrvData
	parent   *node
	children []*node
	expanded bool
	depth    int
	loaded bool
	isInstalling bool
}

