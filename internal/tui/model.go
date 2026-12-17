package tui

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"super-server/internal/ops"
)

type page uint8

const (
	pageHome page = iota
	pageSystem
	pageDocker
	pageStacks
	pageForm
	pageConfirm
	pageAbout
	pageRunning
	pageResult
)

type operation string

const (
	opUpdateSystem      operation = "system-update"
	opSystemInfo        operation = "system-info"
	opInstallDocker     operation = "docker-install"
	opDockerStatus      operation = "docker-status"
	opInitSwarm         operation = "swarm-init"
	opCreateNetwork     operation = "network-create"
	opDeployStack       operation = "stack-deploy"
	opRedeployPortainer operation = "portainer-redeploy"
)

type formKind uint8

const (
	formSwarm formKind = iota
	formNetwork
	formPortainerStack
)

type field struct {
	label       string
	placeholder string
	value       string
	optional    bool
	secret      bool
	maxLength   int
}

type menuItem struct {
	title       string
	description string
	page        page
	navigate    bool
	form        *formKind
	operation   operation
	confirm     string
	exit        bool
}

type model struct {
	server *ops.Server

	page   page
	cursor int
	width  int
	height int

	formTitle  string
	formHelp   string
	formKind   formKind
	fields     []field
	fieldIndex int
	formError  string

	confirmTitle  string
	confirmText   string
	confirmChoice int
	pendingAction operation
	pendingValues []string

	returnPage    page
	returnCursor  int
	resultTitle   string
	resultErr     error
	resultDetails string
}

type operationFinishedMsg struct {
	title   string
	err     error
	details string
}

var (
	accentColor  = lipgloss.Color("81")
	greenColor   = lipgloss.Color("78")
	mutedColor   = lipgloss.Color("245")
	borderColor  = lipgloss.Color("238")
	warningColor = lipgloss.Color("214")

	brandStyle    = lipgloss.NewStyle().Bold(true).Foreground(accentColor)
	titleStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("255"))
	mutedStyle    = lipgloss.NewStyle().Foreground(mutedColor)
	selectedStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("16")).Background(accentColor).Padding(0, 1)
	itemStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("252")).Padding(0, 1)
	panelStyle    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(borderColor).Padding(1, 2)
	footerStyle   = lipgloss.NewStyle().Foreground(mutedColor).PaddingTop(1)
	goodStyle     = lipgloss.NewStyle().Bold(true).Foreground(greenColor)
	badStyle      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("196"))
	warnStyle     = lipgloss.NewStyle().Bold(true).Foreground(warningColor)
)

func Run(server *ops.Server) error {
	program := tea.NewProgram(newModel(server), tea.WithAltScreen())
	_, err := program.Run()
	return err
}

func newModel(server *ops.Server) model {
	return model{server: server, page: pageHome, width: 80, height: 24}
}

func (m model) Init() tea.Cmd {
	return nil
}

func (m model) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch message := message.(type) {
	case tea.WindowSizeMsg:
		m.width = message.Width
		m.height = message.Height
		return m, nil
	case operationFinishedMsg:
		m.page = pageResult
		m.resultTitle = message.title
		m.resultErr = message.err
		m.resultDetails = message.details
		m = m.clearSecretFields()
		return m, nil
	case tea.KeyMsg:
		if message.String() == "ctrl+c" {
			return m, tea.Quit
		}
		switch m.page {
		case pageHome, pageSystem, pageDocker, pageStacks:
			return m.updateMenu(message)
		case pageForm:
			return m.updateForm(message)
		case pageConfirm:
			return m.updateConfirm(message)
		case pageAbout:
			if message.String() == "enter" || message.String() == "esc" || message.String() == "q" {
				m.goTo(pageHome)
			}
			return m, nil
		case pageResult:
			if message.String() == "enter" || message.String() == "esc" || message.String() == "q" {
				m.goTo(m.returnPage)
				m.cursor = m.returnCursor
			}
			return m, nil
		}
	}
	return m, nil
}

