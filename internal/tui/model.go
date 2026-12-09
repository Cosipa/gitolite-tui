package tui

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/gucheng01/gitolite-tui/internal/gitolite"
	"github.com/gucheng01/gitolite-tui/internal/repository"
)

type Model struct {
	client gitolite.Client
	store  repository.Store

	repos          []gitolite.Repository
	repoRows       []repoTreeRow
	foldedFolders  map[string]bool
	foldedInSearch map[string]bool
	cursor         int
	query          string
	search         bool
	commits        []repository.Commit
	active         string
	pendingLog     string
	logRequest     uint64
	status         string
	err            error
	footerRevision uint64
	loading        bool
	width          int
	height         int
	trash          []string
	trashCursor    int
	repoOffset     int
	trashOffset    int
	pendingG       bool
	showTrash      bool
	showHelp       bool
	helpOffset     int
	prompt         promptKind
	input          string
	inputCursor    int // Byte offset in the description draft.
	target         string
	description    descriptionPreview
}

type promptKind int

const (
	promptNone promptKind = iota
	promptCreate
	promptDescription
	promptTrash
	promptRestore
)

type reposMsg struct {
	repos  []gitolite.Repository
	status string
	err    error
}

type trashMsg struct {
	entries []string
	status  string
	err     error
}

type operationMsg struct {
	action string
	target string
	err    error
}

type logMsg struct {
	request uint64
	repo    string
	commits []repository.Commit
	err     error
	status  string
}

type statusMsg struct {
	text string
	err  error
}

type openTigMsg struct {
	cmd *exec.Cmd
	err error
}

type openSerieMsg struct {
	cmd *exec.Cmd
	err error
}

type cloneRequestMsg struct {
	cmd         *exec.Cmd
	destination string
	err         error
}

func New(client gitolite.Client, store repository.Store) Model {
	return Model{client: client, store: store, loading: true, status: "Loading repositories…"}
}

func (m Model) Init() tea.Cmd {
	return m.loadReposCmd()
}

func (m Model) loadReposCmd() tea.Cmd {
	return m.loadReposWithStatusCmd("")
}

func (m Model) loadReposWithStatusCmd(status string) tea.Cmd {
	return func() tea.Msg {
		repos, err := m.client.List(context.Background())
		return reposMsg{repos: repos, status: status, err: err}
	}
}

func (m Model) loadTrashCmd(status string) tea.Cmd {
	return func() tea.Msg {
		entries, err := m.client.ListTrash(context.Background())
		return trashMsg{entries: entries, status: status, err: err}
	}
}

func (m Model) createRepoCmd(repo string) tea.Cmd {
	return func() tea.Msg {
		err := m.client.Create(context.Background(), repo)
		return operationMsg{action: "create", target: repo, err: err}
	}
}

func (m Model) trashRepoCmd(repo string) tea.Cmd {
	return func() tea.Msg {
		err := m.client.Trash(context.Background(), repo)
		return operationMsg{action: "trash", target: repo, err: err}
	}
}

func (m Model) restoreRepoCmd(trashID string) tea.Cmd {
	return func() tea.Msg {
		err := m.client.Restore(context.Background(), trashID)
		return operationMsg{action: "restore", target: trashID, err: err}
	}
}

func (m Model) selected() (gitolite.Repository, bool) {
	if m.cursor < 0 || m.cursor >= len(m.repoRows) {
		return gitolite.Repository{}, false
	}
	index := m.repoRows[m.cursor].repoIndex
	if index < 0 {
		return gitolite.Repository{}, false
	}
	return m.repos[index], true
}

func (m Model) selectedTrash() (string, bool) {
	if m.trashCursor < 0 || m.trashCursor >= len(m.trash) {
		return "", false
	}
	return m.trash[m.trashCursor], true
}

func (m *Model) closePrompt() {
	m.prompt = promptNone
	m.input, m.inputCursor = "", 0
	m.target = ""
}

func (m *Model) closeLogPreview() {
	m.active, m.commits, m.pendingLog = "", nil, ""
}

func (m Model) requestLog(repo string, refresh bool) (Model, tea.Cmd) {
	m.logRequest++
	m.pendingLog = repo
	return m, func() tea.Msg {
		ctx := context.Background()
		status := "Loaded repository history"
		if refresh && m.store.Exists(repo) {
			if err := m.store.Refresh(ctx, repo); err != nil {
				return logMsg{request: m.logRequest, repo: repo, err: err}
			}
			status = "Refreshed repository history"
		} else if err := m.store.Ensure(ctx, repo, m.client.CloneURL(repo)); err != nil {
			return logMsg{request: m.logRequest, repo: repo, err: err}
		}
		commits, err := m.store.Log(ctx, repo)
		return logMsg{request: m.logRequest, repo: repo, commits: commits, err: err, status: status}
	}
}

