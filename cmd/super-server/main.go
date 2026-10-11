package main

import (
	"fmt"
	"os"
	"strings"

	"super-server/internal/ops"
	"super-server/internal/tui"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--internal-action" {
		os.Exit(runInternalAction(os.Args[2:]))
	}
	if err := requireInteractiveTerminal(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	server, err := ops.NewServer()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Não foi possível iniciar: %v\n", err)
		os.Exit(1)
	}
	if err := tui.Run(server); err != nil {
		fmt.Fprintf(os.Stderr, "O painel foi encerrado com erro: %v\n", err)
		os.Exit(1)
	}
}

func requireInteractiveTerminal() error {
	if os.Getenv("TERM") == "dumb" {
		return fmt.Errorf("o terminal atual não oferece suporte à interface; use um terminal interativo com TERM=xterm-256color")
	}
	for name, file := range map[string]*os.File{"entrada": os.Stdin, "saída": os.Stdout} {
		info, err := file.Stat()
		if err == nil && info.Mode()&os.ModeCharDevice == 0 {
			return fmt.Errorf("a interface precisa de um terminal interativo (%s redirecionada); por SSH, use ssh -t", name)
		}
	}
	return nil
}

func runInternalAction(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Ação interna não informada.")
		return 2
	}
	cloudflareToken := ""
	if args[0] == "stack-deploy" {
		cloudflareToken = os.Getenv("SUPER_SERVER_CLOUDFLARED_TOKEN")
		_ = os.Unsetenv("SUPER_SERVER_CLOUDFLARED_TOKEN")
	}
	server, err := ops.NewServer()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Não foi possível iniciar a operação: %v\n", err)
		return 1
	}

	var operationErr error
	switch args[0] {
	case "system-update":
		operationErr = server.UpdateSystem()
	case "system-info":
		operationErr = server.ShowSystemInfo()
	case "docker-install":
		operationErr = server.InstallDocker()
	case "docker-status":
		operationErr = server.ShowDockerStatus()
	case "swarm-init":
		if len(args) != 2 {
			operationErr = fmt.Errorf("parâmetros inválidos para inicializar o Swarm")
		} else {
			operationErr = server.InitializeSwarm(args[1])
		}
	case "network-create":
		if len(args) != 3 {
			operationErr = fmt.Errorf("parâmetros inválidos para criar a rede")
		} else {
			operationErr = server.CreateOverlayNetwork(args[1], args[2])
		}
	case "stack-deploy":
		if len(args) != 3 {
			operationErr = fmt.Errorf("parâmetros inválidos para implantar a stack")
		} else {
			operationErr = server.DeployPortainerStack(args[1], args[2], cloudflareToken)
		}
	default:
		operationErr = fmt.Errorf("ação interna desconhecida: %s", strings.TrimSpace(args[0]))
	}

	if operationErr != nil {
		fmt.Fprintf(os.Stderr, "\nErro: %v\n", operationErr)
		return 1
	}
	fmt.Fprintln(os.Stdout, "\nOperação concluída.")
	return 0
}
