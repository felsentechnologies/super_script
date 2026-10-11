package ops

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

type Server struct {
	distro         Distro
	pm             string
	serviceManager string
	preview        bool
}

type Distro struct {
	ID              string
	IDLike          string
	VersionCodename string
}

func NewServer() (*Server, error) {
	if runtime.GOOS != "linux" {
		return &Server{
			distro:  Distro{ID: runtime.GOOS},
			pm:      "preview",
			preview: true,
		}, nil
	}
	serviceManager := ""
	if _, err := exec.LookPath("systemctl"); err == nil {
		serviceManager = "systemd"
	} else if _, serviceErr := exec.LookPath("rc-service"); serviceErr == nil {
		if _, updateErr := exec.LookPath("rc-update"); updateErr == nil {
			serviceManager = "openrc"
		}
	}
	if serviceManager == "" {
		return nil, fmt.Errorf("não encontrei systemd nem OpenRC para gerenciar serviços")
	}
	distro, err := readDistro()
	if err != nil {
		return nil, err
	}
	pm := detectPackageManager()
	if pm == "" {
		return nil, fmt.Errorf("nenhum gerenciador de pacotes compatível foi encontrado")
	}
	return &Server{distro: distro, pm: pm, serviceManager: serviceManager}, nil
}

func (s *Server) IsPreview() bool {
	return s.preview
}

func (s *Server) enableDocker() error {
	switch s.serviceManager {
	case "systemd":
		return runPrivileged("systemctl", "enable", "--now", "docker")
	case "openrc":
		if err := runPrivileged("rc-update", "add", "docker", "default"); err != nil {
			return err
		}
		return runPrivileged("rc-service", "docker", "start")
	default:
		return fmt.Errorf("gerenciador de serviços não suportado: %s", s.serviceManager)
	}
}

func (s *Server) showDockerServiceStatus() error {
	switch s.serviceManager {
	case "systemd":
		return runPrivileged("systemctl", "status", "docker", "--no-pager")
	case "openrc":
		return runPrivileged("rc-service", "docker", "status")
	default:
		return fmt.Errorf("gerenciador de serviços não suportado: %s", s.serviceManager)
	}
}

func readDistro() (Distro, error) {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return Distro{}, fmt.Errorf("não foi possível ler /etc/os-release: %w", err)
	}
	values := make(map[string]string)
	for _, line := range strings.Split(string(data), "\n") {
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		values[key] = strings.Trim(strings.TrimSpace(value), `"'`)
	}
	return Distro{
		ID:              strings.ToLower(values["ID"]),
		IDLike:          strings.ToLower(values["ID_LIKE"]),
		VersionCodename: values["VERSION_CODENAME"],
	}, nil
}

func detectPackageManager() string {
	for _, candidate := range []string{"apt-get", "dnf", "yum", "zypper", "pacman", "apk"} {
		if _, err := exec.LookPath(candidate); err == nil {
			return candidate
		}
	}
	return ""
}

func (d Distro) isRPMFamily() bool {
	for _, id := range strings.Fields(d.ID + " " + d.IDLike) {
		switch id {
		case "fedora", "rhel", "centos", "rocky", "almalinux", "ol":
			return true
		}
	}
	return false
}
