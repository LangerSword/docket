package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type screen int

const (
	screenHome screen = iota
	screenDecision
	screenConnect
	screenConfirm
	screenHelp
)

type checkDoneMsg struct {
	docket Docket
	err    error
}

type shipDoneMsg struct {
	record Record
	err    error
}

type verifyDoneMsg struct {
	valid   bool
	message string
	err     error
}

type demoDoneMsg struct{}

type Model struct {
	width  int
	height int

	screen screen
	demo   DemoFile
	docket Docket
	record *Record
	index  int

	config      UserConfig
	theme       string
	auditOpen   bool
	connectStep int
	homeIndex   int
	profileName string
	helpReturn  screen

	busy    bool
	spinner spinner.Model
	status  string
	err     string

	client     *Client
	live       bool
	apiBase    string
	target     Target
	signingKey string
	configPath string

	form      []textinput.Model
	formFocus int
	shipInput textinput.Model
	lastCheck time.Time
}

func NewModel(demo DemoFile, apiBase, configPath string) Model {
	if apiBase == "" {
		apiBase = os.Getenv("DOCKET_API")
	}
	if apiBase == "" {
		apiBase = defaultAPI
	}
	if configPath == "" {
		configPath = os.Getenv("DOCKET_CONFIG")
	}
	if configPath == "" {
		configPath = "demo/docket.release.toml"
	}

	cfg := loadUserConfig()
	applyTheme(cfg.Theme)
	form := newConnectForm(apiBase, configPath)
	ship := textinput.New()
	ship.Placeholder = "SHIP"
	ship.CharLimit = 8
	ship.Width = 18
	ship.Prompt = "> "

	spin := spinner.New()
	spin.Spinner = spinner.Dot
	spin.Style = lipgloss.NewStyle().Foreground(colPale)

	model := Model{
		screen:      screenHome,
		demo:        demo,
		docket:      demo.Release,
		record:      demo.Record,
		spinner:     spin,
		client:      newClient(apiBase),
		apiBase:     apiBase,
		configPath:  configPath,
		form:        form,
		shipInput:   ship,
		config:      cfg,
		theme:       cfg.Theme,
		profileName: "local",
		status:      "Choose the demo or connect a live Flagsmith.",
	}
	return model
}

func newConnectForm(apiBase, configPath string) []textinput.Model {
	fields := make([]textinput.Model, 7)
	for i := range fields {
		fields[i] = textinput.New()
		fields[i].CharLimit = 512
		fields[i].Width = 54
		fields[i].Prompt = "  "
	}
	fields[0].Placeholder = "http://127.0.0.1:8765 or the hosted API"
	fields[0].SetValue(os.Getenv("DOCKET_API"))
	if fields[0].Value() == "" {
		fields[0].SetValue(apiBase)
	}
	fields[1].Placeholder = "https://your-flagsmith.example"
	fields[1].SetValue(os.Getenv("DOCKET_BASE"))
	fields[2].Placeholder = "environment API key"
	fields[2].SetValue(os.Getenv("DOCKET_ENV"))
	fields[3].Placeholder = "admin API token (kept in memory)"
	fields[3].SetValue(os.Getenv("DOCKET_TOKEN"))
	fields[3].EchoMode = textinput.EchoPassword
	fields[4].Placeholder = "docket.release.toml"
	fields[4].SetValue(configPath)
	fields[5].Placeholder = "record signing key (kept in memory)"
	fields[5].SetValue(os.Getenv("DOCKET_SIGNING_KEY"))
	fields[5].EchoMode = textinput.EchoPassword
	fields[6].Placeholder = "profile name"
	fields[6].SetValue("local")
	return fields
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case tea.KeyMsg:
		return m.updateKey(msg)
	case tea.MouseMsg:
		return m.updateMouse(msg)
	case spinner.TickMsg:
		if !m.busy {
			return m, nil
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	case demoDoneMsg:
		m.busy = false
		m.docket = m.demo.Release
		m.record = m.demo.Record
		m.live = false
		m.index = 0
		m.auditOpen = false
		m.screen = screenDecision
		m.err = ""
		m.status = "Demo docket. Read only; nothing can be written."
		return m, nil
	case checkDoneMsg:
		m.busy = false
		m.lastCheck = time.Now()
		if msg.err != nil {
			m.err = msg.err.Error()
			m.status = "Check failed. Nothing was written."
			return m, nil
		}
		m.docket = msg.docket
		m.record = nil
		m.live = true
		m.index = 0
		m.auditOpen = false
		m.screen = screenDecision
		m.err = ""
		m.status = fmt.Sprintf("Live check complete. %s is %s.", msg.docket.Release, strings.ToLower(msg.docket.State))
		return m, nil
	case shipDoneMsg:
		m.busy = false
		if msg.err != nil {
			m.err = msg.err.Error()
			m.status = "Ship refused. No flags were changed."
			return m, nil
		}
		m.record = &msg.record
		m.err = ""
		m.status = "Release shipped. Signed record written."
		return m, nil
	case verifyDoneMsg:
		m.busy = false
		if msg.err != nil {
			m.err = msg.err.Error()
			m.status = "Verification failed."
			return m, nil
		}
		m.err = ""
		if msg.valid {
			m.status = "Record valid. Signature matches the docket."
		} else {
			m.status = "Record rejected. " + msg.message
		}
		return m, nil
	}
	return m, nil
}