func (m Model) cloneCmd(repo string) tea.Cmd {
	return func() tea.Msg {
		name := strings.TrimSuffix(filepath.Base(repo), ".git")
		if name == "" || name == "." {
			return cloneRequestMsg{err: fmt.Errorf("cannot derive clone directory from %q", repo)}
		}
		destination := filepath.Join(".", name)
		absolute, err := filepath.Abs(destination)
		if err != nil {
			return cloneRequestMsg{err: fmt.Errorf("resolve clone directory: %w", err)}
		}
		return cloneRequestMsg{cmd: m.store.CloneCommand(m.client.CloneURL(repo), destination), destination: absolute}
	}
}

func (m Model) copyCmd(text string) tea.Cmd {
	return func() tea.Msg {
		if err := copyClipboard(text); err != nil {
			return statusMsg{err: err}
		}
		return statusMsg{text: "Clone URL copied"}
	}
}

func (m Model) prepareTigCmd(repo string) tea.Cmd {
	return func() tea.Msg {
		cmd, err := m.store.TigCommand(repo)
		return openTigMsg{cmd: cmd, err: err}
	}
}

func (m Model) prepareSerieCmd(repo string) tea.Cmd {
	return func() tea.Msg {
		cmd, err := m.store.SerieCommand(repo)
		return openSerieMsg{cmd: cmd, err: err}
	}
}

func (m Model) updatePrompt(msg tea.KeyMsg) (Model, tea.Cmd) {
	if m.prompt == promptDescription {
		if m.description.saving && msg.Type != tea.KeyCtrlC {
			return m, nil
		}
		switch msg.Type {
		case tea.KeyCtrlC, tea.KeyEnter, tea.KeyEsc:
			// Handled by the shared prompt controls below.
		default:
			m.editDescriptionInput(msg)
			return m, nil
		}
	}
	switch msg.Type {
	case tea.KeyCtrlC:
		return m, tea.Quit
	case tea.KeyEsc:
		m.closePrompt()
		m.err = nil
		m.status = "Cancelled"
		return m, nil
	case tea.KeyBackspace, tea.KeyDelete:
		if m.prompt != promptRestore && m.input != "" {
			_, size := utf8.DecodeLastRuneInString(m.input)
			m.input = m.input[:len(m.input)-size]
		}
		return m, nil
	case tea.KeyRunes:
		if m.prompt != promptRestore {
			m.input += string(msg.Runes)
		}
		return m, nil
	case tea.KeyEnter:
		switch m.prompt {
		case promptCreate:
			repo := strings.TrimSpace(m.input)
			if repo == "" {
				m.err = errors.New("repository name cannot be empty")
				return m, nil
			}
			m.closePrompt()
			m.loading, m.err, m.status = true, nil, "Creating "+repo+"…"
			return m, m.createRepoCmd(repo)
		case promptDescription:
			description := strings.Join(strings.Fields(m.input), " ")
			if description == "" {
				m.err = errors.New("description cannot be empty")
				return m, nil
			}
			m.description.saving = true
			m.err, m.status = nil, "Updating description for "+m.target+"…"
			return m, m.setDescriptionCmd(m.target, description)
		case promptTrash:
			if strings.TrimSpace(m.input) != m.target {
				m.err = errors.New("repository name does not match")
				return m, nil
			}
			repo := m.target
			m.closePrompt()
			m.loading, m.err, m.status = true, nil, "Moving "+repo+" to trash…"
			return m, m.trashRepoCmd(repo)
		case promptRestore:
			trashID := m.target
			m.closePrompt()
			m.loading, m.err, m.status = true, nil, "Restoring "+trashID+"…"
			return m, m.restoreRepoCmd(trashID)
		}
	}
	return m, nil
}

func (m Model) updateTrash(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	if m.moveSelection(key) {
		return m, nil
	}
	switch key {
	case "ctrl+c", "q":
		return m, tea.Quit
	case "esc", "T":
		m.showTrash = false
		m.loading, m.err, m.status = true, nil, "Reloading repository list…"
		return m, m.loadReposCmd()
	case "R":
		m.loading, m.err, m.status = true, nil, "Reloading trash…"
		return m, m.loadTrashCmd("")
	case "r", "enter":
		if trashID, ok := m.selectedTrash(); ok {
			m.prompt = promptRestore
			m.target = trashID
			m.err = nil
			m.status = "Confirm restore"
		}
	}
	return m, nil
}

