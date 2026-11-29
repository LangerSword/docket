package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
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
	screenPicker
	screenLedger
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

	config       UserConfig
	theme        string
	auditOpen    bool
	connectStep  int
	homeIndex    int
	profileName  string
	helpReturn   screen
	pickerKind   string
	pickerIndex  int
	pickerReturn screen

	busy      bool
	busyFrame int
	spinner   spinner.Model
	status    string
	err       string

	client     *Client
	live       bool
	apiBase    string
	target     Target
	signingKey string
	configPath string

	form      []textinput.Model
	formFocus int
	shipInput textinput.Model
	command   textinput.Model
	filter    string
	lastCheck time.Time

	ledger      []LedgerEntry
	ledgerWarn  []string
	ledgerIndex int
	// shipping is true from the moment flags may be written until the server answers. Quitting
	// then would lose the signed record of a change that may already have been made.
	shipping bool
	shipped  bool
	scroll   int
	// scrollInfo is shared by every copy of the model. View records how many rows the panel
	// has and how many the content needs, so PgUp and PgDn clamp against what is on screen.
	scrollInfo *scrollState

	// The workspace: pane 0 is the experiments, 1 the audit. The palette is the optional typed
	// prompt; hits and hover are written by View and read by the mouse.
	history     []LedgerEntry // newest first, for the release tab
	pane        int
	checkIndex  int
	palette     bool
	paletteMode string
	hits        *hitMap
	hoverX      int
	hoverY      int
}

type scrollState struct{ avail, total int }

// scrolled shows `avail` rows of a taller panel starting at the scroll offset, with an arrow row
// wherever content continues. Rows are never silently cut off.
func (m Model) scrolled(lines []string, avail int) []string {
	avail = max(1, avail)
	if m.scrollInfo != nil {
		m.scrollInfo.avail, m.scrollInfo.total = avail, len(lines)
	}
	if len(lines) <= avail {
		return lines
	}
	maxOffset := len(lines) - avail
	offset := clamp(m.scroll, 0, maxOffset)
	view := append([]string{}, lines[offset:offset+avail]...)
	if offset > 0 {
		view[0] = styleMuted.Render(" ↑ pgup for earlier")
	}
	if offset < maxOffset {
		view[len(view)-1] = styleMuted.Render(" ↓ pgdn for more")
	}
	return view
}

// lineScroll moves one row.
func (m Model) lineScroll(delta int) int {
	if m.scrollInfo == nil || m.scrollInfo.total <= m.scrollInfo.avail {
		return 0
	}
	return clamp(m.scroll+delta, 0, m.scrollInfo.total-m.scrollInfo.avail)
}

// pageScroll moves one page, leaving two rows of overlap for the arrow rows.
func (m Model) pageScroll(direction int) int {
	if m.scrollInfo == nil || m.scrollInfo.total <= m.scrollInfo.avail {
		return 0
	}
	step := max(1, m.scrollInfo.avail-2)
	return clamp(m.scroll+direction*step, 0, m.scrollInfo.total-m.scrollInfo.avail)
}