func (m model) updateMenu(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	items := m.menuItems()
	switch key.Type {
	case tea.KeyUp:
		if m.cursor == 0 {
			m.cursor = len(items) - 1
		} else {
			m.cursor--
		}
	case tea.KeyDown:
		m.cursor = (m.cursor + 1) % len(items)
	case tea.KeyEnter, tea.KeySpace:
		return m.activateSelected()
	case tea.KeyEsc:
		if m.page == pageHome {
			return m, tea.Quit
		}
		m.goTo(pageHome)
	case tea.KeyRunes:
		switch string(key.Runes) {
		case "k":
			if m.cursor == 0 {
				m.cursor = len(items) - 1
			} else {
				m.cursor--
			}
		case "j":
			m.cursor = (m.cursor + 1) % len(items)
		case "q":
			if m.page == pageHome {
				return m, tea.Quit
			}
			m.goTo(pageHome)
		}
	}
	return m, nil
}

func (m model) updateForm(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	if len(m.fields) == 0 {
		m.goTo(m.returnPage)
		return m, nil
	}
	switch key.Type {
	case tea.KeyEsc:
		m = m.clearSecretFields()
		m.goTo(m.returnPage)
		m.cursor = m.returnCursor
	case tea.KeyEnter, tea.KeyTab:
		if m.fieldIndex < len(m.fields)-1 {
			m.fieldIndex++
		} else {
			m.formError = ""
			for i, formField := range m.fields {
				if !formField.optional && strings.TrimSpace(formField.value) == "" {
					m.fieldIndex = i
					m.formError = "Preencha o campo \"" + formField.label + "\" para continuar."
					return m, nil
				}
			}
			values := make([]string, len(m.fields))
			for i := range m.fields {
				values[i] = strings.TrimSpace(m.fields[i].value)
			}
			if m.formKind == formSwarm {
				m = m.openConfirm(opInitSwarm, "Inicializar o Swarm neste nó como manager?", values)
			} else if m.formKind == formNetwork {
				if err := ops.ValidateOverlaySubnet(values[1]); err != nil {
					m.fieldIndex = 1
					m.formError = err.Error()
					return m, nil
				}
				subnet := "uma faixa escolhida pelo Docker"
				if values[1] != "" {
					subnet = "a faixa " + values[1]
				}
				message := fmt.Sprintf("Criar a rede overlay attachable %q usando %s?", values[0], subnet)
				m = m.openConfirm(opCreateNetwork, message, values)
			} else {
				message := fmt.Sprintf("Implantar ou atualizar a stack portainer na rede overlay %q? O volume portainer_data será reaproveitado ou criado, e o token será armazenado como segredo do Swarm.", values[0])
				m = m.openConfirm(opDeployStack, message, values)
			}
		}
	case tea.KeyShiftTab:
		if m.fieldIndex > 0 {
			m.fieldIndex--
		}
	case tea.KeyBackspace:
		m.formError = ""
		value := []rune(m.fields[m.fieldIndex].value)
		if len(value) > 0 {
			m.fields[m.fieldIndex].value = string(value[:len(value)-1])
		}
	case tea.KeyCtrlU:
		m.fields[m.fieldIndex].value = ""
		m.formError = ""
	case tea.KeyRunes:
		m.formError = ""
		text := strings.NewReplacer("\n", "", "\r", "").Replace(string(key.Runes))
		limit := m.fields[m.fieldIndex].maxLength
		if limit == 0 {
			limit = 128
		}
		if len([]rune(m.fields[m.fieldIndex].value))+len([]rune(text)) <= limit {
			m.fields[m.fieldIndex].value += text
		}
	case tea.KeySpace:
		m.formError = ""
		limit := m.fields[m.fieldIndex].maxLength
		if limit == 0 {
			limit = 128
		}
		if len([]rune(m.fields[m.fieldIndex].value))+1 <= limit {
			m.fields[m.fieldIndex].value += " "
		}
	}
	return m, nil
}

