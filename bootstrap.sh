#!/usr/bin/env bash
set -Eeuo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"

if [[ "$(uname -s)" != "Linux" ]]; then
  echo "Este inicializador oferece suporte a servidores Linux." >&2
  exit 1
fi

if [[ "$(id -u)" -ne 0 ]]; then
  if command -v sudo >/dev/null 2>&1; then
    exec sudo -- "$SCRIPT_DIR/bootstrap.sh" "$@"
  fi
  echo "Execute como root ou instale o sudo para preparar o servidor." >&2
  exit 1
fi

log() {
  printf '\n\033[1;36m==>\033[0m %s\n' "$*"
}

if command -v apt-get >/dev/null 2>&1; then
  log "Atualizando o índice de pacotes e o servidor (APT)"
  apt-get update
  DEBIAN_FRONTEND=noninteractive apt-get upgrade -y
  log "Instalando dependências do sistema"
  DEBIAN_FRONTEND=noninteractive apt-get install -y ca-certificates curl git build-essential
  if ! command -v go >/dev/null 2>&1; then
    log "Instalando Go"
    DEBIAN_FRONTEND=noninteractive apt-get install -y golang-go
  fi
elif command -v dnf >/dev/null 2>&1; then
  log "Atualizando o servidor (DNF)"
  dnf upgrade --refresh -y
  log "Instalando dependências do sistema"
  dnf install -y ca-certificates curl git gcc
  if ! command -v go >/dev/null 2>&1; then
    log "Instalando Go"
    dnf install -y golang
  fi
elif command -v yum >/dev/null 2>&1; then
  log "Atualizando o servidor (YUM)"
  yum makecache
  yum update -y
  log "Instalando dependências do sistema"
  yum install -y ca-certificates curl git gcc
  if ! command -v go >/dev/null 2>&1; then
    log "Instalando Go"
    yum install -y golang
  fi
elif command -v zypper >/dev/null 2>&1; then
  log "Atualizando o servidor (Zypper)"
  zypper --non-interactive refresh
  zypper --non-interactive update
  log "Instalando dependências do sistema"
  zypper --non-interactive install ca-certificates curl git gcc
  if ! command -v go >/dev/null 2>&1; then
    log "Instalando Go"
    zypper --non-interactive install go
  fi
elif command -v pacman >/dev/null 2>&1; then
  log "Atualizando o servidor (Pacman)"
  pacman -Syu --noconfirm
  log "Instalando dependências do sistema"
  pacman -S --needed --noconfirm ca-certificates curl git base-devel
  if ! command -v go >/dev/null 2>&1; then
    log "Instalando Go"
    pacman -S --needed --noconfirm go
  fi
elif command -v apk >/dev/null 2>&1; then
  log "Atualizando o servidor (APK)"
  apk update
  apk upgrade
  log "Instalando dependências do sistema"
  apk add ca-certificates curl git build-base
  if ! command -v go >/dev/null 2>&1; then
    log "Instalando Go"
    apk add go
  fi
else
  echo "Não encontrei um gerenciador de pacotes compatível (APT, DNF, YUM, Zypper, Pacman ou APK)." >&2
  exit 1
fi

if ! command -v go >/dev/null 2>&1; then
  echo "A instalação terminou, mas o comando Go não está disponível no PATH." >&2
  exit 1
fi

log "Go disponível: $(go version)"
if [[ ! -f "$SCRIPT_DIR/go.mod" ]]; then
  echo "Não encontrei go.mod em $SCRIPT_DIR. Execute o inicializador na cópia completa do projeto." >&2
  exit 1
fi

log "Compilando o Super Server"
mkdir -p "$SCRIPT_DIR/bin"
(cd "$SCRIPT_DIR" && go build -o "$SCRIPT_DIR/bin/super-server" ./cmd/super-server)

log "Iniciando o painel de manutenção"
exec "$SCRIPT_DIR/bin/super-server"
