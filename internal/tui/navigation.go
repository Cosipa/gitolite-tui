package tui

const scrolloff = 3

type listState struct {
	cursor, offset *int
	rows           int
}

func (m *Model) listState() listState {
	if m.showTrash {
		return listState{cursor: &m.trashCursor, offset: &m.trashOffset, rows: len(m.trash)}
	}
	return listState{cursor: &m.cursor, offset: &m.repoOffset, rows: len(m.repoRows)}
}

func (m *Model) syncViewport() {
	list := m.listState()
	*list.offset = viewportStart(*list.offset, *list.cursor, list.rows, m.layout().listRows)
}

func viewportStart(start, cursor, count, rows int) int {
	if rows < 1 || count <= rows {
		return 0
	}
	start = min(max(0, start), count-rows)
	margin := min(scrolloff, (rows-1)/2)
	if cursor < start+margin {
		start = cursor - margin
	} else if cursor >= start+rows-margin {
		start = cursor - rows + margin + 1
	}
	return min(max(0, start), count-rows)
}

func (m *Model) moveSelection(key string) bool {
	list := m.listState()
	return m.moveCursor(key, list.cursor, max(0, list.rows-1), func() int { return m.layout().listRows })
}

func (m *Model) moveCursor(key string, cursor *int, last int, pageRows func() int) bool {
	pendingG := m.pendingG
	m.pendingG = key == "g" && !pendingG
	switch key {
	case "up", "k":
		*cursor--
	case "down", "j":
		*cursor++
	case "pgup", "ctrl+b":
		*cursor -= max(1, pageRows())
	case "pgdown", "ctrl+f":
		*cursor += max(1, pageRows())
	case "ctrl+u":
		*cursor -= max(1, pageRows()/2)
	case "ctrl+d":
		*cursor += max(1, pageRows()/2)
	case "home", "gg":
		*cursor = 0
	case "g":
		if pendingG {
			*cursor = 0
		}
	case "end", "G":
		*cursor = last
	default:
		return false
	}
	*cursor = min(max(0, *cursor), last)
	return true
}