func (m model) updateConfirm(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch key.Type {
	case tea.KeyLeft, tea.KeyUp:
		m.confirmChoice = 0
	case tea.KeyRight, tea.KeyDown, tea.KeyTab:
		m.confirmChoice = 1
	case tea.KeyEsc:
		m.goTo(m.returnPage)
		m.cursor = m.returnCursor
	case tea.KeyRunes:
		switch string(key.Runes) {
		case "n", "N":
			m.goTo(m.returnPage)
			m.cursor = m.returnCursor
		case "y", "Y":
			m.confirmChoice = 0
			return m.startConfirmedOperation()
		}
	case tea.KeyEnter, tea.KeySpace:
		return m.startConfirmedOperation()
	}
	return m, nil
}

func (m model) activateSelected() (tea.Model, tea.Cmd) {
	items := m.menuItems()
	if m.cursor < 0 || m.cursor >= len(items) {
		return m, nil
	}
	item := items[m.cursor]
	if item.exit {
		return m, tea.Quit
	}
	if item.navigate {
		m.goTo(item.page)
		return m, nil
	}
	if item.form != nil {
		m = m.openForm(*item.form)
		return m, nil
	}
	if item.operation != "" {
		if item.confirm != "" {
			m = m.openConfirm(item.operation, item.confirm, nil)
			return m, nil
		}
		return m.startOperation(item.operation, nil, item.title, m.page, m.cursor)
	}
	return m, nil
}

func (m model) openForm(kind formKind) model {
	m.returnPage = m.page
	m.returnCursor = m.cursor
	m.page = pageForm
	m.fieldIndex = 0
	m.formKind = kind
	switch kind {
	case formSwarm:
		m.formTitle = "Inicializar Swarm"
		m.formHelp = "Um PC sozinho pode ser manager. Deixe o IP vazio para seleção automática ou informe o IP da LAN (Wi-Fi/Ethernet), especialmente se houver VPN ou várias interfaces."
		m.fields = []field{{label: "Endereço anunciado", placeholder: "ex.: 192.168.1.10", optional: true}}
	case formNetwork:
		m.formTitle = "Criar rede overlay"
		m.formHelp = "Se preencher este campo, a faixa precisa estar no formato CIDR, por exemplo: 10.20.0.0/24. Não use o IP do computador nem a faixa da LAN ou da VPN. Deixe em branco para o Docker escolher."
		m.fields = []field{
			{label: "Nome da rede", placeholder: "ex.: proxy", optional: false},
			{label: "Faixa da overlay (CIDR)", placeholder: "ex.: 10.20.0.0/24 (ou deixe em branco)", optional: true},
		}
	case formPortainerStack:
		m.formTitle = "Implantar stack Portainer + Cloudflare"
		m.formHelp = "Use uma overlay existente e cole só o token do túnel remoto. A stack não publica portas; configure a rota e o controle de acesso no Cloudflare."
		m.fields = []field{
			{label: "Rede overlay existente", placeholder: "ex.: proxy", maxLength: 128},
			{label: "Token Cloudflare Tunnel", placeholder: "cole o token do tunnel", secret: true, maxLength: 4096},
		}
	}
	m.formError = ""
	return m
}

func (m model) openConfirm(action operation, message string, values []string) model {
	if m.page != pageForm {
		m.returnPage = m.page
		m.returnCursor = m.cursor
	}
	m.pendingAction = action
	m.pendingValues = append([]string(nil), values...)
	m.confirmTitle = "Confirmar operação"
	m.confirmText = message
	m.confirmChoice = 1
	m.page = pageConfirm
	return m
}

func (m model) startConfirmedOperation() (tea.Model, tea.Cmd) {
	if m.confirmChoice != 0 {
		m.goTo(m.returnPage)
		m.cursor = m.returnCursor
		return m, nil
	}
	return m.startOperation(m.pendingAction, m.pendingValues, actionTitle(m.pendingAction), m.returnPage, m.returnCursor)
}

