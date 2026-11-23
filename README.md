# Super Server

Ferramenta de manutenção para servidores Linux, escrita em Go. O projeto tem um inicializador em Bash e um painel interativo no terminal.

## Iniciar

Na cópia do projeto, execute em um terminal interativo:

```bash
sudo ./bootstrap.sh
```

O painel usa Bubble Tea para navegação por setas e Lip Gloss para estilos. O inicializador atualiza os pacotes do servidor, instala ferramentas básicas de compilação e dependências, instala Go quando o comando `go` não existe, compila o painel e o abre. Ele precisa de root ou `sudo` e pode atualizar pacotes do sistema e reiniciar serviços durante a atualização.

O cabeçalho permanece no topo durante a navegação e exibe “Felsen Enterprises” como marca textual.

Use `↑`/`↓` para navegar, `Enter` para selecionar, `Esc` para voltar e `q` para sair do menu principal. Nos formulários, `Tab` e `Shift+Tab` mudam de campo.

Gerenciadores de pacotes reconhecidos pelo inicializador: APT, DNF, YUM, Zypper, Pacman e APK.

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
- Consultar o serviço Docker e o estado do Swarm.
- Inicializar este servidor como manager do Docker Swarm, opcionalmente informando o endereço anunciado.
- Criar redes overlay attachable, com subnet CIDR opcional.
- Implantar a stack Portainer + Cloudflare Tunnel pelo submenu **Docker e Swarm → Stacks**. O formulário solicita a rede overlay existente e o token do tunnel. O programa gera `portainer.yaml` em uma pasta temporária privada, executa `docker stack deploy -c portainer.yaml portainer` e apaga o arquivo ao terminar.

A stack Portainer + Cloudflare exige um manager ativo do Swarm, uma rede overlay existente e um volume Docker externo chamado `portainer_data`. O nome da stack é `portainer`.

As operações de instalação e alteração são confirmadas no painel. A atualização completa de pacotes também pode reiniciar serviços.

## Instalação automática do Docker

A instalação pelo painel usa o repositório oficial do Docker nos seguintes sistemas:

- Debian e Ubuntu, em servidores ou desktops;
- derivados de Ubuntu, como Linux Mint, Pop!_OS, Zorin OS e elementary OS, que usam o repositório do Ubuntu base (`UBUNTU_CODENAME`);
- derivados de Debian, como LMDE e Raspberry Pi OS, que usam o repositório do Debian base;
- Fedora;
- distribuições da família RHEL, como CentOS, Rocky Linux e AlmaLinux;
- Arch Linux.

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
