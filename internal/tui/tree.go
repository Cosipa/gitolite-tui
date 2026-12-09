package tui

import (
	"maps"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

type repoTreeNode struct {
	name      string
	repoIndex int // -1 for a folder
	children  []*repoTreeNode
	folders   map[string]*repoTreeNode
}

type repoTreeRow struct {
	name, branch, continuation string
	folderPath                 string
	folded                     bool
	repoIndex                  int // -1 for a folder
}

func (n *repoTreeNode) add(path string, index int) {
	parts := strings.Split(path, "/")
	for _, part := range parts[:len(parts)-1] {
		folder := n.folders[part]
		if folder == nil {
			folder = &repoTreeNode{name: part, repoIndex: -1}
			if n.folders == nil {
				n.folders = make(map[string]*repoTreeNode)
			}
			n.folders[part] = folder
			n.children = append(n.children, folder)
		}
		n = folder
	}
	n.children = append(n.children, &repoTreeNode{name: parts[len(parts)-1], repoIndex: index})
}

func (m *Model) applyFilter() {
	needle := strings.ToLower(strings.TrimSpace(m.query))
	var root repoTreeNode
	for i, repo := range m.repos {
		if needle == "" || strings.Contains(strings.ToLower(repo.Name), needle) {
			root.add(repo.Name, i)
		}
	}
	m.repoRows = nil
	m.appendRepoRows(root.children, "", "", *m.currentFolds())
	m.cursor = min(m.cursor, max(0, len(m.repoRows)-1))
}

func (m *Model) applySearch() {
	// Searching reveals matching paths without discarding the normal tree folds.
	m.foldedInSearch = nil
	m.cursor = 0
	m.applyFilter()
	if strings.TrimSpace(m.query) != "" {
		for i, row := range m.repoRows {
			if row.repoIndex >= 0 {
				m.cursor = i
				break
			}
		}
	}
}

func (m *Model) currentFolds() *map[string]bool {
	if strings.TrimSpace(m.query) != "" {
		return &m.foldedInSearch
	}
	return &m.foldedFolders
}

func (m *Model) toggleFolder() bool {
	if m.cursor < 0 || m.cursor >= len(m.repoRows) {
		return false
	}
	row := m.repoRows[m.cursor]
	if row.repoIndex >= 0 {
		return false
	}
	folds := m.currentFolds()
	next := maps.Clone(*folds)
	if row.folded {
		delete(next, row.folderPath)
	} else {
		if next == nil {
			next = make(map[string]bool)
		}
		next[row.folderPath] = true
	}
	*folds = next
	m.applyFilter()
	return true
}

func (m *Model) appendRepoRows(nodes []*repoTreeNode, indent, parent string, folds map[string]bool) {
	for i, node := range nodes {
		row := repoTreeRow{name: node.name, repoIndex: node.repoIndex}
		if parent != "" {
			row.branch, row.continuation = indent+"├─ ", indent+"│  "
			if i == len(nodes)-1 {
				row.branch, row.continuation = indent+"└─ ", indent+"   "
			}
		}
		if node.repoIndex < 0 {
			row.folderPath = parent + node.name + "/"
			row.folded = folds[row.folderPath]
		}
		m.repoRows = append(m.repoRows, row)
		if node.repoIndex < 0 && !row.folded {
			m.appendRepoRows(node.children, row.continuation, row.folderPath, folds)
		}
	}
}

// Elide ancestors first in a narrow pane, leaving room for the name and branch tip.
func treePrefix(prefix string, limit int) string {
	if limit <= 0 {
		return ""
	}
	if cells := ansi.StringWidth(prefix); cells > limit {
		return "…" + ansi.Cut(prefix, cells-limit+1, cells)
	}
	return prefix
}