func (m Model) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	if expired, ok := message.(footerExpiredMsg); ok {
		if uint64(expired) == m.footerRevision && !m.footerPinned() {
			m.status, m.err = "", nil
		}
		return m, nil
	}
	previous := m.footerState()
	m, cmd := m.update(message)
	if m.description.open && !m.descriptionVisible() {
		m.description.open = false
	}
	repo, _ := m.selected()
	if m.showTrash || (m.active != "" && m.active != repo.Name) || (m.pendingLog != "" && m.pendingLog != repo.Name) {
		m.closeLogPreview()
	}
	m.syncViewport()
	cmd = m.scheduleFooterExpiry(message, previous, cmd)
	return m, cmd
}

func (m Model) update(message tea.Msg) (Model, tea.Cmd) {
	switch msg := message.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case reposMsg:
		m.loading = false
		m.err = msg.err
		if msg.err == nil {
			m.repos = make([]gitolite.Repository, 0, len(msg.repos))
			for _, repo := range msg.repos {
				if !repo.Wildcard && !strings.EqualFold(repo.Access, "rule") {
					m.repos = append(m.repos, repo)
				}
			}
			m.applyFilter()
			if msg.status != "" {
				m.status = msg.status
			} else {
				m.status = fmt.Sprintf("Found %d repositories", len(m.repos))
			}
		}
	case trashMsg:
		m.loading = false
		m.err = msg.err
		if msg.err == nil {
			m.trash = msg.entries
			if m.trashCursor >= len(m.trash) {
				m.trashCursor = max(0, len(m.trash)-1)
			}
			if msg.status != "" {
				m.status = msg.status
			} else {
				m.status = fmt.Sprintf("Found %d repositories in trash", len(msg.entries))
			}
		}
	case descriptionMsg:
		if msg.request == m.description.request && m.description.loading {
			m.description.loading = false
			m.description.text, m.description.err = msg.text, msg.err
		}
	case descriptionSavedMsg:
		if msg.request != m.description.request || !m.description.saving {
			break
		}
		m.description.saving = false
		m.err = msg.err
		if msg.err == nil {
			m.description.text = msg.text
			m.closePrompt()
			m.status = "Updated description for " + msg.repo
		}
	case operationMsg:
		m.loading = false
		m.err = msg.err
		if msg.err != nil {
			break
		}
		switch msg.action {
		case "create":
			m.loading = true
			return m, m.loadReposWithStatusCmd("Created " + msg.target)
		case "trash":
			m.loading = true
			m.closeLogPreview()
			return m, m.loadReposWithStatusCmd("Moved " + msg.target + " to trash")
		case "restore":
			m.loading = true
			return m, m.loadTrashCmd("Restored " + msg.target)
		}
	case logMsg:
		if m.pendingLog == "" || m.pendingLog != msg.repo || m.logRequest != msg.request {
			break
		}
		m.pendingLog = ""
		m.err = msg.err
		if msg.err == nil {
			m.active = msg.repo
			m.commits = msg.commits
			if len(msg.commits) == 0 {
				m.status = "No commits found. Press r to check again."
			} else {
				m.status = fmt.Sprintf("%s; %d commits shown", msg.status, len(msg.commits))
			}
		}
	case statusMsg:
		m.loading = false
		m.err = msg.err
		if msg.err == nil {
			m.status = msg.text
		}
	case openTigMsg:
		m.loading = false
		if msg.err != nil {
			m.err = msg.err
			break
		}
		return m, tea.ExecProcess(msg.cmd, func(err error) tea.Msg {
			if err != nil {
				return statusMsg{err: fmt.Errorf("tig: %w", err)}
			}
			return statusMsg{text: "Returned from tig"}
		})
	case openSerieMsg:
		m.loading = false
		if msg.err != nil {
			m.err = msg.err
			break
		}
		return m, tea.ExecProcess(msg.cmd, func(err error) tea.Msg {
			if err != nil {
				return statusMsg{err: fmt.Errorf("serie: %w", err)}
			}
			return statusMsg{text: "Returned from serie"}
		})
	case cloneRequestMsg:
		if msg.err != nil {
			m.loading = false
			m.err = msg.err
			break
		}
		return m, tea.ExecProcess(msg.cmd, func(err error) tea.Msg {
			if err != nil {
				return statusMsg{err: fmt.Errorf("git clone: %w", err)}
			}
			return statusMsg{text: "Cloned to " + msg.destination}
		})
	case tea.KeyMsg:
		if m.showHelp {
			return m.updateHelp(msg)
		}
		if m.prompt != promptNone {
			return m.updatePrompt(msg)
		}
		key := msg.String()
		if key == "?" && !m.search {
			m.pendingG = false
			m.showHelp, m.helpOffset = true, 0
			return m, nil
		}
		if m.showTrash {
			return m.updateTrash(msg)
		}
		if m.search {
			switch msg.Type {
			case tea.KeyEnter:
				m.search = false
			case tea.KeyBackspace, tea.KeyDelete:
				if m.query != "" {
					_, size := utf8.DecodeLastRuneInString(m.query)
					m.query = m.query[:len(m.query)-size]
					m.applySearch()
				}
			case tea.KeyCtrlU, tea.KeyEsc:
				m.search = msg.Type != tea.KeyEsc
				m.query = ""
				m.applySearch()
			case tea.KeyRunes:
				m.query += string(msg.Runes)
				m.applySearch()
			case tea.KeyCtrlC:
				return m, tea.Quit
			}
			return m, nil
		}

		if m.moveSelection(key) {
			return m, nil
		}
		switch key {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "n":
			m.prompt = promptCreate
			m.input, m.target, m.err = "", "", nil
			m.status = "Enter a wildcard repository name"
		case "T":
			m.description.open = false
			m.showTrash = true
			m.trashCursor, m.trashOffset = 0, 0
			m.loading, m.err, m.status = true, nil, "Loading trash…"
			return m, m.loadTrashCmd("")
		case "d":
			if repo, ok := m.selected(); ok {
				if repo.Wildcard {
					m.err = nil
					m.status = "Wildcard repository rules cannot be moved to trash"
					break
				}
				m.prompt = promptTrash
				m.input, m.target, m.err = "", repo.Name, nil
				m.status = "Type the full repository name to confirm"
			}
		case "e":
			return m.openOrEditDescription()
		case "/":
			m.description.open = false
			m.search = true
		case "esc":
			if m.query != "" {
				m.query = ""
				m.applySearch()
			} else if m.description.open {
				m.description.open = false
			} else {
				m.closeLogPreview()
			}
		case "enter":
			if m.toggleFolder() {
				break
			}
			if repo, ok := m.selected(); ok {
				if repo.Wildcard {
					m.err, m.active, m.commits = nil, "", nil
					m.status = "Wildcard repository rules do not have commit logs"
					break
				}
				m.err, m.status = nil, "Caching and loading "+repo.Name+"…"
				return m.requestLog(repo.Name, false)
			}
		case "r":
			if repo, ok := m.selected(); ok {
				if repo.Wildcard {
					m.err, m.active, m.commits = nil, "", nil
					m.status = "Wildcard repository rules cannot be refreshed"
					break
				}
				m.err, m.status = nil, "Refreshing "+repo.Name+"…"
				return m.requestLog(repo.Name, true)
			}
		case "R":
			m.description = descriptionPreview{request: m.description.request + 1}
			m.loading, m.err, m.status = true, nil, "Reloading repository list…"
			return m, m.loadReposCmd()
		case "c":
			if repo, ok := m.selected(); ok {
				return m, m.copyCmd(m.client.CloneURL(repo.Name))
			}
		case "l":
			if repo, ok := m.selected(); ok {
				m.loading, m.err, m.status = true, nil, "Cloning "+repo.Name+"…"
				return m, m.cloneCmd(repo.Name)
			}
		case "s":
			if repo, ok := m.selected(); ok {
				if repo.Wildcard {
					m.err = nil
					m.status = "Wildcard repository rules cannot be opened with serie"
					break
				}
				m.loading, m.err, m.status = true, nil, "Opening serie…"
				return m, m.prepareSerieCmd(repo.Name)
			}
		case "t":
			if repo, ok := m.selected(); ok {
				if repo.Wildcard {
					m.err = nil
					m.status = "Wildcard repository rules cannot be opened with tig"
					break
				}
				m.loading, m.err, m.status = true, nil, "Opening tig…"
				return m, m.prepareTigCmd(repo.Name)
			}
		}
	}
	return m, nil
}