func (m Model) updateMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if msg.Button != tea.MouseButtonWheelUp && msg.Button != tea.MouseButtonWheelDown {
		return m, nil
	}
	delta := 1
	if msg.Button == tea.MouseButtonWheelUp {
		delta = -1
	}
	switch m.screen {
	case screenHome:
		entries := m.homeEntries()
		if len(entries) > 0 {
			m.homeIndex = (m.homeIndex + delta + len(entries)) % len(entries)
		}
	case screenDecision:
		if len(m.docket.Cases) > 0 {
			m.index = (m.index + delta + len(m.docket.Cases)) % len(m.docket.Cases)
		}
	}
	return m, nil
}

func (m Model) updateKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	switch m.screen {
	case screenHome:
		return m.updateHomeKey(key)
	case screenDecision:
		return m.updateDecisionKey(key)
	case screenConnect:
		return m.updateConnectKey(msg, key)
	case screenConfirm:
		return m.updateConfirmKey(msg, key)
	case screenHelp:
		if key == "esc" || key == "?" {
			m.screen = m.helpReturn
		}
		return m, nil
	}
	return m, nil
}

func (m Model) updateHomeKey(key string) (tea.Model, tea.Cmd) {
	entries := m.homeEntries()
	switch key {
	case "q":
		return m, tea.Quit
	case "j", "down":
		if len(entries) > 0 {
			m.homeIndex = (m.homeIndex + 1) % len(entries)
		}
	case "k", "up":
		if len(entries) > 0 {
			m.homeIndex = (m.homeIndex - 1 + len(entries)) % len(entries)
		}
	case "enter":
		return m.openHomeSelection()
	case "d":
		for i, entry := range entries {
			if entry.Kind == homeDemo {
				m.homeIndex = i
				return m.openHomeSelection()
			}
		}
	case "n":
		for i, entry := range entries {
			if entry.Kind == homeNew {
				m.homeIndex = i
				return m.openHomeSelection()
			}
		}
	case "t":
		return m.cycleTheme()
	case "?":
		m.helpReturn = screenHome
		m.screen = screenHelp
	}
	return m, nil
}

func (m Model) updateDecisionKey(key string) (tea.Model, tea.Cmd) {
	if m.busy {
		if key == "q" {
			return m, tea.Quit
		}
		return m, nil
	}
	switch key {
	case "q":
		return m, tea.Quit
	case "b", "esc":
		m.screen = screenHome
		m.err = ""
	case "?":
		m.helpReturn = screenDecision
		m.screen = screenHelp
	case "c":
		m.screen = screenConnect
		m.connectStep = 0
		m.err = ""
		m.focusConnectStep()
		m.status = "Connect a target. The token stays in this process."
	case "j", "down", "right":
		if len(m.docket.Cases) > 0 {
			m.index = (m.index + 1) % len(m.docket.Cases)
		}
	case "k", "up", "left":
		if len(m.docket.Cases) > 0 {
			m.index = (m.index - 1 + len(m.docket.Cases)) % len(m.docket.Cases)
		}
	case "a":
		m.auditOpen = !m.auditOpen
		if m.auditOpen {
			m.status = "Audit expanded. Press a to fold it away."
		} else {
			m.status = "Audit folded. Press a to inspect every check."
		}
	case "r":
		if m.live {
			return m.startCheck()
		}
		m.busy = true
		m.err = ""
		m.status = "Reading the recorded docket..."
		return m, tea.Batch(m.spinner.Tick, tea.Tick(650*time.Millisecond, func(time.Time) tea.Msg {
			return demoDoneMsg{}
		}))
	case "s":
		return m.startShip()
	case "v":
		return m.startVerify()
	case "w":
		return m.writeRecord()
	case "t":
		return m.cycleTheme()
	}
	return m, nil
}

