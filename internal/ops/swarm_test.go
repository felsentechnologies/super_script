package ops

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

const swarmDockerStub = `#!/bin/sh
printf '%s\n' "$*" >> "$DOCKER_LOG"
case "$1 $2" in
  'info --format') printf '%s\n' "$DOCKER_INFO_JSON";;
  'network create') if [ -n "$DOCKER_CREATE_ERROR" ]; then
    printf '%s\n' "$DOCKER_CREATE_ERROR" >&2
    exit 1
  fi;;
  'swarm init'|'volume create') ;;
  'volume inspect') test "$DOCKER_VOLUME_EXISTS" = "true";;
  'network inspect') printf '%s\n' "$DOCKER_NETWORK_JSON";;
  'service update') if [ -n "$DOCKER_UPDATE_ERROR" ]; then
    printf '%s\n' "$DOCKER_UPDATE_ERROR" >&2
    exit 1
  fi;;
  'stack deploy')
    printf '%s' "$4" > "$DOCKER_STACK_PATH"
    token_file="$(dirname "$4")/cloudflare-token"
    test "$(cat "$token_file")" = "token-de-teste" &&
      test "$(stat -c %a "$token_file")" = "600" &&
      cp "$4" "$DOCKER_STACK_CAPTURE";;
  *) exit 2;;
esac
`

