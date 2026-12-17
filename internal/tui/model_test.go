package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"super-server/internal/ops"
)

func TestOverlayConfirmationReturnsToDockerMenu(t *testing.T) {
	m := newModel(&ops.Server{})
	m.page = pageDocker
	m.cursor = 3
	m = m.openForm(formNetwork)
	m = m.openConfirm(opCreateNetwork, "Confirmar?", []string{"proxy", ""})
	got, _ := m.updateConfirm(tea.KeyMsg{Type: tea.KeyEsc})
	result := got.(model)
	if result.page != pageDocker || result.cursor != 3 {
		t.Fatalf("esperava voltar ao item de rede no menu Docker; obtive página %d, item %d", result.page, result.cursor)
	}
}

func TestOverlayFormLetsUserClearHostIP(t *testing.T) {
	m := newModel(&ops.Server{}).openForm(formNetwork)
	m.fields[0].value = "proxy"
	m.fields[1].value = "192.168.15.13"
	m.fieldIndex = 1

	got, cmd := m.updateForm(tea.KeyMsg{Type: tea.KeyEnter})
	m = got.(model)
	if cmd != nil || m.page != pageForm || m.fieldIndex != 1 || !strings.Contains(m.formError, "é um IP de host") {
		t.Fatalf("o formulário deveria mostrar o erro no campo da faixa, sem abrir confirmação: %q", m.formError)
	}
	if !strings.Contains(m.fields[1].placeholder, "10.20.0.0/24") || !strings.Contains(m.formError, "10.20.0.0/24") {
		t.Fatal("o campo e a mensagem de erro devem mostrar um exemplo de faixa CIDR")
	}

	got, _ = m.updateForm(tea.KeyMsg{Type: tea.KeyCtrlU})
	got, _ = got.(model).updateForm(tea.KeyMsg{Type: tea.KeyEnter})
	m = got.(model)
	if m.page != pageConfirm || !strings.Contains(m.confirmText, "faixa escolhida pelo Docker") {
		t.Fatalf("a faixa vazia deveria seguir para confirmação com alocação automática: %q", m.confirmText)
	}
}

func TestTunnelFormMasksToken(t *testing.T) {
	m := newModel(&ops.Server{}).openForm(formPortainerStack)
	m.fields[1].value = "token-de-teste"
	// Protege o token tanto durante a digitação quanto fora do campo ativo.
	for _, index := range []int{0, 1} {
		m.fieldIndex = index
		if output := m.viewForm(); strings.Contains(output, "token-de-teste") || !strings.Contains(output, "•••") {
			t.Fatalf("o token não foi mascarado no campo %d", index)
		}
	}
}
