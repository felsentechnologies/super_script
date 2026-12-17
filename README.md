# Super Server

Ferramenta de manutenção para PCs e servidores Linux, escrita em Go. O projeto tem um inicializador em Bash e um painel interativo no terminal.

## Iniciar

Na cópia do projeto, execute em um terminal interativo:

```bash
sudo ./bootstrap.sh
```

O painel usa Bubble Tea para navegação por setas e Lip Gloss para estilos. O inicializador atualiza os pacotes do servidor, instala ferramentas básicas de compilação e dependências, instala Go quando o comando `go` não existe, compila o painel e o abre. Ele precisa de root ou `sudo` e pode atualizar pacotes do sistema e reiniciar serviços durante a atualização.

O cabeçalho permanece no topo durante a navegação e exibe “Felsen Enterprises” como marca textual.

Use `↑`/`↓` para navegar, `Enter` para selecionar, `Esc` para voltar e `q` para sair do menu principal. Nos formulários, `Tab` e `Shift+Tab` mudam de campo.

Gerenciadores de pacotes reconhecidos pelo inicializador: APT, DNF, YUM, Zypper, Pacman e APK.

Se já tiver Go, execute `./bootstrap.sh --build-only` para abrir o painel **sem atualizar pacotes nem usar root no início**. Esse modo também funciona em distribuições com outro gerenciador de pacotes ou init: instale e inicie o Docker Engine conforme a distribuição. Swarm, overlay e stacks dependem do Engine em execução, não do gerenciador de pacotes ou do init.

Também é possível compilar e executar o painel manualmente:

```bash
mkdir -p bin
go build -o bin/super-server ./cmd/super-server
./bin/super-server
```

No macOS, o painel abre em modo visual para revisar os menus. As ações de manutenção ficam desativadas fora de um servidor Linux:

```bash
go run ./cmd/super-server
```

As operações que alteram o sistema solicitam privilégios de root. O painel usa `sudo` quando necessário.

## Funcionalidades

- Atualizar o sistema e suas dependências pelo gerenciador de pacotes detectado.
- Consultar informações básicas do sistema e a versão do Go.
- Instalar Docker, habilitar o serviço no systemd e iniciá-lo.
- Consultar o acesso ao Docker Engine, o estado do Swarm e se o nó é manager.
- Inicializar este nó como manager do Docker Swarm, opcionalmente informando o endereço anunciado.
- Criar redes overlay attachable, com subnet CIDR opcional.
- Implantar a stack Portainer + Cloudflare Tunnel pelo submenu **Docker e Swarm → Stacks**.

As operações de instalação e alteração são confirmadas no painel. A atualização completa de pacotes também pode reiniciar serviços.

## Rede overlay no Mint e em servidores

1. Em **Docker e Swarm → Status do Docker e Swarm**, confirme o acesso ao Engine. No Mint, se você acabou de entrar no grupo `docker`, encerre a sessão e entre novamente. Para o socket local padrão, o painel tenta `sudo` se o acesso direto for negado.
2. Se o estado for `inactive`, escolha **Inicializar Swarm**. Um único PC já serve como manager. Deixe o IP em branco ou, se o Docker tiver mais de um endereço disponível (por exemplo, com uma VPN), informe o IPv4 da interface LAN/Wi-Fi, consultável com `ip -br -4 addr`. Em um cluster, use um endereço estável que os outros nós alcançam. Se este nó já for worker, execute as próximas etapas em um manager existente.
3. Escolha **Criar rede overlay**, dê um nome como `proxy` e deixe **Faixa da overlay (CIDR)** vazia para o Docker escolher. O IP do computador (por exemplo, `192.168.15.13`) é um endereço de host, não uma faixa da overlay. Não use a faixa da LAN no lugar dele. Só preencha se já tiver reservado uma faixa sem sobreposição com a LAN, a VPN ou outras redes Docker (por exemplo, `10.20.0.0/24` se estiver livre).

A overlay exige Docker Engine com privilégios de root e um manager ativo; não funciona no modo standalone ou rootless. Para um cluster com vários nós, permita entre eles TCP `2377` (controle, nos managers), TCP/UDP `7946` (descoberta) e UDP `4789` (overlay), apenas na rede confiável. O painel não altera o firewall.

## Stack Portainer + Cloudflare Tunnel