// Read UTF-8 directly from stdin so neither a BOM nor the console code page
// changes the text. The value is data, never part of the PowerShell script.
const windowsClipboardScript = "$ErrorActionPreference = 'Stop'; [Console]::InputEncoding = [System.Text.UTF8Encoding]::new($false); Set-Clipboard -Value ([Console]::In.ReadToEnd())"

func copyClipboard(value string) error {
	type candidate struct {
		name string
		args []string
	}
	candidates := []candidate{{name: "wl-copy"}, {name: "xclip", args: []string{"-selection", "clipboard"}}, {name: "xsel", args: []string{"--clipboard", "--input"}}}
	switch runtime.GOOS {
	case "darwin":
		candidates = []candidate{{name: "pbcopy"}}
	case "windows":
		candidates = []candidate{{name: "powershell.exe", args: []string{"-NoProfile", "-NonInteractive", "-Command", windowsClipboardScript}}}
	}
	for _, item := range candidates {
		path, err := exec.LookPath(item.name)
		if err != nil {
			continue
		}
		cmd := exec.Command(path, item.args...)
		cmd.Stdin = strings.NewReader(value)
		if output, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("copy with %s: %w: %s", item.name, err, strings.TrimSpace(string(output)))
		}
		return nil
	}
	return fmt.Errorf("no clipboard command found")
}