func (m Model) updateConnectKey(msg tea.KeyMsg, key string) (tea.Model, tea.Cmd) {
	if msg.Type == tea.KeyEnter {
		return m.nextConnectStep()
	}
	switch key {
	case "esc":
		if m.connectStep > 0 {
			m.connectStep--
			m.err = ""
			m.focusConnectStep()
			return m, nil
		}
		m.screen = screenHome
		m.status = "Connection cancelled."
		return m, nil
	case "tab":
		m.nextField(1)
		return m, nil
	case "shift+tab":
		m.nextField(-1)
		return m, nil
	case "enter":
		return m.nextConnectStep()
	default:
		var cmd tea.Cmd
		m.form[m.formFocus], cmd = m.form[m.formFocus].Update(msg)
		return m, cmd
	}
}

func (m Model) updateConfirmKey(msg tea.KeyMsg, key string) (tea.Model, tea.Cmd) {
	if msg.Type == tea.KeyEnter {
		if strings.TrimSpace(m.shipInput.Value()) != "SHIP" {
			m.err = "Type SHIP exactly before pressing enter."
			return m, nil
		}
		return m.submitShip()
	}
	switch key {
	case "esc":
		m.screen = screenDecision
		m.shipInput.Blur()
		m.shipInput.SetValue("")
		m.status = "Ship cancelled."
		return m, nil
	case "enter":
		if strings.TrimSpace(m.shipInput.Value()) != "SHIP" {
			m.err = "Type SHIP exactly before pressing enter."
			return m, nil
		}
		return m.submitShip()
	default:
		var cmd tea.Cmd
		m.shipInput, cmd = m.shipInput.Update(msg)
		return m, cmd
	}
}

func (m Model) stepFields() []int {
	switch m.connectStep {
	case 0:
		return []int{0, 1}
	case 1:
		return []int{2, 3}
	default:
		return []int{4, 5, 6}
	}
}

func (m *Model) focusConnectStep() {
	for i := range m.form {
		m.form[i].Blur()
	}
	fields := m.stepFields()
	m.formFocus = fields[0]
	m.form[m.formFocus].Focus()
}

func (m *Model) nextField(delta int) {
	fields := m.stepFields()
	pos := 0
	for i, index := range fields {
		if index == m.formFocus {
			pos = i
			break
		}
	}
	pos = (pos + delta + len(fields)) % len(fields)
	m.form[m.formFocus].Blur()
	m.formFocus = fields[pos]
	m.form[m.formFocus].Focus()
}

func (m Model) cycleTheme() (tea.Model, tea.Cmd) {
	m.theme = nextTheme(m.theme)
	applyTheme(m.theme)
	m.config.Theme = m.theme
	_ = saveUserConfig(m.config)
	m.status = "Theme: " + m.theme
	return m, nil
}
func (m Model) nextConnectStep() (tea.Model, tea.Cmd) {
	if !m.validateConnectStep() {
		return m, nil
	}
	if m.connectStep < 2 {
		m.connectStep++
		m.err = ""
		m.focusConnectStep()
		switch m.connectStep {
		case 1:
			m.status = "Target accepted. Add the environment key and admin token."
		case 2:
			m.status = "Credentials accepted. Choose the release config and a profile name."
		}
		return m, nil
	}
	return m.submitConnect()
}

func (m *Model) validateConnectStep() bool {
	value := func(i int) string { return strings.TrimSpace(m.form[i].Value()) }
	if m.connectStep == 0 {
		apiURL, apiErr := url.Parse(value(0))
		if apiErr != nil || (apiURL.Scheme != "http" && apiURL.Scheme != "https") || apiURL.Host == "" {
			m.err = "Step 1: the API must be a complete http:// or https:// URL."
			return false
		}
		baseURL, baseErr := url.Parse(value(1))
		if baseErr != nil || (baseURL.Scheme != "http" && baseURL.Scheme != "https") || baseURL.Host == "" {
			m.err = "Step 1: the Flagsmith base must be a complete https:// or http:// URL."
			return false
		}
		return true
	}
	if m.connectStep == 1 {
		if value(2) == "" || value(3) == "" {
			m.err = "Step 2: environment key and admin token are both required."
			return false
		}
		return true
	}
	if value(4) == "" {
		m.err = "Step 3: choose a release config path."
		return false
	}
	if _, err := os.ReadFile(value(4)); err != nil {
		m.err = "Step 3: cannot read config: " + err.Error()
		return false
	}
	return true
}

