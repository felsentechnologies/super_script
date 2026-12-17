package ops

import (
	"fmt"
	"runtime"
)

func (s *Server) UpdateSystem() error {
	if s.preview {
		return fmt.Errorf("atualizações ficam disponíveis quando o programa roda em um servidor Linux")
	}
	if s.pm == "" {
		return fmt.Errorf("não encontrei um gerenciador de pacotes compatível; faça a atualização usando as ferramentas da distribuição")
	}
	fmt.Printf("Gerenciador detectado: %s\n", s.pm)
	switch s.pm {
	case "apt-get":
		if err := runPrivileged("apt-get", "update"); err != nil {
			return err
		}
		return runPrivileged("apt-get", "upgrade", "-y")
	case "dnf":
		return runPrivileged("dnf", "upgrade", "--refresh", "-y")
	case "yum":
		if err := runPrivileged("yum", "makecache"); err != nil {
			return err
		}
		return runPrivileged("yum", "update", "-y")
	case "zypper":
		if err := runPrivileged("zypper", "--non-interactive", "refresh"); err != nil {
			return err
		}
		return runPrivileged("zypper", "--non-interactive", "update")
	case "pacman":
		return runPrivileged("pacman", "-Syu", "--noconfirm")
	case "apk":
		if err := runPrivileged("apk", "update"); err != nil {
			return err
		}
		return runPrivileged("apk", "upgrade")
	default:
		return fmt.Errorf("gerenciador de pacotes não suportado: %s", s.pm)
	}
}

func (s *Server) ShowSystemInfo() error {
	fmt.Printf("Sistema operacional: %s\n", runtime.GOOS)
	if s.preview {
		fmt.Println("Modo visual: ações de manutenção do servidor estão desativadas neste computador.")
		if output, err := capture("sw_vers", "-productVersion"); err == nil {
			fmt.Printf("Versão do macOS: %s\n", output)
		}
	}
	if output, err := capture("uname", "-a"); err == nil {
		fmt.Printf("Kernel: %s\n", output)
	}
	if s.distro.ID != "" {
		fmt.Printf("Distribuição: %s\n", s.distro.ID)
	}
	if s.distro.VersionCodename != "" {
		fmt.Printf("Codinome: %s\n", s.distro.VersionCodename)
	}
	if output, err := capture("go", "version"); err == nil {
		fmt.Printf("Go: %s\n", output)
	} else {
		fmt.Println("Go: não encontrado no PATH")
	}
	return nil
}
