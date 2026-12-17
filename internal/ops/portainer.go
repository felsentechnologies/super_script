package ops

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const portainerCloudflareStackCompose = `version: "3.7"
services:
  agent:
    image: portainer/agent:latest
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
      - type: bind
        source: %[1]s
        target: /var/lib/docker/volumes
    networks:
      - agent_network
    deploy:
      mode: global
      placement:
        constraints: [node.platform.os == linux]

  portainer:
    image: portainer/portainer-ce:latest
    command: -H tcp://tasks.agent:9001 --tlsskipverify
    volumes:
      - portainer_data:/data
    networks:
      agent_network: {}
      tunnel_network:
        aliases: [super-server-portainer]
    deploy:
      replicas: 1
      placement:
        constraints: [node.role == manager]

  cloudflared:
    image: cloudflare/cloudflared:latest
    command: [tunnel, --no-autoupdate, run, --token-file, /run/secrets/cloudflare_token]
    secrets:
      - source: %[3]s
        target: cloudflare_token
    networks:
      - tunnel_network
    deploy:
      replicas: 1
      placement:
        constraints: [node.role == manager]

volumes:
  portainer_data:
    external: true
    name: portainer_data

networks:
  agent_network:
    driver: overlay
    internal: true
  tunnel_network:
    external: true
    name: %[2]s

secrets:
  %[3]s:
    file: %[4]s
`

func portainerCompose(dockerRoot, network, secret, tokenPath string) string {
	return fmt.Sprintf(portainerCloudflareStackCompose,
		composeLiteral(filepath.Join(dockerRoot, "volumes")),
		composeLiteral(network), secret, composeLiteral(tokenPath))
}

func composeLiteral(value string) string {
	// Docker Compose interpolation also runs on YAML strings.
	return strconv.Quote(strings.ReplaceAll(value, "$", "$$"))
}

func (d dockerClient) checkTunnelNetwork(name string) error {
	output, err := d.capture("network", "inspect", "--format", "{{json .}}", name)
	if err != nil {
		return fmt.Errorf("não foi possível consultar a rede %q; use Criar rede overlay e informe seu nome no formulário: %w", name, err)
	}
	var network struct {
		Name, Driver, Scope string
		Internal, Ingress   bool
	}
	if err := json.Unmarshal([]byte(output), &network); err != nil {
		return fmt.Errorf("resposta inválida ao consultar a rede %q: %w", name, err)
	}
	if network.Name != name || network.Driver != "overlay" || network.Scope != "swarm" || network.Internal || network.Ingress {
		return fmt.Errorf("a rede %q precisa ser uma overlay do Swarm com saída para a internet; não use redes internas, bridge ou ingress", name)
	}
	return nil
}

func (s *Server) DeployPortainerStack(network, cloudflareToken string) (deployErr error) {
	if s.preview {
		return fmt.Errorf("o deploy de stacks fica disponível apenas no Linux")
	}
	network = strings.TrimSpace(network)
	if !networkNamePattern.MatchString(network) {
		return fmt.Errorf("nome de rede inválido; use letras, números, ponto, hífen ou sublinhado, começando por letra ou número")
	}
	cloudflareToken = strings.TrimSpace(cloudflareToken)
	if cloudflareToken == "" || strings.ContainsAny(cloudflareToken, "\x00\r\n") {
		return fmt.Errorf("informe apenas o token do Cloudflare Tunnel, sem o comando de instalação ou quebras de linha")
	}
	if strings.ContainsAny(cloudflareToken, " \t") {
		return fmt.Errorf("o token do Cloudflare Tunnel não deve conter espaços")
	}

	client, info, err := connectDocker()
	if err != nil {
		return err
	}
	if err := info.requireSwarmManager(); err != nil {
		return err
	}
	if err := client.checkTunnelNetwork(network); err != nil {
		return err
	}
	if !filepath.IsAbs(info.DockerRootDir) {
		return fmt.Errorf("não foi possível detectar o diretório de dados do Docker para montar os volumes no Portainer Agent")
	}

	var secretID [12]byte
	if _, err := rand.Read(secretID[:]); err != nil {
		return fmt.Errorf("não foi possível gerar um nome para o segredo: %w", err)
	}
	// Os segredos do Swarm são imutáveis; a nova versão permite atualizar o
	// token sem apagar o segredo usado por tarefas antigas ou por um rollback.
	secret := fmt.Sprintf("cloudflare_token_%x", secretID)
	tempDir, err := os.MkdirTemp("", "super-server-stack-")
	if err != nil {
		return fmt.Errorf("não foi possível criar a pasta temporária privada para o deploy: %w", err)
	}
	defer func() {
		if cleanupErr := os.RemoveAll(tempDir); cleanupErr != nil {
			if deployErr == nil {
				deployErr = fmt.Errorf("a stack foi enviada, mas não foi possível remover a pasta temporária: %w", cleanupErr)
			} else {
				deployErr = fmt.Errorf("%w; não foi possível remover a pasta temporária: %v", deployErr, cleanupErr)
			}
		}
	}()
	composePath, err := filepath.Abs(filepath.Join(tempDir, "portainer.yaml"))
	if err != nil {
		return fmt.Errorf("não foi possível determinar o caminho de portainer.yaml: %w", err)
	}
	tokenPath := filepath.Join(filepath.Dir(composePath), "cloudflare-token")
	if err := os.WriteFile(tokenPath, []byte(cloudflareToken), 0o600); err != nil {
		return fmt.Errorf("não foi possível preparar o segredo do Cloudflare Tunnel: %w", err)
	}
	if err := os.WriteFile(composePath, []byte(portainerCompose(info.DockerRootDir, network, secret, tokenPath)), 0o600); err != nil {
		return fmt.Errorf("não foi possível gravar portainer.yaml temporário: %w", err)
	}

	driver, err := client.capture("volume", "inspect", "--format", "{{.Driver}}", "portainer_data")
	if err != nil {
		if _, err := client.capture("volume", "create", "portainer_data"); err != nil {
			return fmt.Errorf("não foi possível preparar o volume portainer_data: %w", err)
		}
		driver = "local"
	}
	if _, err := client.capture("stack", "deploy", "-c", composePath, "portainer"); err != nil {
		return fmt.Errorf("não foi possível enviar a stack Portainer ao Swarm: %s", strings.ReplaceAll(err.Error(), cloudflareToken, "[token oculto]"))
	}
	fmt.Println("Stack enviada ao Swarm; a inicialização dos serviços ocorre em segundo plano.")
	fmt.Println("Verifique as réplicas com: docker stack services portainer")
	fmt.Println("No Cloudflare, use a origem https://super-server-portainer:9443.")
	if info.Swarm.Managers > 1 && driver == "local" {
		fmt.Println("Atenção: há vários managers; confirme que portainer_data usa armazenamento compartilhado.")
	}
	return nil
}

func (s *Server) RedeployPortainer() error {
	if s.preview {
		return fmt.Errorf("o redeploy do Portainer fica disponível apenas no Linux")
	}
	client, info, err := connectDocker()
	if err != nil {
		return err
	}
	if err := info.requireSwarmManager(); err != nil {
		return err
	}

	const service = "portainer_portainer"
	if _, err := client.capture("service", "update", "--force", "--detach", "--no-resolve-image", service); err != nil {
		return fmt.Errorf("não foi possível fazer o redeploy do serviço %s: %w", service, err)
	}
	fmt.Println("Redeploy do Portainer solicitado. O Swarm recria as tarefas em segundo plano.")
	fmt.Printf("Acompanhe com docker service ps %s\n", service)
	return nil
}
