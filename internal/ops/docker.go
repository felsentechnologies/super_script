package ops

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func (s *Server) InstallDocker() error {
	if s.preview {
		return fmt.Errorf("a instalação do Docker fica disponível apenas no Linux")
	}
	fmt.Printf("Distribuição detectada: %s (%s)\n", s.distro.ID, s.distro.IDLike)
	if s.serviceManager == "" {
		return fmt.Errorf("a configuração automática do serviço requer systemd ou OpenRC; instale/inicie o Docker Engine com as ferramentas da distribuição e use Status do Docker e Swarm")
	}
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
		return fmt.Errorf("instalação automática do Docker indisponível para %s; instale e inicie o Docker Engine usando as ferramentas da distribuição", s.distro.ID)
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
		fmt.Println("Consulta de Docker e Swarm disponível somente no Linux neste painel.")
		return nil
	}
	_, info, err := connectDocker()
	if err != nil {
		return err
	}
	fmt.Printf("Docker Engine acessível (%s)\nSwarm: %s | Manager: %t\n", info.ServerVersion, info.Swarm.LocalNodeState, info.Swarm.ControlAvailable)
	if info.isRootless() {
		fmt.Println("Docker rootless: redes overlay não são suportadas.")
	} else if err := info.requireSwarmManager(); err != nil {
		fmt.Println(err)
	}
	return nil
}