func (m Model) submitConnect() (tea.Model, tea.Cmd) {
	if !m.validateConnectStep() {
		return m, nil
	}
	m.form[m.formFocus].Blur()
	values := make([]string, len(m.form))
	for i := range m.form {
		values[i] = strings.TrimSpace(m.form[i].Value())
	}
	configPath := values[4]
	if resolved, err := filepath.Abs(configPath); err == nil {
		configPath = resolved
	}
	config, _ := os.ReadFile(configPath)
	m.client = newClient(values[0])
	m.apiBase = values[0]
	m.target = Target{
		API:         values[0],
		Base:        values[1],
		Environment: values[2],
		Token:       values[3],
		Config:      string(config),
		EventsURL:   strings.TrimRight(values[1], "/") + "/api/",
	}
	m.signingKey = values[5]
	m.configPath = configPath
	m.profileName = values[6]
	if m.profileName == "" {
		m.profileName = "local"
	}
	m.config.putProfile(profileFromTarget(m.profileName, m.target, m.configPath))
	m.config.Theme = m.theme
	_ = saveUserConfig(m.config)
	m.live = true
	m.screen = screenDecision
	m.index = 0
	m.auditOpen = false
	m.err = ""
	m.busy = true
	m.status = "Contacting Flagsmith through the Docket API..."
	return m, tea.Batch(m.spinner.Tick, checkCmd(m.client, m.target))
}

func (m Model) startCheck() (tea.Model, tea.Cmd) {
	if m.busy {
		return m, nil
	}
	if m.target.Base == "" {
		m.screen = screenConnect
		m.connectStep = 0
		m.focusConnectStep()
		m.status = "Connect a target first."
		return m, nil
	}
	m.busy = true
	m.screen = screenDecision
	m.err = ""
	m.status = "Reading Flagsmith through the Docket API..."
	return m, tea.Batch(m.spinner.Tick, checkCmd(m.client, m.target))
}

func (m Model) startShip() (tea.Model, tea.Cmd) {
	if m.busy {
		return m, nil
	}
	if !m.live {
		m.status = "Demo mode is read only. Connect a live target to ship."
		return m, nil
	}
	if m.docket.State != "cleared" {
		m.status = "Ship is locked. " + strings.ToUpper(m.docket.State) + " is not a cleared release."
		return m, nil
	}
	m.screen = screenConfirm
	m.shipInput.SetValue("")
	m.shipInput.Focus()
	m.err = ""
	return m, nil
}

func (m Model) submitShip() (tea.Model, tea.Cmd) {
	if !m.live {
		m.screen = screenDecision
		return m, nil
	}
	if strings.TrimSpace(m.signingKey) == "" {
		m.err = "A signing key is required. Reconnect and add it."
		m.screen = screenDecision
		return m, nil
	}
	m.shipInput.Blur()
	m.screen = screenDecision
	m.busy = true
	m.err = ""
	m.status = "Writing flags and signing the docket..."
	return m, tea.Batch(m.spinner.Tick, shipCmd(m.client, m.target, m.signingKey))
}

func (m Model) startVerify() (tea.Model, tea.Cmd) {
	if m.busy {
		return m, nil
	}
	if m.record == nil {
		m.status = "No record in this session yet."
		return m, nil
	}
	if !m.live {
		m.status = "The demo record is signed; press w to write it out."
		return m, nil
	}
	if strings.TrimSpace(m.signingKey) == "" {
		m.status = "Add a signing key in c to verify this record."
		return m, nil
	}
	m.busy = true
	m.err = ""
	m.status = "Verifying the signed record..."
	return m, tea.Batch(m.spinner.Tick, verifyCmd(m.client, *m.record, m.signingKey))
}

func (m Model) writeRecord() (tea.Model, tea.Cmd) {
	if m.record == nil {
		m.status = "No record to write."
		return m, nil
	}
	raw, err := json.MarshalIndent(m.record, "", "  ")
	if err != nil {
		m.err = err.Error()
		return m, nil
	}
	path := "docket-record.json"
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		m.err = "Cannot write record: " + err.Error()
		return m, nil
	}
	m.status = "Record written to " + path
	return m, nil
}

func checkCmd(client *Client, target Target) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
		defer cancel()
		docket, err := client.check(ctx, target)
		return checkDoneMsg{docket: docket, err: err}
	}
}

func shipCmd(client *Client, target Target, key string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
		defer cancel()
		record, err := client.ship(ctx, target, key)
		return shipDoneMsg{record: record, err: err}
	}
}