func (m model) startOperation(action operation, values []string, title string, returnTo page, returnCursor int) (tea.Model, tea.Cmd) {
	executable, err := os.Executable()
	if err != nil {
		m.page = pageResult
		m.resultTitle = title
		m.resultErr = err
		m.resultDetails = ""
		m.returnPage = returnTo
		m.returnCursor = returnCursor
		if action == opDeployStack {
			m = m.clearSecretFields()
			m.pendingValues = nil
		}
		return m, nil
	}
	args := []string{"--internal-action", string(action)}
	if action == opDeployStack {
		if len(values) != 2 {
			m.page = pageResult
			m.resultTitle = title
			m.resultErr = fmt.Errorf("parâmetros inválidos para implantar a stack")
			m.resultDetails = ""
			m.returnPage = returnTo
			m.returnCursor = returnCursor
			return m, nil
		}
		args = append(args, values[0])
	} else {
		args = append(args, values...)
	}
	command := exec.Command(executable, args...)
	var stdout, stderr bytes.Buffer
	command.Stderr = io.MultiWriter(os.Stderr, &stderr)
	if action == opDockerStatus || action == opDeployStack || action == opRedeployPortainer || action == opCreateNetwork {
		command.Stdout = io.MultiWriter(os.Stdout, &stdout)
	}
	if action == opDeployStack {
		command.Env = withEnvironmentValue(os.Environ(), "SUPER_SERVER_CLOUDFLARED_TOKEN", values[1])
		m = m.clearSecretFields()
		m.pendingValues = nil
	}
	m.page = pageRunning
	m.resultTitle = title
	m.returnPage = returnTo
	m.returnCursor = returnCursor
	return m, tea.ExecProcess(command, func(err error) tea.Msg {
		output := stdout.String()
		if err != nil {
			output = stderr.String()
		}
		secret := ""
		if action == opDeployStack {
			secret = values[1]
		}
		return operationFinishedMsg{title: title, err: err, details: summarizeDiagnostic(output, secret)}
	})
}

func (m model) menuItems() []menuItem {
	switch m.page {
	case pageHome:
		return []menuItem{
			{title: "Manutenção do sistema", description: "Atualize pacotes e consulte informações do servidor.", page: pageSystem, navigate: true},
			{title: "Docker e Swarm", description: "Instale Docker, configure o Swarm e gerencie redes overlay.", page: pageDocker, navigate: true},
			{title: "Sobre", description: "Informações sobre o Super Server e o modo de execução atual.", page: pageAbout, navigate: true},
			{title: "Sair", description: "Fecha o painel e restaura o terminal.", exit: true},
		}
	case pageSystem:
		return []menuItem{
			{title: "Atualizar sistema e dependências", description: "Atualiza os pacotes usando o gerenciador detectado. Serviços podem ser reiniciados.", operation: opUpdateSystem, confirm: "A atualização pode modificar pacotes e reiniciar serviços. Continuar?"},
			{title: "Informações do servidor", description: "Exibe distribuição, kernel e versão do Go.", operation: opSystemInfo},
			{title: "Voltar", description: "Retorna ao painel principal.", page: pageHome, navigate: true},
		}
	case pageDocker:
		return []menuItem{
			{title: "Instalar / configurar Docker", description: "Instala Docker quando necessário e habilita o serviço.", operation: opInstallDocker, confirm: "O Docker será instalado, se necessário, e habilitado para iniciar com o sistema. Continuar?"},
			{title: "Status do Docker e Swarm", description: "Verifica o acesso ao Docker Engine, o estado do Swarm e se o nó é manager.", operation: opDockerStatus},
			{title: "Inicializar Swarm", description: "Inicializa este servidor como manager do Swarm.", form: formPointer(formSwarm)},
			{title: "Criar rede overlay", description: "Em um manager ativo, cria uma rede attachable para serviços e containers do Swarm.", form: formPointer(formNetwork)},
			{title: "Stacks", description: "Implante stacks no Docker Swarm e faça o redeploy do Portainer.", page: pageStacks, navigate: true},
			{title: "Voltar", description: "Retorna ao painel principal.", page: pageHome, navigate: true},
		}
	case pageStacks:
		return []menuItem{
			{title: "Portainer + Cloudflare Tunnel", description: "Implanta no Swarm sem publicar portas locais; requer uma overlay e um token de túnel remoto.", form: formPointer(formPortainerStack)},
			{
				title:       "Redeploy do Portainer",
				description: "Recria apenas as tarefas do Portainer com a configuração atual do Swarm.",
				operation:   opRedeployPortainer,
				confirm:     "Fazer o redeploy do Portainer com a configuração atual? O painel do Portainer pode ficar indisponível durante a operação.",
			},
			{title: "Voltar", description: "Retorna ao menu Docker e Swarm.", page: pageDocker, navigate: true},
		}
	}
	return nil
}