1. Crie um túnel **gerenciado remotamente** no Cloudflare Zero Trust. Em **Docker e Swarm → Stacks → Portainer + Cloudflare Tunnel**, informe a overlay criada na etapa anterior e cole **apenas o token**. O painel prepara ou reaproveita `portainer_data`, envia a stack `portainer` e armazena o token em um segredo do Swarm, fora dos argumentos do serviço. Os arquivos temporários são removidos após o envio.
2. No Cloudflare, configure a rota com origem **HTTPS** `https://super-server-portainer:9443`. O Portainer usa um certificado autoassinado por padrão: configure um certificado de origem confiável ou ajuste **No TLS Verify** no túnel se aceitar desativar essa validação na rede interna. Proteja o hostname com uma política do **Cloudflare Access** antes de disponibilizar o painel. A stack não publica portas no host; o conector precisa de saída para a Cloudflare (porta `7844` TCP ou UDP).
3. O envio é assíncrono. Confirme as réplicas com `docker stack services portainer` no manager e o estado do túnel no Cloudflare. Se a tarefa não iniciar, veja `docker service ps --no-trunc portainer_cloudflared` ou `docker service ps --no-trunc portainer_portainer`.

O Agent fica em uma rede privada da stack. Seus nós Linux precisam usar o socket padrão `/var/run/docker.sock` e o mesmo caminho de dados do Docker que o manager. Sem armazenamento compartilhado, `portainer_data` persiste apenas no nó em que o Portainer roda. Em produção com vários managers, use armazenamento compartilhado: o painel não fixa a tarefa a um nó específico e pode sobrescrever restrições definidas manualmente. Cada deploy cria uma versão do segredo do túnel; remova versões antigas que não são mais usadas após verificar o deploy e descartar a necessidade de rollback. Se você usou uma versão anterior que passava o token em `--token`, rotacione o token no Cloudflare.

Para recriar apenas as tarefas de um Portainer já implantado, em um manager do Swarm abra **Docker e Swarm → Stacks → Redeploy do Portainer** e confirme. A opção reutiliza a configuração atual do serviço `portainer_portainer`, incluindo imagem, redes e volume. Acompanhe o redeploy com `docker service ps portainer_portainer`.

### Acesso local para desenvolvimento

No mesmo host, com Docker Engine **28 ou superior**, Docker Compose e a stack já implantada, execute na raiz do projeto. Troque `sunrise-net` pelo nome da overlay **attachable** usada pela stack:

```bash
PORTAINER_OVERLAY_NETWORK=sunrise-net docker compose -f deploy/portainer-local.yaml up -d
```

Abra `https://127.0.0.1:9443`. O proxy encaminha o HTTPS do Portainer sem alterar o túnel ou a stack. A porta é publicada apenas no loopback IPv4, não no IP da LAN; o navegador pode avisar sobre o certificado autoassinado do Portainer. Remova o proxy sem afetar a stack com:

```bash
PORTAINER_OVERLAY_NETWORK=sunrise-net docker compose -f deploy/portainer-local.yaml down
```

## Instalação automática do Docker

A instalação pelo painel usa o repositório oficial do Docker quando disponível e os pacotes da própria distribuição em Arch e Alpine:

- Debian e Ubuntu, em servidores ou desktops;
- derivados de Ubuntu, como Linux Mint, Pop!_OS, Zorin OS e elementary OS, que usam o repositório do Ubuntu base (`UBUNTU_CODENAME`);
- derivados de Debian, como LMDE e Raspberry Pi OS, que usam o repositório do Debian base;
- Fedora;
- distribuições da família RHEL, como CentOS, Rocky Linux e AlmaLinux;
- Arch Linux e Alpine Linux.

Nos sistemas com APT, o painel remove pacotes que conflitam com o Docker oficial (`docker.io`, `podman-docker`, `containerd`, `runc` etc.) e recria `/etc/apt/sources.list.d/docker.list`. Ao final, o usuário que abriu o painel com `sudo` entra no grupo `docker`, para usar o Docker sem `sudo` após encerrar a sessão e entrar novamente.

O painel gerencia serviços com systemd ou OpenRC. A preparação inicial reconhece mais gerenciadores de pacotes do que a instalação automática do Docker.

## Acesso por SSH

Inicie o painel dentro de uma sessão SSH com pseudo-terminal:

```bash
ssh -t usuario@servidor 'cd /opt/super_script && sudo ./bootstrap.sh'
```

Para sair, pressione `q` no menu principal. A interface restaura a tela anterior do terminal. Ao executar uma operação administrativa, o painel pausa para exibir a saída do comando e possíveis prompts de `sudo`, depois retorna ao menu.

## Estrutura

```text
cmd/super-server/   entrada do programa
internal/ops/       manutenção do sistema, Docker e execução de comandos
bootstrap.sh        atualização e preparação inicial do servidor
```
