package ops

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var networkNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

const portainerCloudflareStackCompose = `version: "3.7"
services:

## --------------------------- AGENT --------------------------- ##
  agent:
    image: portainer/agent:latest ## Versão Agent do Portainer

    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
      - /var/lib/docker/volumes:/var/lib/docker/volumes

    networks:
      - ${network} ## Nome da rede interna

    deploy:
      mode: global
      placement:
        constraints: [node.platform.os == linux]

## --------------------------- PORTAINER --------------------------- ##

  portainer:
    image: portainer/portainer-ce:latest ## Versão do Portainer
    command: -H tcp://tasks.agent:9001 --tlsskipverify
    volumes:
      - portainer_data:/data

    networks:
      - ${network} ## Nome da rede interna

    deploy:
      mode: replicated
      replicas: 1
      placement:
        constraints: [node.role == manager]

## --------------------------- CLOUDFLARE --------------------------- ##

  cloudflared:
      image: cloudflare/cloudflared:latest
      command:
        - tunnel
        - --no-autoupdate
        - run
        - --token
        - ${token_cloudflared}
      networks:
        - ${network}
      deploy:
        replicas: 1
        placement:
          constraints:
            - node.role == manager

## --------------------------- VOLUMES --------------------------- ##
volumes:
  portainer_data:
    external: true
    name: portainer_data

## --------------------------- NETWORKS --------------------------- ##

networks:
  ${network}: ## Nome da rede interna
    external: true
    name: ${network} ## Nome da rede interna
`

func (s *Server) InstallDocker() error {
	if s.preview {
		return fmt.Errorf("a instalação do Docker fica disponível quando o programa roda em um servidor Linux")
	}
	fmt.Printf("Distribuição detectada: %s (%s)\n", s.distro.ID, s.distro.IDLike)
	if _, err := exec.LookPath("docker"); err == nil {
		fmt.Println("Docker já está instalado; verificando o serviço.")
		if err := s.enableDocker(); err != nil {
			return err
		}
		s.grantDockerAccess()
		return nil
	}
	switch {
	case s.pm == "apt-get":
		repository, codename, err := s.distro.dockerAPTRepository()
		if err != nil {
			return err
		}
		fmt.Printf("Repositório oficial do Docker: %s (%s)\n", repository, codename)
		architecture, err := capture("dpkg", "--print-architecture")
		if err != nil {
			return fmt.Errorf("não foi possível detectar a arquitetura: %w", err)
		}
		// Uma entrada docker.list antiga com codinome do derivado (ex.: "zena" no Mint)
		// faz o apt-get update falhar; ela é recriada logo abaixo.
		if err := runPrivileged("rm", "-f", "/etc/apt/sources.list.d/docker.list"); err != nil {
			return err
		}
		if err := runPrivileged("apt-get", "update"); err != nil {
			return err
		}
		if err := runPrivileged("apt-get", "install", "-y", "ca-certificates", "curl"); err != nil {
			return err
		}
		if err := removeConflictingAPTPackages(); err != nil {
			return err
		}
		if err := runPrivileged("install", "-m", "0755", "-d", "/etc/apt/keyrings"); err != nil {
			return err
		}
		keyURL := "https://download.docker.com/linux/" + repository + "/gpg"
		if err := runPrivileged("curl", "-fsSL", keyURL, "-o", "/etc/apt/keyrings/docker.asc"); err != nil {
			return err
		}
		if err := runPrivileged("chmod", "a+r", "/etc/apt/keyrings/docker.asc"); err != nil {
			return err
		}
		source := fmt.Sprintf("deb [arch=%s signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/%s %s stable\n", architecture, repository, codename)
		if err := runPrivilegedWithInput(strings.NewReader(source), "tee", "/etc/apt/sources.list.d/docker.list"); err != nil {
			return err
		}
		if err := runPrivileged("apt-get", "update"); err != nil {
			return err
		}
		if err := runPrivileged("apt-get", "install", "-y", "docker-ce", "docker-ce-cli", "containerd.io", "docker-buildx-plugin", "docker-compose-plugin"); err != nil {
			return err
		}
	case s.isFedora():
		if err := runPrivileged("dnf", "install", "-y", "dnf-plugins-core"); err != nil {
			return err
		}
		if err := runPrivileged("dnf", "config-manager", "--add-repo", "https://download.docker.com/linux/fedora/docker-ce.repo"); err != nil {
			return err
		}
		if err := s.installRPMDocker("dnf"); err != nil {
			return err
		}
	case s.distro.isRPMFamily() && (s.pm == "dnf" || s.pm == "yum"):
		if s.pm == "dnf" {
			if err := runPrivileged("dnf", "install", "-y", "dnf-plugins-core"); err != nil {
				return err
			}
			if err := runPrivileged("dnf", "config-manager", "--add-repo", "https://download.docker.com/linux/centos/docker-ce.repo"); err != nil {
				return err
			}
		} else {
			if err := runPrivileged("yum", "install", "-y", "yum-utils"); err != nil {
				return err
			}
			if err := runPrivileged("yum-config-manager", "--add-repo", "https://download.docker.com/linux/centos/docker-ce.repo"); err != nil {
				return err
			}
		}
		if err := s.installRPMDocker(s.pm); err != nil {
			return err
		}
	case s.pm == "pacman":
		if err := runPrivileged("pacman", "-S", "--needed", "--noconfirm", "docker"); err != nil {
			return err
		}
	case s.pm == "apk":
		if err := runPrivileged("apk", "add", "docker"); err != nil {
			return err
		}
	default:
		return fmt.Errorf("instalação automática do Docker ainda não está configurada para %s com %s", s.distro.ID, s.pm)
	}

	if err := s.enableDocker(); err != nil {
		return fmt.Errorf("Docker instalado, mas não foi possível habilitar/iniciar o serviço: %w", err)
	}
	s.grantDockerAccess()
	return nil
}

