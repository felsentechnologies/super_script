#!/usr/bin/env bash
set -Eeuo pipefail

usage() {
  printf '%s\n' \
    './bootstrap.sh [--build-only | --help]' \
    '  Sem opção          Prepara o servidor, compila e abre o painel.' \
    '  --build-only       Abre o painel com o Go já instalado.' \
    '  -h, --help         Mostra esta ajuda.'
}

if (( $# > 1 )); then
  printf '%s\n' 'Informe apenas uma opção.' >&2
  usage >&2
  exit 2
fi

if (( $# == 1 )); then
  case "$1" in
    --build-only) ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      printf 'Opção inválida %q.\n' "$1" >&2
      usage >&2
      exit 2
      ;;
  esac
fi

if [[ "$(uname -s)" != "Linux" ]]; then
  echo "Este inicializador oferece suporte a PCs e servidores Linux." >&2
  exit 1
fi

SCRIPT_DIR="$(CDPATH= cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
if [[ ! -f "$SCRIPT_DIR/go.mod" || ! -f "$SCRIPT_DIR/cmd/super-server/main.go" ]]; then
  printf '%s\n' 'Execute o inicializador na cópia do projeto que contém go.mod e cmd/super-server/main.go.' >&2
  exit 1
fi

if [[ ! -t 0 || ! -t 1 || "${TERM:-}" == "dumb" ]]; then
  printf '%s\n' 'O painel precisa de um terminal interativo com suporte à interface. Em conexões SSH, use ssh -t.' >&2
  exit 1
fi

if [[ "${1:-}" == "--build-only" ]]; then
  if ! command -v go >/dev/null 2>&1; then
    echo "Instale Go antes de usar --build-only." >&2
    exit 1
  fi
  cd -- "$SCRIPT_DIR"
  exec go run ./cmd/super-server
fi

user_id="$(id -u)"
if [[ "$user_id" != 0 ]]; then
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
  echo "Não encontrei um gerenciador de pacotes compatível (APT, DNF, YUM, Zypper, Pacman ou APK). Instale Go e execute ./bootstrap.sh --build-only." >&2
  exit 1
fi

if ! command -v go >/dev/null 2>&1; then
  echo "A instalação terminou, mas o comando Go não está disponível no PATH." >&2
  exit 1
fi

go_version="$(go version)"
log "Go disponível: $go_version"

log "Compilando o Super Server"
mkdir -p "$SCRIPT_DIR/bin"
(cd "$SCRIPT_DIR" && go build -o "$SCRIPT_DIR/bin/super-server" ./cmd/super-server)

log "Iniciando o painel de manutenção"
exec "$SCRIPT_DIR/bin/super-server"