func formPointer(kind formKind) *formKind {
	return &kind
}

func (m *model) goTo(target page) {
	m.fields = nil
	m.pendingValues = nil
	m.page = target
	m.cursor = 0
}

func (m model) View() string {
	if m.width < 40 {
		m.width = 40
	}
	if m.height < 12 {
		m.height = 12
	}
	switch m.page {
	case pageHome, pageSystem, pageDocker, pageStacks:
		return m.viewMenu()
	case pageForm:
		return m.viewForm()
	case pageConfirm:
		return m.viewConfirm()
	case pageAbout:
		return m.viewAbout()
	case pageRunning:
		return m.place(m.header("Executando operação", "Aguarde enquanto o comando é concluído."))
	case pageResult:
		return m.viewResult()
	default:
		return m.viewMenu()
	}
}

func (m model) viewMenu() string {
	items := m.menuItems()
	rows := make([]string, 0, len(items))
	for i, item := range items {
		marker := "  "
		if i == m.cursor {
			marker = "› "
			rows = append(rows, selectedStyle.Render(marker+item.title))
		} else {
			rows = append(rows, itemStyle.Render(marker+item.title))
		}
	}
	menu := panelStyle.Render(lipgloss.JoinVertical(lipgloss.Left,
		mutedStyle.Render("MENU"),
		strings.Join(rows, "\n"),
	))
	selectedDescription := ""
	if m.cursor >= 0 && m.cursor < len(items) {
		selectedDescription = items[m.cursor].description
	}
	context := panelStyle.Render(lipgloss.JoinVertical(lipgloss.Left,
		mutedStyle.Render("SELECIONADO"),
		titleStyle.Render(selectedTitle(items, m.cursor)),
		lipgloss.NewStyle().Width(maxInt(24, m.width-16)).Foreground(lipgloss.Color("252")).Render(selectedDescription),
	))

	var body string
	if m.width >= 110 {
		menu = panelStyle.Width(42).Render(lipgloss.JoinVertical(lipgloss.Left, mutedStyle.Render("MENU"), strings.Join(rows, "\n")))
		context = panelStyle.Width(m.width - 58).Render(lipgloss.JoinVertical(lipgloss.Left,
			mutedStyle.Render("SELECIONADO"),
			titleStyle.Render(selectedTitle(items, m.cursor)),
			lipgloss.NewStyle().Width(m.width-68).Foreground(lipgloss.Color("252")).Render(selectedDescription),
		))
		body = lipgloss.JoinHorizontal(lipgloss.Top, menu, context)
	} else {
		menu = panelStyle.Render(lipgloss.JoinVertical(lipgloss.Left,
			mutedStyle.Render("MENU"),
			strings.Join(rows, "\n"),
			lipgloss.NewStyle().Width(maxInt(24, m.width-16)).Foreground(lipgloss.Color("252")).Render(selectedDescription),
		))
		body = menu
	}
	content := lipgloss.JoinVertical(lipgloss.Left,
		m.header(m.pageTitle(), m.pageDescription()),
		body,
		footerStyle.Render(m.menuFooter()),
	)
	return m.place(content)
}