func verifyCmd(client *Client, record Record, key string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		valid, message, err := client.verify(ctx, record, key)
		return verifyDoneMsg{valid: valid, message: message, err: err}
	}
}

func (m Model) View() string {
	if m.width == 0 || m.height == 0 {
		return "loading docket..."
	}
	header := m.headerView()
	footer := m.footerView()
	bodyHeight := m.height - lipgloss.Height(header) - lipgloss.Height(footer)
	if bodyHeight < 6 {
		bodyHeight = 6
	}
	var body string
	switch m.screen {
	case screenHome:
		body = m.homeView(bodyHeight)
	case screenConnect:
		body = m.connectView(bodyHeight)
	case screenConfirm:
		body = m.confirmView(bodyHeight)
	case screenHelp:
		body = m.helpView(bodyHeight)
	default:
		body = m.mainView(bodyHeight)
	}
	return lipgloss.JoinVertical(lipgloss.Left, header, fitBlock(body, m.width, bodyHeight), footer)
}

func (m Model) headerView() string {
	state := m.docket.State
	if state == "" {
		state = "not_ready"
	}
	mode := "DEMO"
	if m.live {
		mode = "LIVE"
	}
	left := styleBrand.Render("docket.")
	switch m.screen {
	case screenHome:
		left += stylePale.Render("  release room")
	case screenConnect:
		left += stylePale.Render("  connect")
	case screenHelp:
		left += stylePale.Render("  help")
	default:
		left += "  " + stateStamp(state) + styleBold.Render(m.docket.Release)
	}
	right := stylePale.Render(mode) + styleMuted.Render("  "+m.theme)
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right) - 4
	if gap < 1 {
		gap = 1
		right = ""
	}
	line := " " + left + strings.Repeat(" ", gap) + right + " "
	rule := styleDim.Render(strings.Repeat("─", max(1, m.width)))
	return styleHeader.Render(fitLine(line, m.width)) + "\n" + rule
}

func (m Model) footerView() string {
	status := m.status
	if m.busy {
		status = m.spinner.View() + " " + m.status
	}
	if m.err != "" {
		status = m.err
	}
	statusStyle := styleFooter
	if m.err != "" {
		statusStyle = styleRedLt
	}
	first := statusStyle.Render(" " + fitLine(status, max(10, m.width-2)))
	keys := ""
	switch m.screen {
	case screenHome:
		keys = "j/k select   enter open   n new   d demo   t theme   ? help   q quit"
	case screenConnect:
		keys = "tab next   enter continue   esc back"
	case screenConfirm:
		keys = "enter ship   esc cancel"
	case screenHelp:
		keys = "esc close"
	default:
		keys = "j/k case   a audit   r check   s ship   v verify   b back   ? help"
	}
	if m.width < 92 {
		switch m.screen {
		case screenHome:
			keys = "j/k  enter  n new  t theme  ? help  q"
		case screenDecision:
			keys = "j/k  a audit  r  s  b back  ?"
		}
	}
	if m.width < 64 {
		switch m.screen {
		case screenHome:
			keys = "j/k  enter  ?  q"
		case screenDecision:
			keys = "j/k  a  r  s  b  ?"
		case screenConnect:
			keys = "tab  enter  esc"
		case screenConfirm:
			keys = "enter  esc"
		}
	}
	return first + "\n" + styleMuted.Render(" "+fitLine(keys, max(10, m.width-2)))
}

func (m Model) mainView(height int) string {
	leftWidth, rightWidth := 28, 32
	if m.width < 150 {
		rightWidth = 0
	}
	if m.width < 90 {
		leftWidth = 0
	}
	separators := 0
	if leftWidth > 0 {
		separators++
	}
	if rightWidth > 0 {
		separators++
	}
	centerWidth := m.width - leftWidth - rightWidth - separators
	if centerWidth < 30 {
		centerWidth = m.width
		leftWidth, rightWidth = 0, 0
	}
	parts := []string{}
	if leftWidth > 0 {
		parts = append(parts, fitBlock(m.caseRail(leftWidth, height), leftWidth, height))
		parts = append(parts, styleDim.Render(strings.Repeat("│\n", height)))
	}
	if leftWidth == 0 {
		strip := m.caseStrip(centerWidth)
		centerHeight := height - 2
		if centerHeight < 8 {
			centerHeight = height
			strip = ""
		}
		body := m.decisionView(centerWidth, centerHeight)
		if strip != "" {
			body = lipgloss.JoinVertical(lipgloss.Left, strip, body)
		}
		parts = append(parts, fitBlock(body, centerWidth, height))
	} else {
		parts = append(parts, fitBlock(m.decisionView(centerWidth, height), centerWidth, height))
	}
	if rightWidth > 0 {
		parts = append(parts, styleDim.Render(strings.Repeat("│\n", height)))
		parts = append(parts, fitBlock(m.evidenceView(rightWidth, height), rightWidth, height))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, parts...)
}

