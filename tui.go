package main

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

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

type redrawMsg struct{}

type model struct {
	roots        []*node
	visible      []*node // rebuilt after any expand/collapse/load
	cursor       int
	offset       int // scroll
	height       int
	width        int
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

func newModel(drvPath string, flags flags) tea.Model {

	rootNode := createRootNode(drvPath, flags)

	m := model{
		roots:        []*node{rootNode},
		visible:      make([]*node, 0, 50),
		cursor:       0,
		offset:       0,
		height:       50,
		flags:        flags,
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
		m.width = msg.Width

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
			if selectedNode.installing {
				break
			}
			selectedNode.installing = true
			return m, selectedNode.install(m.flags)

		case "x":
			if selectedNode.installing {
				return m, func() tea.Msg {
					selectedNode.cancelInstall <- struct{}{}
					return redrawMsg{}
				}
			}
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
			msg.node.installing = false
			return m, msg.node.revaluateNodeData(m.flags)
		}

	case redrawMsg:
		m.redraw()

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
	}
	return m, nil
}

func (m model) View() tea.View {
	help := "k/↑ Move up  ·  j/↓ Move down  ·  l/enter/→ Expand  ·  i Install  ·  x cancel installation  ·  ctrl+c/q Back"
	var printable []*node
	if len(m.visible) > m.offset+m.height {
		printable = m.visible[m.offset : m.offset+m.height]
	} else {
		printable = m.visible[m.offset:]
	}

	var lines []string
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
		if node.installing {
			installing = " installing..."
		}

		firstPart := strings.Repeat("  ", node.depth) + cursorColor + node.data.name
		middle := m.width / 2
		if utf8.RuneCountInString(firstPart) > middle {
			firstPart = firstPart[:middle] + ".." + cursorColorReset
		} else if numberOfCharactors := utf8.RuneCountInString(firstPart); numberOfCharactors < middle {
			firstPart += strings.Repeat(" ", middle-numberOfCharactors)
			firstPart += cursorColorReset
		}

		lines = append(lines, firstPart+cacheString+loading+installing)
	}

	return tea.NewView("\n" + strings.Join(lines, "\n") + "\n" + help)
}