// composerScreen reports whether the optional typed prompt is open on a workspace tab.
func (m Model) composerScreen() bool {
	return m.palette && m.roomScreen()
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
	cfg.Theme = themeAt(cfg.Theme).Name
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

	command := textinput.New()
	command.Prompt = ""
	command.Placeholder = "type a command · help"
	command.CharLimit = 180
	command.Width = 60

	model := Model{
		scrollInfo:  &scrollState{},
		hits:        &hitMap{},
		hoverX:      -1,
		hoverY:      -1,
		screen:      screenDecision,
		demo:        demo,
		docket:      demo.Release,
		record:      demo.Record,
		spinner:     spin,
		client:      newClient(apiBase),
		apiBase:     apiBase,
		configPath:  configPath,
		form:        form,
		shipInput:   ship,
		command:     command,
		config:      cfg,
		theme:       cfg.Theme,
		profileName: "local",
		status:      "The recorded demo release. Arrows select, click anything, ? lists every key.",
	}
	model.loadHistory()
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

func (m Model) Init() tea.Cmd { return nil }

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
		m.busyFrame++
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
		m.focusCommand()
		m.err = ""
		m.status = "Demo docket. Read only; nothing can be written."
		return m, nil
	case checkDoneMsg:
		m.busy = false
		m.shipped = false
		m.scroll = 0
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
		m.focusCommand()
		m.err = ""
		m.status = fmt.Sprintf("Live check complete. %s is %s.", msg.docket.Release, strings.ToLower(msg.docket.State))
		return m, nil
	case shipDoneMsg:
		m.busy = false
		m.shipping = false
		if msg.err != nil {
			m.err = msg.err.Error()
			m.status = "Ship refused. No flags were changed."
			return m, nil
		}
		m.record = &msg.record
		m.shipped = true
		m.err = ""
		raw, _ := json.Marshal(msg.record)
		path := ledgerPath()
		if _, err := appendLedger(path, raw); err != nil {
			m.err = "Shipped, but the ledger write failed: " + err.Error() + ". Type write to save the record."
			m.status = "Release shipped."
			return m, nil
		}
		m.status = "Release shipped. Signed record saved to " + path
		m.loadHistory()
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

func (m Model) updateKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+c" {
		if m.shipping {
			m.status = "A ship is in flight and cannot be cancelled. Wait for the result."
			return m, nil
		}
		return m, tea.Quit
	}
	if m.composerScreen() {
		return m.updatePaletteKey(msg, key)
	}
	if m.roomScreen() {
		return m.updateRoomKey(msg, key)
	}
	switch m.screen {
	case screenConnect:
		return m.updateConnectKey(msg, key)
	case screenConfirm:
		return m.updateConfirmKey(msg, key)
	case screenHelp:
		switch key {
		case "esc", "?", "q":
			m.screen = m.helpReturn
			m.scroll = 0
			if m.composerScreen() {
				m.focusCommand()
			}
		case "pgup", "ctrl+u":
			m.scroll = m.pageScroll(-1)
		case "pgdown", "ctrl+d":
			m.scroll = m.pageScroll(1)
		case "up", "k":
			m.scroll = m.lineScroll(-1)
		case "down", "j":
			m.scroll = m.lineScroll(1)
		}
		return m, nil
	case screenPicker:
		return m.updatePickerKey(msg, key)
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
		m.focusCommand()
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
		m.focusCommand()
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
	m.focusCommand()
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
	if m.shipped {
		m.status = "Ship is locked. This release was already shipped; type check to read its new state."
		return m, nil
	}
	if m.docket.State != "cleared" {
		m.status = "Ship is locked. " + strings.ToUpper(m.docket.State) + " is not a cleared release."
		return m, nil
	}
	m.screen = screenConfirm
	m.blurCommand()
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
	m.focusCommand()
	m.busy = true
	m.shipping = true
	m.err = ""
	m.status = "Writing flags and signing the docket..."
	return m, tea.Batch(m.spinner.Tick, shipCmd(m.client, m.target, m.signingKey))
}