func (m model) viewForm() string {
	lines := []string{mutedStyle.Render("PREENCHA OS CAMPOS")}
	for i, formField := range m.fields {
		label := formField.label
		if formField.optional {
			label += " (opcional)"
		}
		prefix := "  "
		value := formField.value
		if formField.secret && value != "" {
			value = strings.Repeat("•", minInt(16, len([]rune(value))))
		}
		if i == m.fieldIndex {
			prefix = "› "
			if value == "" {
				value = mutedStyle.Render(formField.placeholder)
			}
			value = selectedStyle.Render(value + "▏")
		} else if value == "" {
			value = mutedStyle.Render(formField.placeholder)
		}
		lines = append(lines, titleStyle.Render(label), prefix+value)
	}
	if m.formError != "" {
		lines = append(lines, "", badStyle.Width(maxInt(28, m.width-16)).Render(m.formError))
	}
	lines = append(lines, "", lipgloss.NewStyle().Width(maxInt(28, m.width-16)).Foreground(lipgloss.Color("252")).Render(m.formHelp))
	panel := panelStyle.Width(minInt(76, m.width-8)).Render(strings.Join(lines, "\n"))
	content := lipgloss.JoinVertical(lipgloss.Left,
		m.header(m.formTitle, "Campos preenchidos permanecem no painel até você confirmar."),
		panel,
		footerStyle.Render("Tab próximo   Shift+Tab anterior   Enter avançar   Esc cancelar"),
	)
	return m.place(content)
}

func (m model) viewConfirm() string {
	choiceYes := itemStyle.Render("  Sim  ")
	choiceNo := itemStyle.Render("  Não  ")
	if m.confirmChoice == 0 {
		choiceYes = selectedStyle.Render("  Sim  ")
	} else {
		choiceNo = selectedStyle.Render("  Não  ")
	}
	content := strings.Join([]string{
		warnStyle.Render("CONFIRMAÇÃO"),
		lipgloss.NewStyle().Width(minInt(64, m.width-18)).Foreground(lipgloss.Color("252")).Render(m.confirmText),
		lipgloss.JoinHorizontal(lipgloss.Center, choiceYes, choiceNo),
	}, "\n\n")
	panel := panelStyle.Width(minInt(70, m.width-8)).Render(content)
	view := lipgloss.JoinVertical(lipgloss.Left,
		m.header(m.confirmTitle, "Operações do servidor exigem confirmação explícita."),
		panel,
		footerStyle.Render("←/→ escolher   Enter aplicar seleção   Esc cancelar"),
	)
	return m.place(view)
}

func (m model) viewAbout() string {
	content := panelStyle.Width(minInt(76, m.width-8)).Render(strings.Join([]string{
		titleStyle.Render("Super Server"),
		"Painel de manutenção para servidores Linux, escrito em Go.",
		"A interface funciona em terminais locais e em sessões SSH com pseudo-terminal.",
		"As ações administrativas são executadas fora da tela interativa e retornam ao painel ao terminar.",
	}, "\n\n"))
	return m.place(lipgloss.JoinVertical(lipgloss.Left,
		m.header("Sobre", "Informações da ferramenta"),
		content,
		footerStyle.Render("Enter/Esc voltar"),
	))
}

func (m model) viewResult() string {
	state := goodStyle.Render("Operação concluída")
	message := "O comando terminou sem erros."
	if m.resultErr != nil {
		state = badStyle.Render("A operação encontrou um erro")
		message = m.resultErr.Error()
	}
	resultLines := []string{
		state,
		titleStyle.Render(m.resultTitle),
		lipgloss.NewStyle().Width(maxInt(24, m.width-16)).Foreground(lipgloss.Color("252")).Render(message),
	}
	if m.resultDetails != "" {
		resultLines = append(resultLines, "", mutedStyle.Render("Detalhes da operação:"), lipgloss.NewStyle().Width(maxInt(24, m.width-16)).Foreground(lipgloss.Color("252")).Render(m.resultDetails))
	}
	content := panelStyle.Width(minInt(76, m.width-8)).Render(strings.Join(resultLines, "\n\n"))
	return m.place(lipgloss.JoinVertical(lipgloss.Left,
		m.header("Resultado", "A interface já foi restaurada."),
		content,
		footerStyle.Render("Enter/Esc voltar ao menu"),
	))
}