func stubDocker(t *testing.T, state string, manager bool) string {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("o Docker stub usa utilitários do Linux")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(swarmDockerStub), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("DOCKER_LOG", filepath.Join(dir, "calls"))
	t.Setenv("DOCKER_INFO_JSON", `{"ServerVersion":"29.0","DockerRootDir":"/var/lib/docker","Swarm":{"LocalNodeState":"`+state+`","ControlAvailable":`+strconv.FormatBool(manager)+`}}`)
	t.Setenv("DOCKER_NETWORK_JSON", `{"Name":"true","Driver":"overlay","Scope":"swarm","Internal":false}`)
	t.Setenv("DOCKER_CREATE_ERROR", "")
	t.Setenv("DOCKER_UPDATE_ERROR", "")
	t.Setenv("DOCKER_VOLUME_EXISTS", "")
	t.Setenv("DOCKER_STACK_PATH", filepath.Join(dir, "compose-path"))
	t.Setenv("DOCKER_STACK_CAPTURE", filepath.Join(dir, "compose.yaml"))
	return dir
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestCreateOverlayNetwork(t *testing.T) {
	tests := []struct {
		name, state, wantError string
		manager, wantCreate    bool
	}{
		{name: "Mint sem Swarm inicializado", state: "inactive", wantError: "Inicializar Swarm"},
		{name: "worker", state: "active", wantError: "não é manager"},
		{name: "manager", state: "active", manager: true, wantCreate: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := stubDocker(t, test.state, test.manager)
			err := (&Server{}).CreateOverlayNetwork(" proxy ", " 10.20.0.0/24 ")
			if test.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantError) {
					t.Fatalf("esperava erro contendo %q; obtive %v", test.wantError, err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			calls := readTestFile(t, filepath.Join(dir, "calls"))
			if strings.Contains(calls, "network create") != test.wantCreate {
				t.Fatalf("chamadas inesperadas:\n%s", calls)
			}
			if test.wantCreate && !strings.Contains(calls, "network create --driver overlay --attachable --subnet 10.20.0.0/24 proxy") {
				t.Fatalf("comando de criação incorreto:\n%s", calls)
			}
		})
	}
}

func TestValidateOverlaySubnet(t *testing.T) {
	for _, test := range []struct {
		subnet, wantError string
	}{
		{"", ""},
		{"  ", ""},
		{" 10.20.0.0/24 ", ""},
		{"192.168.15.13", "é um IP de host"},
		{"192.168.15.13/24", "deve começar no endereço da rede"},
		{"10.20.0.0/33", "informe uma faixa CIDR"},
	} {
		t.Run(test.subnet, func(t *testing.T) {
			err := ValidateOverlaySubnet(test.subnet)
			if test.wantError == "" {
				if err != nil {
					t.Fatalf("faixa válida rejeitada: %v", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), test.wantError) {
				t.Fatalf("esperava erro contendo %q, obtive %v", test.wantError, err)
			}
		})
	}
}

func TestCreateOverlayNetworkWithAutomaticSubnet(t *testing.T) {
	dir := stubDocker(t, "active", true)
	if err := (&Server{}).CreateOverlayNetwork("proxy", " "); err != nil {
		t.Fatal(err)
	}
	if calls := readTestFile(t, filepath.Join(dir, "calls")); !strings.Contains(calls, "network create --driver overlay --attachable proxy\n") {
		t.Fatalf("não deveria passar --subnet com alocação automática:\n%s", calls)
	}
}

func TestCreateOverlayNetworkRejectsHostIPBeforeCallingDocker(t *testing.T) {
	dir := stubDocker(t, "active", true)
	err := (&Server{}).CreateOverlayNetwork("proxy", "192.168.15.13")
	if err == nil || !strings.Contains(err.Error(), "é um IP de host") {
		t.Fatalf("esperava erro de IP de host, obtive %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "calls")); !os.IsNotExist(err) {
		t.Fatalf("a validação não deveria chamar o Docker: %v", err)
	}
}

func TestCreateOverlayNetworkReportsDaemonError(t *testing.T) {
	stubDocker(t, "active", true)
	t.Setenv("DOCKER_CREATE_ERROR", "Pool overlaps with other one on this address space")
	err := (&Server{}).CreateOverlayNetwork("proxy", "10.20.0.0/24")
	if err == nil || !strings.Contains(err.Error(), "Pool overlaps") {
		t.Fatalf("perdeu a mensagem do daemon: %v", err)
	}
}

func TestInitializeSwarmUsesExplicitAddress(t *testing.T) {
	dir := stubDocker(t, "inactive", false)
	if err := (&Server{}).InitializeSwarm("192.168.1.10"); err != nil {
		t.Fatal(err)
	}
	if calls := readTestFile(t, filepath.Join(dir, "calls")); !strings.Contains(calls, "swarm init --advertise-addr 192.168.1.10\n") {
		t.Fatalf("chamadas inesperadas:\n%s", calls)
	}
}

func TestDeployPortainerStack(t *testing.T) {
	dir := stubDocker(t, "active", true)
	if err := (&Server{}).DeployPortainerStack("true", "token-de-teste"); err != nil {
		t.Fatal(err)
	}
	config := readTestFile(t, filepath.Join(dir, "compose.yaml"))
	calls := readTestFile(t, filepath.Join(dir, "calls"))
	for _, expected := range []string{`name: "true"`, "aliases: [super-server-portainer]", "--token-file", "internal: true"} {
		if !strings.Contains(config, expected) {
			t.Errorf("configuração sem %q", expected)
		}
	}
	for _, expected := range []string{"volume create portainer_data\n", "stack deploy -c "} {
		if !strings.Contains(calls, expected) {
			t.Errorf("chamadas sem %q:\n%s", expected, calls)
		}
	}
	if strings.Contains(config, "token-de-teste") || strings.Contains(calls, "token-de-teste") {
		t.Fatal("token vazou para a configuração ou argumentos")
	}
	composePath := readTestFile(t, filepath.Join(dir, "compose-path"))
	if _, err := os.Stat(filepath.Dir(composePath)); !os.IsNotExist(err) {
		t.Fatalf("diretório temporário não foi removido: %v", err)
	}
}

func TestDeployPortainerStackRejectsInternalNetwork(t *testing.T) {
	dir := stubDocker(t, "active", true)
	t.Setenv("DOCKER_NETWORK_JSON", `{"Name":"proxy","Driver":"overlay","Scope":"swarm","Internal":true}`)
	err := (&Server{}).DeployPortainerStack("proxy", "token-de-teste")
	if err == nil || !strings.Contains(err.Error(), "saída para a internet") {
		t.Fatalf("esperava diagnóstico de rede interna, obtive %v", err)
	}
	calls := readTestFile(t, filepath.Join(dir, "calls"))
	if strings.Contains(calls, "volume create") || strings.Contains(calls, "stack deploy") {
		t.Fatalf("a rede inválida não deveria alterar o Docker:\n%s", calls)
	}
}

func TestDeployPortainerStackReusesExistingVolume(t *testing.T) {
	dir := stubDocker(t, "active", true)
	t.Setenv("DOCKER_VOLUME_EXISTS", "true")
	if err := (&Server{}).DeployPortainerStack("true", "token-de-teste"); err != nil {
		t.Fatal(err)
	}
	if calls := readTestFile(t, filepath.Join(dir, "calls")); strings.Contains(calls, "volume create") {
		t.Fatalf("não deveria criar um volume existente:\n%s", calls)
	}
}

func TestRedeployPortainer(t *testing.T) {
	const update = "service update --force --detach --no-resolve-image portainer_portainer\n"
	const missingService = "service portainer_portainer not found"
	for _, test := range []struct {
		name, daemonError, wantError, wantUpdate string
		manager                                  bool
	}{
		{name: "somente Portainer", manager: true, wantUpdate: update},
		{name: "serviço ausente", manager: true, daemonError: missingService, wantError: missingService, wantUpdate: update},
		{name: "nó worker", wantError: "não é manager"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := stubDocker(t, "active", test.manager)
			t.Setenv("DOCKER_UPDATE_ERROR", test.daemonError)
			err := (&Server{}).RedeployPortainer()
			if test.wantError == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), test.wantError) {
				t.Fatalf("esperava erro contendo %q, obtive %v", test.wantError, err)
			}
			if got, want := readTestFile(t, filepath.Join(dir, "calls")), "info --format {{json .}}\n"+test.wantUpdate; got != want {
				t.Fatalf("chamadas ao Docker: obtive %q, esperava %q", got, want)
			}
		})
	}
}

func TestPortainerComposeWithDockerCLI(t *testing.T) {
	docker, err := exec.LookPath("docker")
	if err != nil {
		t.Skip("Docker CLI não instalada")
	}
	if err := exec.Command(docker, "stack", "config", "--help").Run(); err != nil {
		t.Skip("Docker CLI sem suporte a stack config")
	}
	dir := t.TempDir()
	tokenPath := filepath.Join(dir, "fake-token")
	if err := os.WriteFile(tokenPath, []byte("token-de-teste"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "portainer.yaml")
	if err := os.WriteFile(path, []byte(portainerCompose("/var/lib/docker", "true", "cloudflare_token_test", tokenPath)), 0o600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(docker, "stack", "config", "-c", path).CombinedOutput(); err != nil {
		t.Fatalf("Docker CLI rejeitou portainer.yaml: %v\n%s", err, output)
	}
}