func (m Model) startVerify() (tea.Model, tea.Cmd) {
	if m.busy {
		return m, nil
	}
	if m.screen == screenLedger {
		return m.verifyLedger()
	}
	if m.record == nil {
		m.status = "No record in this session yet."
		return m, nil
	}
	if !m.live {
		m.status = "The demo record is signed; type write to save it."
		return m, nil
	}
	if strings.TrimSpace(m.signingKey) == "" {
		m.status = "Type new and add a signing key to verify this record."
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
	if m.width < minWidth || m.height < minHeight {
		return clampScreen(m.tooSmallView(), m.width, m.height)
	}
	// compose() is meant to fit on its own; the clamp is the last line of defence, not the layout.
	return clampScreen(m.compose(), m.width, m.height)
}

// The smallest terminal the layout is designed for. Below it the app says so plainly instead
// of drawing a broken screen.
const (
	minWidth  = 40
	minHeight = 14
)

func (m Model) tooSmallView() string {
	return strings.Join([]string{
		styleAccent.Render("docket"),
		styleMuted.Render(fmt.Sprintf("needs %dx%d, this is %dx%d", minWidth, minHeight, m.width, m.height)),
		styleMuted.Render("enlarge the window"),
	}, "\n")
}

// intervalBar draws the 95% interval on a number line that always contains zero and the lift:
// ┆ marks zero effect, █ the interval and │ the lift. Where two marks share a cell the lift wins,
// then zero, then the interval.
func (m Model) intervalBar(c *Case, width int) string {
	width = max(8, width)
	_, inference, ok := c.leader()
	if !ok || inference.CILow == nil || inference.CIHigh == nil || inference.Lift == nil {
		return styleMuted.Render(strings.Repeat("·", width))
	}
	lo, hi, point := *inference.CILow, *inference.CIHigh, *inference.Lift
	for _, v := range []float64{lo, hi, point} {
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 1e6 {
			return styleMuted.Render(strings.Repeat("·", width))
		}
	}
	rangeLo, rangeHi := math.Min(0, math.Min(lo, point)), math.Max(0, math.Max(hi, point))
	pad := (rangeHi - rangeLo) * 0.08
	if pad <= 0 {
		pad = 0.01
	}
	rangeLo, rangeHi = rangeLo-pad, rangeHi+pad
	cell := func(v float64) int {
		return clamp(int(math.Round((v-rangeLo)/(rangeHi-rangeLo)*float64(width-1))), 0, width-1)
	}
	lowCell, highCell, pointCell, zeroCell := cell(lo), cell(hi), cell(point), cell(0)
	var b strings.Builder
	for i := 0; i < width; i++ {
		switch {
		case i == pointCell:
			b.WriteString(styleRed.Render("│"))
		case i == zeroCell:
			b.WriteString(styleMuted.Render("┆"))
		case i >= lowCell && i <= highCell:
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
	panel := renderPanel(max(10, width-4), 0, strings.Join(lines, "\n"))
	return lipgloss.Place(max(1, m.width-1), height, lipgloss.Center, lipgloss.Top, panel)
}
func (m Model) confirmView(height int) string {
	width := min(64, max(44, m.width-8))
	c, cases := m.currentCase()
	lines := []string{
		styleBold.Render(" SHIP THIS RELEASE?"),
		"",
		" release  " + styleBold.Render(m.docket.Release),
		" cases    " + fmt.Sprintf("%d", len(cases)),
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
	panel := renderPanel(max(10, width-4), 0, strings.Join(lines, "\n"))
	return lipgloss.Place(max(1, m.width-1), height, lipgloss.Center, lipgloss.Top, panel)
}

// helpRows is the one list of commands the help sheet prints. Names are padded to helpColumn by
// construction, so descriptions line up whatever is added.
var helpRows = []struct{ command, description string }{
	{"demo", "open the recorded release"},
	{"open <profile>", "open a saved connection"},
	{"new", "start a three-step connection"},
	{"check", "run the release check"},
	{"case <id>", "jump to an experiment"},
	{"next / prev", "move through cases or records"},
	{"search <text>", "filter cases"},
	{"audit [on|off]", "expand or fold checks"},
	{"theme [name]", "switch palette"},
	{"themes", "choose a palette from a list"},
	{"ledger", "signed records, shared with the CLI"},
	{"import <path>", "add records from a file"},
	{"ship", "ship a cleared live release"},
	{"verify [all]", "verify the record (ledger: offline)"},
	{"write", "write the record to disk"},
	{"back", "return to the release room"},
	{"status", "show the current docket"},
	{"help", "this sheet"},
	{"quit", "leave Docket"},
}

const helpColumn = 16