func removeConflictingAPTPackages() error {
	var installed []string
	for _, name := range []string{"docker.io", "docker-doc", "docker-compose", "docker-compose-v2", "podman-docker", "containerd", "runc"} {
		status, err := capture("dpkg-query", "-W", "-f=${Status}", name)
		if err == nil && strings.HasSuffix(status, " installed") {
			installed = append(installed, name)
		}
	}
	if len(installed) == 0 {
		return nil
	}
	fmt.Printf("Removendo pacotes que conflitam com o Docker oficial: %s\n", strings.Join(installed, " "))
	return runPrivileged("apt-get", append([]string{"remove", "-y"}, installed...)...)
}

// grantDockerAccess adiciona ao grupo docker o usuário que abriu o painel (via sudo),
// para usar o Docker sem sudo em PCs pessoais. Falhas aqui não invalidam a instalação.
func (s *Server) grantDockerAccess() {
	username := os.Getenv("SUDO_USER")
	if os.Geteuid() != 0 {
		username = os.Getenv("USER")
	}
	if username == "" || username == "root" {
		return
	}
	if _, err := capture("getent", "group", "docker"); err != nil {
		return
	}
	var err error
	if _, lookErr := exec.LookPath("usermod"); lookErr == nil {
		err = runPrivileged("usermod", "-aG", "docker", username)
	} else {
		err = runPrivileged("addgroup", username, "docker")
	}
	if err != nil {
		fmt.Printf("Aviso: não foi possível adicionar %s ao grupo docker: %v\n", username, err)
		return
	}
	fmt.Printf("Usuário %s adicionado ao grupo docker. Encerre a sessão e entre novamente para usar o Docker sem sudo.\n", username)
}

func (s *Server) installRPMDocker(packageManager string) error {
	return runPrivileged(packageManager, "install", "-y", "docker-ce", "docker-ce-cli", "containerd.io", "docker-buildx-plugin", "docker-compose-plugin")
}

func (s *Server) isFedora() bool {
	return s.distro.ID == "fedora" && s.pm == "dnf"
}

func (s *Server) ShowDockerStatus() error {
	if s.preview {
		fmt.Println("Consulta de Docker e Swarm disponível somente em servidores Linux neste painel.")
		return nil
	}
	if err := s.showDockerServiceStatus(); err != nil {
		fmt.Printf("Não foi possível obter o status do serviço: %v\n", err)
	}
	if err := runPrivileged("docker", "info", "--format", "Swarm: {{.Swarm.LocalNodeState}} | Nó: {{.Swarm.NodeID}}"); err != nil {
		return err
	}
	return nil
}

