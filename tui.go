package main

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

type parentMsg struct {
	children int
	parent   *node
}

type evalMsg struct {
	err    error
	parent *node
	child  *node
}

type installMsg struct {
	err  error
	node *node
}

type model struct {
	roots        []*node
	visible      []*node // rebuilt after any expand/collapse/load
	cursor       int
	offset       int // scroll
	height       int
	flags        flags
	pendingEvals map[*node]int
	err          error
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
		pendingEvals: make(map[*node]int),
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

func (m *model) scroll() {
	if m.cursor < m.offset {
		m.offset = m.cursor
	} else if m.cursor >= m.offset+m.height {
		m.offset = m.cursor - m.height + 1
	}
}

func (m model) Init() tea.Cmd {
	return m.makeRootsParents()
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.height = msg.Height - 1

	case tea.KeyPressMsg:
		selectedNode := m.visible[m.cursor]
		switch msg.String() {
		case "up", "k":
			m.cursor = max(0, m.cursor-1)
		case "down", "j":
			m.cursor = min(len(m.visible)-1, m.cursor+1)
		case "right", "l", "enter":
			if len(selectedNode.children) > 0 && !selectedNode.expanded && selectedNode.loaded {
				selectedNode.expanded = true
				m.redraw()
				return m, selectedNode.evalParents()
			}
		case "left", "h":
			if selectedNode.expanded {
				selectedNode.expanded = false
				m.redraw()
			} else if selectedNode.parent != nil {
				m.cursor = slices.Index(m.visible, selectedNode.parent)
			}

		case "i":
			if m.visible[m.cursor].Installing {
				break
			}
			m.visible[m.cursor].Installing = true
			return m, m.visible[m.cursor].install(m.flags)

		case "q", "ctrl+c":
			return m, tea.Quit
		}
		m.scroll()

	case parentMsg:
		if msg.children == 0 {
			msg.parent.loaded = true
		} else {
			m.pendingEvals[msg.parent] = msg.children

			var cmds []tea.Cmd
			for drvPath, outputs := range msg.parent.data.inputs {
				for _, output := range outputs {
					cmds = append(cmds, msg.parent.evaluateChild(drvPath, output, m.flags))
				}
			}
			return m, tea.Batch(cmds...)
		}

	case installMsg:
		if msg.err != nil {
			fmt.Printf("error when installing nodes: %v", msg.err)
			return m, tea.Quit
		} else {
			msg.node.Installing = false
		}

	case evalMsg:
		if msg.err != nil {
			fmt.Printf("error when evaluating nodes: %v", msg.err)
			return m, tea.Quit
		}

		if msg.parent != nil {
			msg.parent.children = append(msg.parent.children, msg.child)
			pending, found := m.pendingEvals[msg.parent]
			if found {
				if pending == 1 {
					msg.parent.loaded = true
				} else {
					m.pendingEvals[msg.parent] = pending - 1
				}
			} else {
				fmt.Printf("orphan node!")
				return m, tea.Quit
			}
		}

		m.redraw()
		// apply directly to msg.n: set data, build stub children, rebuild()
	}
	return m, nil
}

func (m model) View() tea.View {
	help := "k/↑ Move up  ·  j/↓ Move down  ·  l/enter/→ Expand  ·  i Install  ·  ctrl+c/q Back"
	s := ""
	var printable []*node
	if len(m.visible) > m.offset+m.height {
		printable = m.visible[m.offset : m.offset+m.height]
	} else {
		printable = m.visible[m.offset:]
	}

	for i, node := range printable {
		cursorColor := ""
		cursorColorReset := ""
		if m.cursor == m.offset+i {
			cursorColor = "\033[47;30m" // black text and white background
			cursorColorReset = "\033[0m"
		}
		cacheString := ""
		if node.data.isInStore {
			cacheString = "[store]"
		} else if node.data.isInCaches {
			cacheString = "[caches]" + " " + node.data.size
		} else {
			cacheString = "[build]"
		}

		loading := ""
		if !node.loaded {
			loading = " " + "Loading..."
		}

		installing := ""
		if node.Installing {
			installing = " installing..."
		}

		s += strings.Repeat("  ", node.depth) + cursorColor + node.data.name + cacheString + cursorColorReset + loading + installing + "\n"
	}
	return tea.NewView("\n" + s + help)
}