func (m Model) caseRail(width, height int) string {
	lines := []string{}
	lines = append(lines, styleMuted.Render(" RELEASE"))
	lines = append(lines, " "+styleBold.Render(m.docket.Release))
	lines = append(lines, " "+stateStyle(m.docket.State).Render(stateLabel(m.docket.State)+" / EXIT "+fmt.Sprintf("%d", m.docket.ExitCode)))
	lines = append(lines, styleDim.Render(strings.Repeat("─", max(4, width-2))))
	cleared := 0
	for i := range m.docket.Cases {
		c := &m.docket.Cases[i]
		if c.State == "winner" && !c.Blocked {
			cleared++
		}
		marker := "  "
		if i == m.index {
			marker = styleRed.Render("▌ ")
		}
		title := fmt.Sprintf("[%d] %s", c.ID, c.Label)
		lines = append(lines, marker+fitLine(title, width-3))
		_, inference, _ := c.leader()
		detail := fmt.Sprintf("    %s  %s", stateLabel(c.State), pct(inference.Lift))
		lines = append(lines, styleMuted.Render(fitLine(detail, width-1)))
	}
	lines = append(lines, styleDim.Render(strings.Repeat("─", max(4, width-2))))
	lines = append(lines, fmt.Sprintf(" %s of %s cleared", num(cleared), num(len(m.docket.Cases))))
	if m.record != nil {
		lines = append(lines, styleMint.Render(" record signed"))
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	return strings.Join(lines[:min(len(lines), height)], "\n")
}

func (m Model) caseStrip(width int) string {
	if len(m.docket.Cases) == 0 {
		return ""
	}
	items := []string{}
	for i := range m.docket.Cases {
		c := &m.docket.Cases[i]
		item := fmt.Sprintf("[%d] %s", c.ID, c.Label)
		if i == m.index {
			items = append(items, styleRed.Render("▸ "+item))
		} else {
			items = append(items, styleMuted.Render(item))
		}
	}
	return " " + fitLine(strings.Join(items, "  ·  "), width-2)
}

func (m Model) decisionView(width, height int) string {
	c := m.docket.caseAt(m.index)
	inner := width - 8
	if inner < 22 {
		inner = max(12, width-4)
	}
	lines := []string{}
	lines = append(lines, styleMuted.Render(" RELEASE DOCKET / CASE "+fmt.Sprintf("%d", caseID(c))))
	lines = append(lines, "")
	if c == nil {
		lines = append(lines, styleBold.Render(" No cases in this release."))
		return stylePanel.Width(max(10, width-4)).Height(height).Render(strings.Join(lines, "\n"))
	}
	lines = append(lines, styleBold.Render(fitLine(strings.ToUpper(c.Label), inner)))
	lines = append(lines, stateStamp(c.State))
	lines = append(lines, "")
	leader, inference, _ := c.leader()
	lines = append(lines, styleBold.Render(pct(inference.Lift))+styleMuted.Render(" lift versus control"))
	if leader != "" {
		lines = append(lines, styleMuted.Render(" leading arm: "+leader))
	}
	lines = append(lines, "")
	lines = append(lines, " "+m.intervalBar(c, inner-2))
	lines = append(lines, styleMuted.Render(fmt.Sprintf(" 95%% interval %s to %s", pct(inference.CILow), pct(inference.CIHigh))))
	lines = append(lines, "")
	lines = append(lines, fitLine(fmt.Sprintf(" chance %s   shoppers %s   audit %d pass", pct(inference.ChanceToWin), num(c.shoppers()), c.checksBy("pass")), inner))
	lines = append(lines, styleDim.Render(strings.Repeat("─", inner)))
	for _, reason := range first(c.Verdict.reasons(), 2) {
		lines = append(lines, styleInk.Render(" · ")+styleMuted.Render(fitLine(reason, inner-3)))
	}
	lines = append(lines, "")
	if m.auditOpen {
		lines = append(lines, styleMuted.Render(" AUDIT  ·  a to fold"))
		for _, check := range c.Checks {
			status := strings.ToUpper(check.Status)
			statusText := styleGreen.Render(status)
			if check.Status != "pass" {
				statusText = styleRed.Render(status)
			}
			lines = append(lines, " "+statusText+" "+styleMuted.Render(fitLine(check.Name, inner-8)))
		}
	} else {
		lines = append(lines, styleMuted.Render(fmt.Sprintf(" AUDIT  %d pass  ·  a to expand", c.checksBy("pass"))))
	}
	if m.record != nil {
		lines = append(lines, "")
		lines = append(lines, styleMuted.Render(fitLine(" record "+m.record.Signature.KeyID+"  ·  v verify  ·  w write", inner)))
	}
	lines = append(lines, "")
	lines = append(lines, styleMuted.Render(" NEXT"))
	next := "Connect a live Flagsmith target to ship."
	if m.live {
		if m.docket.State == "cleared" {
			next = "Press s to ship; the release is cleared."
		} else {
			next = "Fix the blocking case, then press r to re-run the check."
		}
	}
	lines = append(lines, styleBold.Render(fitLine(next, inner)))
	if m.err != "" {
		lines = append(lines, "")
		lines = append(lines, styleRed.Render(fitLine(m.err, inner)))
	}
	return stylePanel.Width(max(10, width-4)).Height(height).Render(strings.Join(lines, "\n"))
}

func (m Model) evidenceView(width, height int) string {
	lines := []string{}
	lines = append(lines, styleMuted.Render(" RECORD"))
	if m.record == nil {
		lines = append(lines, " none yet")
		lines = append(lines, styleMuted.Render(" check a release to build"))
	} else {
		lines = append(lines, " "+styleBold.Render(m.record.Release))
		lines = append(lines, " "+styleGreen.Render(stateLabel(m.record.Aggregate.State)+" / EXIT "+fmt.Sprintf("%d", m.record.Aggregate.ExitCode)))
		lines = append(lines, " key "+m.record.Signature.KeyID)
		lines = append(lines, " alg "+m.record.Signature.Alg)
		lines = append(lines, styleMuted.Render(" v verify  w write"))
	}
	lines = append(lines, "")
	lines = append(lines, styleMuted.Render(" SESSION"))
	mode := "demo / read only"
	if m.live {
		mode = "live / memory only"
	}
	lines = append(lines, " "+mode)
	lines = append(lines, " "+endpoint(m.apiBase))
	lines = append(lines, "")
	lines = append(lines, styleMuted.Render(" FLAGS"))
	lines = append(lines, " written only after")
	lines = append(lines, " a typed SHIP")
	lines = append(lines, "")
	lines = append(lines, styleMuted.Render(" STATE LEGEND"))
	lines = append(lines, " "+styleGreen.Render("winner")+"  cleared")
	lines = append(lines, " "+styleRed.Render("guardrail")+"  blocked")
	lines = append(lines, " "+styleMuted.Render("collecting  wait"))
	for len(lines) < height {
		lines = append(lines, "")
	}
	return strings.Join(lines[:min(len(lines), height)], "\n")
}

func (m Model) intervalBar(c *Case, width int) string {
	_, inference, ok := c.leader()
	if !ok || inference.CILow == nil || inference.CIHigh == nil || inference.Lift == nil {
		return styleMuted.Render(strings.Repeat("·", max(8, width)))
	}
	lo, hi := *inference.CILow, *inference.CIHigh
	point := *inference.Lift
	span := hi - lo
	if span == 0 {
		span = 1
	}
	lowPx := int((lo + 0.5) * float64(width))
	highPx := int((hi + 0.5) * float64(width))
	pointPx := int((point + 0.5) * float64(width))
	lowPx = clamp(lowPx, 0, width-1)
	highPx = clamp(highPx, lowPx, width-1)
	pointPx = clamp(pointPx, lowPx, highPx)
	var b strings.Builder
	for i := 0; i < width; i++ {
		switch {
		case i == pointPx:
			b.WriteString(styleRed.Render("│"))
		case i >= lowPx && i <= highPx:
			b.WriteString(styleMint.Render("█"))
		default:
			b.WriteString(styleDim.Render("░"))
		}
	}
	return b.String()
}

func (m Model) connectView(height int) string {
	width := min(78, max(48, m.width-8))
	steps := []string{"API", "TARGET", "RELEASE"}
	var progress []string
	for i, step := range steps {
		if i == m.connectStep {
			progress = append(progress, styleRed.Render("● "+step))
		} else if i < m.connectStep {
			progress = append(progress, styleGreen.Render("✓ "+step))
		} else {
			progress = append(progress, styleMuted.Render("○ "+step))
		}
	}
	lines := []string{
		styleBold.Render(fmt.Sprintf(" CONNECT  /  STEP %d OF 3", m.connectStep+1)),
		" " + strings.Join(progress, styleDim.Render("  ─  ")),
		"",
	}
	switch m.connectStep {
	case 0:
		lines = append(lines, styleMuted.Render(" Where should Docket send the request?"))
		lines = append(lines, styleMuted.Render(fitLine(" Hosted API  o4a2j9qqle.execute-api.ap-south-1.amazonaws.com/Prod", width-10)))
	case 1:
		lines = append(lines, styleMuted.Render(" Which Flagsmith environment should be read?"))
		lines = append(lines, styleMuted.Render(" The token is kept in this process and never written to the profile."))
	case 2:
		lines = append(lines, styleMuted.Render(" Which release should be checked?"))
		lines = append(lines, styleMuted.Render(" The signing key is only needed for ship and verify."))
	}
	lines = append(lines, "")
	labels := []string{"Docket API", "Flagsmith", "Env key", "Token", "Config", "Signing key", "Profile"}
	for _, i := range m.stepFields() {
		label := fmt.Sprintf("%-12s", labels[i])
		cursor := "  "
		labelStyle := styleMuted
		if i == m.formFocus {
			cursor = styleRed.Render("▸ ")
			labelStyle = styleRed
		}
		m.form[i].Width = max(14, width-26)
		lines = append(lines, cursor+labelStyle.Render(label)+m.form[i].View())
	}
	lines = append(lines, "")
	lines = append(lines, styleDim.Render(strings.Repeat("─", width-8)))
	lines = append(lines, styleMuted.Render(" tab next   enter continue   esc back"))
	if m.err != "" {
		lines = append(lines, styleRed.Render(fitLine(m.err, width-6)))
	}
	panel := stylePanel.Width(max(10, width-4)).Render(strings.Join(lines, "\n"))
	return lipgloss.Place(max(1, m.width-1), height, lipgloss.Center, lipgloss.Top, panel)
}
func (m Model) confirmView(height int) string {
	width := min(64, max(44, m.width-8))
	c := m.docket.caseAt(m.index)
	lines := []string{
		styleBold.Render(" SHIP THIS RELEASE?"),
		"",
		" release  " + styleBold.Render(m.docket.Release),
		" cases    " + fmt.Sprintf("%d", len(m.docket.Cases)),
		" state    " + styleGreen.Render(strings.ToUpper(m.docket.State)),
		"",
		styleRed.Render(" This writes flags on the target above."),
		styleMuted.Render(" The docket is signed and appended after the write."),
		"",
	}
	if c != nil {
		lines = append(lines, " first case  "+fmt.Sprintf("%d / %s / %s", c.ID, c.Label, stateLabel(c.State)))
	}
	lines = append(lines, "", " Type SHIP to confirm", " "+m.shipInput.View())
	if m.err != "" {
		lines = append(lines, "", styleRed.Render(m.err))
	}
	lines = append(lines, "", styleMuted.Render(" enter ship   esc cancel"))
	panel := stylePanel.Width(max(10, width-4)).Render(strings.Join(lines, "\n"))
	return lipgloss.Place(max(1, m.width-1), height, lipgloss.Center, lipgloss.Top, panel)
}

func (m Model) helpView(height int) string {
	width := min(72, max(44, m.width-8))
	lines := []string{
		styleBold.Render(" KEYS"),
		"",
		styleMuted.Render(" HOME"),
		" j / k       move through profiles and demo",
		" enter       open the selected item",
		" n           new connection",
		" d           open the recorded demo",
		" t           switch theme",
		"",
		styleMuted.Render(" DECISION"),
		" j / k       previous or next case",
		" a           expand or fold the audit",
		" r           re-run the check",
		" s           ship a cleared live release",
		" v           verify the signed record",
		" w           write the record to disk",
		" b           back to the release room",
		"",
		styleMuted.Render(" A check never writes flags."),
		styleMuted.Render(" A ship requires a typed SHIP and a cleared docket."),
		styleMuted.Render(" Tokens live in the process, never in the profile file."),
		"",
		styleMuted.Render(" esc close"),
	}
	panel := stylePanel.Width(max(10, width-4)).Render(strings.Join(lines, "\n"))
	return lipgloss.Place(max(1, m.width-1), height, lipgloss.Center, lipgloss.Top, panel)
}
