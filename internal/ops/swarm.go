package ops

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

const localDockerHost = "unix:///var/run/docker.sock"

var networkNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

type dockerClient struct {
	command string
	prefix  []string
}

type dockerInfo struct {
	ServerVersion   string
	DockerRootDir   string
	SecurityOptions []string
	Swarm           struct {
		LocalNodeState   string
		ControlAvailable bool
		Managers         int
	}
}

func (d dockerClient) args(args []string) []string {
	return append(append([]string(nil), d.prefix...), args...)
}

func (d dockerClient) capture(args ...string) (string, error) {
	return capture(d.command, d.args(args)...)
}

func (d dockerClient) info() (dockerInfo, error) {
	var info dockerInfo
	output, err := d.capture("info", "--format", "{{json .}}")
	if err != nil {
		return info, err
	}
	if err := json.Unmarshal([]byte(output), &info); err != nil {
		return info, fmt.Errorf("resposta inválida de docker info: %w", err)
	}
	return info, nil
}

func connectDocker() (dockerClient, dockerInfo, error) {
	client := dockerClient{command: "docker"}
	info, err := client.info()
	if err == nil {
		return client, info, nil
	}
	// Não use sudo para um contexto remoto ou rootless: isso poderia executar a
	// operação em outro daemon. Só tente elevar no socket padrão do Docker.
	if os.Geteuid() != 0 && isLocalDockerPermissionError(err) {
		context, contextErr := client.capture("context", "show")
		if contextErr == nil && context == "default" {
			if sudo, lookErr := exec.LookPath("sudo"); lookErr == nil {
				client = dockerClient{command: sudo, prefix: []string{"--", "docker", "--host", localDockerHost}}
				info, err = client.info()
				if err == nil {
					return client, info, nil
				}
			}
			return client, info, fmt.Errorf("sem acesso ao socket do Docker; use sudo ou, se já entrou no grupo docker, encerre a sessão e entre novamente: %w", err)
		}
	}
	return client, info, fmt.Errorf("não foi possível acessar o Docker Engine no contexto atual; verifique se ele está instalado, em execução e acessível: %w", err)
}

func isLocalDockerPermissionError(err error) bool {
	host := os.Getenv("DOCKER_HOST")
	if host != "" && host != localDockerHost && host != "unix:///run/docker.sock" {
		return false
	}
	message := err.Error()
	return strings.Contains(message, "/run/docker.sock") && strings.Contains(message, "permission denied")
}

func (info dockerInfo) isRootless() bool {
	for _, option := range info.SecurityOptions {
		if option == "name=rootless" || strings.HasPrefix(option, "name=rootless,") {
			return true
		}
	}
	return false
}

func (info dockerInfo) requireSwarmManager() error {
	switch {
	case info.isRootless():
		return fmt.Errorf("o Docker está em modo rootless; use um Docker Engine com privilégios de root para criar overlay ou implantar a stack")
	case info.Swarm.LocalNodeState == "inactive":
		return fmt.Errorf("o Swarm está inativo; execute Docker e Swarm → Inicializar Swarm e tente novamente")
	case info.Swarm.LocalNodeState != "active":
		return fmt.Errorf("o Swarm não está operacional (estado: %q); verifique o Docker Engine e o cluster", info.Swarm.LocalNodeState)
	case !info.Swarm.ControlAvailable:
		return fmt.Errorf("este nó não é manager do Swarm; execute a operação em um manager do cluster")
	default:
		return nil
	}
}

func (s *Server) InitializeSwarm(advertiseAddress string) error {
	if s.preview {
		return fmt.Errorf("a inicialização do Swarm fica disponível apenas no Linux")
	}
	advertiseAddress = strings.TrimSpace(advertiseAddress)
	if advertiseAddress != "" && net.ParseIP(advertiseAddress) == nil {
		return fmt.Errorf("endereço inválido: informe um IP da rede local do nó")
	}

	client, info, err := connectDocker()
	if err != nil {
		return err
	}
	if info.isRootless() {
		return fmt.Errorf("use um Docker Engine com privilégios de root para utilizar redes overlay")
	}
	if info.Swarm.LocalNodeState != "inactive" {
		if err := info.requireSwarmManager(); err != nil {
			return err
		}
		fmt.Println("Este nó já é manager do Swarm.")
		return nil
	}

	args := []string{"swarm", "init"}
	if advertiseAddress != "" {
		args = append(args, "--advertise-addr", advertiseAddress)
	}
	if _, err := client.capture(args...); err != nil {
		if advertiseAddress == "" {
			return fmt.Errorf("não foi possível inicializar o Swarm; se houver mais de um IP disponível, informe o IP da interface de rede do nó: %w", err)
		}
		return fmt.Errorf("não foi possível inicializar o Swarm com o IP %s: %w", advertiseAddress, err)
	}
	fmt.Println("Swarm inicializado. Este nó é manager e pode criar redes overlay.")
	return nil
}

// ValidateOverlaySubnet accepts an empty value so Docker can allocate the overlay subnet.
func ValidateOverlaySubnet(subnet string) error {
	subnet = strings.TrimSpace(subnet)
	if subnet == "" {
		return nil
	}
	ip, network, err := net.ParseCIDR(subnet)
	if err != nil {
		if net.ParseIP(subnet) != nil {
			return fmt.Errorf("%q é um IP de host. Informe uma faixa no formato CIDR (ex.: 10.20.0.0/24) ou deixe em branco para o Docker escolher", subnet)
		}
		return fmt.Errorf("informe uma faixa CIDR, como 10.20.0.0/24, ou deixe o campo vazio para o Docker escolher")
	}
	if !ip.Equal(network.IP) {
		return fmt.Errorf("a faixa da overlay deve começar no endereço da rede, não num IP de host. Deixe vazio se não tiver uma faixa reservada")
	}
	return nil
}

func (s *Server) CreateOverlayNetwork(name, subnet string) error {
	if s.preview {
		return fmt.Errorf("a criação de redes fica disponível apenas no Linux")
	}
	name, subnet = strings.TrimSpace(name), strings.TrimSpace(subnet)
	if !networkNamePattern.MatchString(name) {
		return fmt.Errorf("nome inválido; use letras, números, ponto, hífen ou sublinhado, começando por letra ou número")
	}
	if err := ValidateOverlaySubnet(subnet); err != nil {
		return err
	}
	args := []string{"network", "create", "--driver", "overlay", "--attachable"}
	if subnet != "" {
		args = append(args, "--subnet", subnet)
	}

	client, info, err := connectDocker()
	if err != nil {
		return err
	}
	if err := info.requireSwarmManager(); err != nil {
		return err
	}
	if _, err := client.capture(append(args, name)...); err != nil {
		return fmt.Errorf("não foi possível criar a rede overlay %q: %w", name, err)
	}
	fmt.Printf("Rede overlay attachable %q criada.\n", name)
	return nil
}