func (s *Server) InitializeSwarm(advertiseAddress string) error {
	if s.preview {
		return fmt.Errorf("a inicialização do Swarm fica disponível quando o programa roda em um servidor Linux")
	}
	if advertiseAddress != "" && net.ParseIP(advertiseAddress) == nil {
		return fmt.Errorf("endereço inválido: informe um endereço IP")
	}
	state, err := capturePrivileged("docker", "info", "--format", "{{.Swarm.LocalNodeState}}")
	if err != nil {
		return fmt.Errorf("não consegui consultar o Docker; confirme que o Docker está instalado e em execução: %w", err)
	}
	if state == "active" {
		return fmt.Errorf("este servidor já participa de um Swarm ativo")
	}
	args := []string{"swarm", "init"}
	if advertiseAddress != "" {
		args = append(args, "--advertise-addr", advertiseAddress)
	}
	return runPrivileged("docker", args...)
}

func (s *Server) CreateOverlayNetwork(name, subnet string) error {
	if s.preview {
		return fmt.Errorf("a criação de redes fica disponível quando o programa roda em um servidor Linux")
	}
	if !networkNamePattern.MatchString(name) {
		return fmt.Errorf("nome inválido; use letras, números, ponto, hífen ou sublinhado")
	}
	args := []string{"network", "create", "--driver", "overlay", "--attachable"}
	if subnet != "" {
		if _, _, err := net.ParseCIDR(subnet); err != nil {
			return fmt.Errorf("subnet CIDR inválida: %w", err)
		}
		args = append(args, "--subnet", subnet)
	}
	args = append(args, name)
	return runPrivileged("docker", args...)
}

func (s *Server) DeployPortainerStack(network, cloudflareToken string) (deployErr error) {
	if s.preview {
		return fmt.Errorf("o deploy de stacks fica disponível quando o programa roda em um servidor Linux")
	}
	if !networkNamePattern.MatchString(network) {
		return fmt.Errorf("nome de rede inválido; use letras, números, ponto, hífen ou sublinhado")
	}
	cloudflareToken = strings.TrimSpace(cloudflareToken)
	if cloudflareToken == "" {
		return fmt.Errorf("o token do Cloudflare Tunnel é obrigatório")
	}
	if strings.ContainsAny(cloudflareToken, "\x00\r\n") {
		return fmt.Errorf("o token do Cloudflare contém caracteres inválidos")
	}

	manager, err := capturePrivileged("docker", "info", "--format", "{{.Swarm.ControlAvailable}}")
	if err != nil {
		return fmt.Errorf("não foi possível consultar o Swarm; confirme que o Docker está instalado e em execução: %w", err)
	}
	if manager != "true" {
		return fmt.Errorf("este servidor precisa estar ativo como manager do Swarm para implantar uma stack")
	}

	networkDriver, err := capturePrivileged("docker", "network", "inspect", "--format", "{{.Driver}}", network)
	if err != nil {
		return fmt.Errorf("não foi possível encontrar a rede Docker %q: %w", network, err)
	}
	if networkDriver != "overlay" {
		return fmt.Errorf("a rede %q precisa ser do tipo overlay (tipo atual: %s)", network, networkDriver)
	}
	if _, err := capturePrivileged("docker", "volume", "inspect", "--format", "{{.Name}}", "portainer_data"); err != nil {
		return fmt.Errorf("o volume externo portainer_data não existe; crie-o antes de implantar a stack: %w", err)
	}

	compose := strings.ReplaceAll(portainerCloudflareStackCompose, "${network}", network)
	compose = strings.ReplaceAll(compose, "${token_cloudflared}", strconv.Quote(cloudflareToken))

	tempDir, err := os.MkdirTemp("", "super-server-stack-")
	if err != nil {
		return fmt.Errorf("não foi possível criar a pasta temporária privada para portainer.yaml: %w", err)
	}
	defer func() {
		if cleanupErr := os.RemoveAll(tempDir); cleanupErr != nil {
			if deployErr == nil {
				deployErr = fmt.Errorf("a stack foi enviada, mas não foi possível remover o arquivo temporário: %w", cleanupErr)
			} else {
				deployErr = fmt.Errorf("%w; não foi possível remover o arquivo temporário: %v", deployErr, cleanupErr)
			}
		}
	}()
	if err := os.WriteFile(filepath.Join(tempDir, "portainer.yaml"), []byte(compose), 0o600); err != nil {
		return fmt.Errorf("não foi possível gravar portainer.yaml temporário: %w", err)
	}
	return runPrivilegedInDir(tempDir, "docker", "stack", "deploy", "-c", "portainer.yaml", "portainer")
}
