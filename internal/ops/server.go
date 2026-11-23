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
	UbuntuCodename  string
	DebianCodename  string
	DebianVersion   string
}

var debianCodenames = map[string]bool{
	"buster": true, "bullseye": true, "bookworm": true, "trixie": true, "forky": true,
}

var debianCodenameByMajor = map[string]string{
	"10": "buster", "11": "bullseye", "12": "bookworm", "13": "trixie", "14": "forky",
}

// dockerAPTRepository resolve qual repositório oficial do Docker (ubuntu ou debian)
// e qual codinome usar, inclusive para derivados como Linux Mint, LMDE, Pop!_OS,
// Zorin OS, elementary OS e Raspberry Pi OS, que usam codinomes próprios.
func (d Distro) dockerAPTRepository() (string, string, error) {
	switch {
	case d.ID == "ubuntu":
		codename := firstNonEmpty(d.UbuntuCodename, d.VersionCodename)
		return "ubuntu", codename, requireCodename("ubuntu", codename)
	case d.ID == "debian":
		return "debian", d.VersionCodename, requireCodename("debian", d.VersionCodename)
	case d.likes("ubuntu"):
		return "ubuntu", d.UbuntuCodename, requireCodename("ubuntu", d.UbuntuCodename)
	case d.ID == "raspbian" || d.likes("debian"):
		codename := d.DebianCodename
		if codename == "" && debianCodenames[d.VersionCodename] {
			codename = d.VersionCodename
		}
		if codename == "" {
			major, _, _ := strings.Cut(d.DebianVersion, ".")
			codename = debianCodenameByMajor[major]
		}
		return "debian", codename, requireCodename("debian", codename)
	default:
		return "", "", fmt.Errorf("a distribuição %s não é baseada em Debian ou Ubuntu", d.ID)
	}
}

func (d Distro) likes(id string) bool {
	for _, candidate := range strings.Fields(d.IDLike) {
		if candidate == id {
			return true
		}
	}
	return false
}

func requireCodename(base, codename string) error {
	if codename == "" {
		return fmt.Errorf("não consegui identificar o codinome do %s base desta distribuição para configurar o repositório oficial do Docker", base)
	}
	return nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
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
	debianVersion := ""
	if content, err := os.ReadFile("/etc/debian_version"); err == nil {
		debianVersion = strings.TrimSpace(string(content))
	}
	return Distro{
		ID:              strings.ToLower(values["ID"]),
		IDLike:          strings.ToLower(values["ID_LIKE"]),
		VersionCodename: strings.ToLower(values["VERSION_CODENAME"]),
		UbuntuCodename:  strings.ToLower(values["UBUNTU_CODENAME"]),
		DebianCodename:  strings.ToLower(values["DEBIAN_CODENAME"]),
		DebianVersion:   debianVersion,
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
