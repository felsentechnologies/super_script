package ops

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

func runWithInput(input io.Reader, name string, args ...string) error {
	command := exec.Command(name, args...)
	if input == nil {
		input = os.Stdin
	}
	command.Stdin = input
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if err := command.Run(); err != nil {
		return commandError(name, args, err)
	}
	return nil
}

func runPrivileged(name string, args ...string) error {
	return runPrivilegedWithInput(nil, name, args...)
}

func runPrivilegedWithInput(input io.Reader, name string, args ...string) error {
	if os.Geteuid() == 0 {
		return runWithInput(input, name, args...)
	}
	sudo, err := exec.LookPath("sudo")
	if err != nil {
		return fmt.Errorf("esta operação precisa de privilégios de root; instale sudo ou execute o programa como root")
	}
	return runWithInput(input, sudo, append([]string{"--", name}, args...)...)
}

func runPrivilegedInDir(dir, name string, args ...string) error {
	if os.Geteuid() == 0 {
		return runInDir(dir, name, args...)
	}
	sudo, err := exec.LookPath("sudo")
	if err != nil {
		return fmt.Errorf("esta operação precisa de privilégios de root; instale sudo ou execute o programa como root")
	}
	return runInDir(dir, sudo, append([]string{"--", name}, args...)...)
}

func runInDir(dir, name string, args ...string) error {
	command := exec.Command(name, args...)
	command.Dir = dir
	command.Stdin = os.Stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if err := command.Run(); err != nil {
		return commandError(name, args, err)
	}
	return nil
}

func commandError(name string, args []string, err error) error {
	command := strings.TrimSpace(strings.Join(append([]string{name}, args...), " "))
	if exitErr, ok := err.(*exec.ExitError); ok {
		return fmt.Errorf("comando %q terminou com código %d", command, exitErr.ExitCode())
	}
	return fmt.Errorf("não foi possível executar %q: %w", command, err)
}

func capture(name string, args ...string) (string, error) {
	command := exec.Command(name, args...)
	command.Stdin = os.Stdin
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		if stderr.Len() > 0 {
			return "", fmt.Errorf("%s: %s", name, strings.TrimSpace(stderr.String()))
		}
		return "", commandError(name, args, err)
	}
	return strings.TrimSpace(stdout.String()), nil
}

func capturePrivileged(name string, args ...string) (string, error) {
	if os.Geteuid() == 0 {
		return capture(name, args...)
	}
	sudo, err := exec.LookPath("sudo")
	if err != nil {
		return "", fmt.Errorf("esta operação precisa de privilégios de root; instale sudo ou execute o programa como root")
	}
	return capture(sudo, append([]string{"--", name}, args...)...)
}