func (m model) header(title, subtitle string) string {
	brand := brandStyle.Render("Felsen Enterprises") + mutedStyle.Render("  /  ") + titleStyle.Render(title)
	lines := []string{brand, mutedStyle.Render(subtitle)}
	if m.server.IsPreview() {
		lines = append(lines, warnStyle.Render("MODO VISUAL · ações do servidor desativadas no macOS"))
	} else {
		lines = append(lines, goodStyle.Render("LINUX · operações habilitadas"))
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func (m model) pageTitle() string {
	switch m.page {
	case pageHome:
		return "Painel principal"
	case pageSystem:
		return "Manutenção do sistema"
	case pageDocker:
		return "Docker e Swarm"
	case pageStacks:
		return "Stacks Docker"
	default:
		return "Super Server"
	}
}

func (m model) pageDescription() string {
	switch m.page {
	case pageHome:
		return "Selecione uma área para começar."
	case pageSystem:
		return "Atualizações e informações do servidor."
	case pageDocker:
		return "Instalação, cluster e redes overlay."
	case pageStacks:
		return "Stacks prontas para implantação no Swarm."
	default:
		return "Ferramentas de manutenção do servidor."
	}
}

func (m model) menuFooter() string {
	if m.page == pageHome {
		return "↑/↓ navegar   Enter selecionar   Esc/q sair"
	}
	return "↑/↓ navegar   Enter selecionar   Esc/q voltar"
}

func (m model) place(content string) string {
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Top, content)
}

func selectedTitle(items []menuItem, cursor int) string {
	if cursor < 0 || cursor >= len(items) {
		return ""
	}
	return items[cursor].title
}

func actionTitle(action operation) string {
	switch action {
	case opUpdateSystem:
		return "Atualizar sistema"
	case opSystemInfo:
		return "Informações do servidor"
	case opInstallDocker:
		return "Configurar Docker"
	case opDockerStatus:
		return "Status do Docker e Swarm"
	case opInitSwarm:
		return "Inicializar Swarm"
	case opCreateNetwork:
		return "Criar rede overlay"
	case opDeployStack:
		return "Implantar stack Portainer + Cloudflare"
	case opRedeployPortainer:
		return "Redeploy do Portainer"
	default:
		return "Operação"
	}
}

func (m model) clearSecretFields() model {
	for i := range m.fields {
		if m.fields[i].secret {
			m.fields[i].value = ""
		}
	}
	return m
}

func withEnvironmentValue(environment []string, name, value string) []string {
	prefix := name + "="
	result := make([]string, 0, len(environment)+1)
	for _, entry := range environment {
		if !strings.HasPrefix(entry, prefix) {
			result = append(result, entry)
		}
	}
	return append(result, prefix+value)
}

func summarizeDiagnostic(output, secret string) string {
	output = strings.TrimSpace(output)
	if secret != "" {
		output = strings.ReplaceAll(output, secret, "[token oculto]")
	}
	if output == "" {
		return ""
	}

	lines := strings.Split(output, "\n")
	const maxLines = 5
	const maxRunesPerLine = 180
	for i := range lines {
		line := []rune(strings.TrimSpace(lines[i]))
		if len(line) > maxRunesPerLine {
			lines[i] = string(line[:maxRunesPerLine]) + "…"
		} else {
			lines[i] = string(line)
		}
	}
	if len(lines) > maxLines {
		lines = append(lines[:maxLines], "… detalhes adicionais omitidos")
	}
	return strings.Join(lines, "\n")
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
