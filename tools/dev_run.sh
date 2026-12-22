#!/usr/bin/env bash
# Wonder King — Script de execução em modo Dev (Servidor Go + Client Godot com DevInspector + HMR)
#
# Uso:
#   ./tools/dev_run.sh                  # Reinicia wkserver limpo na :8081 e abre o client Godot
#   ./tools/dev_run.sh --keep-server    # Reaproveita wkserver já rodando na :8081 (se saudável)
#   ./tools/dev_run.sh --leave-server   # Mantém o wkserver ativo ao fechar o client Godot

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
WW_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
SERVER_DIR="$WW_DIR/server"
CLIENT_DIR="$WW_DIR/client"

GO_BIN="${GO_BIN:-/home/leonardo/go/bin/go}"
if [[ ! -x "$GO_BIN" ]]; then
  GO_BIN="$(command -v go || true)"
fi
if [[ -z "$GO_BIN" || ! -x "$GO_BIN" ]]; then
  echo "[dev_run] ERRO: Go não encontrado (esperado em /home/leonardo/go/bin/go)." >&2
  exit 1
fi

GODOT_BIN="${GODOT_BIN:-$(command -v godot || echo /home/leonardo/.local/bin/godot)}"
if [[ ! -x "$GODOT_BIN" ]]; then
  echo "[dev_run] ERRO: Godot 4 não encontrado no PATH nem em /home/leonardo/.local/bin/godot." >&2
  exit 1
fi

SERVER_PORT="${WK_SERVER_PORT:-8081}"
DEV_PORT="${WK_DEV_PORT:-19876}"
SERVER_LOG="${WK_SERVER_LOG:-/tmp/wk_dev_server.log}"
KEEP_SERVER=0
LEAVE_SERVER=0

for arg in "$@"; do
  case "$arg" in
    --keep-server) KEEP_SERVER=1 ;;
    --leave-server) LEAVE_SERVER=1 ;;
    -h|--help)
      sed -n '2,8p' "$0"
      exit 0
      ;;
    *)
      echo "[dev_run] Opção desconhecida: $arg" >&2
      exit 2
      ;;
  esac
done

STARTED_SERVER_PID=""

cleanup() {
  if [[ -n "$STARTED_SERVER_PID" && "$LEAVE_SERVER" -eq 0 ]]; then
    if kill -0 "$STARTED_SERVER_PID" 2>/dev/null; then
      echo ""
      echo "[dev_run] Encerrando wkserver (PID $STARTED_SERVER_PID)..."
      kill "$STARTED_SERVER_PID" 2>/dev/null || true
      wait "$STARTED_SERVER_PID" 2>/dev/null || true
    fi
  fi
}
trap cleanup EXIT INT TERM

find_port_pids() {
  if command -v ss >/dev/null 2>&1; then
    ss -ltnp "sport = :$SERVER_PORT" 2>/dev/null | grep -oE 'pid=[0-9]+' | cut -d= -f2 | sort -u || true
  elif command -v lsof >/dev/null 2>&1; then
    lsof -tiTCP:"$SERVER_PORT" -sTCP:LISTEN 2>/dev/null || true
  fi
}

check_server_health() {
  curl -fsS --max-time 1 "http://127.0.0.1:${SERVER_PORT}/health" >/dev/null 2>&1
}

EXISTING_PIDS="$(find_port_pids)"
NEED_START_SERVER=1

if [[ -n "$EXISTING_PIDS" ]]; then
  if [[ "$KEEP_SERVER" -eq 1 ]] && check_server_health; then
    echo "[dev_run] Reaproveitando wkserver saudável na porta :${SERVER_PORT} (PID(s): ${EXISTING_PIDS//$'\n'/ })."
    NEED_START_SERVER=0
  else
    echo "[dev_run] Processo antigo detectado na porta :${SERVER_PORT} (PID(s): ${EXISTING_PIDS//$'\n'/ }) — reiniciando limpo..."
    for pid in $EXISTING_PIDS; do
      kill "$pid" 2>/dev/null || true
    done
    for _ in $(seq 1 25); do
      if [[ -z "$(find_port_pids)" ]]; then
        break
      fi
      sleep 0.2
    done
    REMAINING="$(find_port_pids)"
    if [[ -n "$REMAINING" ]]; then
      echo "[dev_run] Forçando encerramento de PID(s) teimosos: ${REMAINING//$'\n'/ }"
      for pid in $REMAINING; do
        kill -9 "$pid" 2>/dev/null || true
      done
      sleep 0.3
    fi
  fi
fi

if [[ "$NEED_START_SERVER" -eq 1 ]]; then
  echo "[dev_run] Iniciando wkserver na porta :${SERVER_PORT} (log: ${SERVER_LOG})..."
  (
    cd "$SERVER_DIR"
    exec "$GO_BIN" run ./cmd/wkserver \
      --addr ":${SERVER_PORT}" \
      --data-dir "../shared/data" \
      --db "./data/wonderworld_db.json" \
      >"$SERVER_LOG" 2>&1
  ) &
  STARTED_SERVER_PID="$!"

  READY=0
  for _ in $(seq 1 60); do
    if ! kill -0 "$STARTED_SERVER_PID" 2>/dev/null; then
      echo "[dev_run] ERRO: wkserver encerrou inesperadamente. Últimas linhas do log:" >&2
      tail -n 30 "$SERVER_LOG" >&2 || true
      exit 1
    fi
    if check_server_health; then
      READY=1
      break
    fi
    sleep 0.25
  done

  if [[ "$READY" -ne 1 ]]; then
    echo "[dev_run] ERRO: wkserver não respondeu em http://127.0.0.1:${SERVER_PORT}/health após 15s." >&2
    tail -n 30 "$SERVER_LOG" >&2 || true
    exit 1
  fi
  echo "[dev_run] wkserver pronto em http://127.0.0.1:${SERVER_PORT}/health (PID ${STARTED_SERVER_PID})."
fi

echo ""
echo "=================================================================="
echo " Wonder King — Modo Dev (DevInspector + Hot Module Reload)"
echo "=================================================================="
echo "  Servidor Go : ws://127.0.0.1:${SERVER_PORT}/ws (health: /health)"
echo "  DevInspector: http://127.0.0.1:${DEV_PORT}"
echo "  Telemetria  : /tmp/wk_live_telemetry.jsonl"
echo ""
echo "  Atalhos no jogo:"
echo "    [F7]       Iniciar / parar gravação sincronizada (vídeo + áudio)"
echo "    [F8]       Hot Module Reload imediato (sem perder login/WebSocket)"
echo "    [F9]       Bug Dump instantâneo (frames + áudio + state + WS)"
echo "    [Ctrl+F10] Fast Restart (quando alterar autoloads)"
echo ""
echo "  Exemplos de CLI (em outro terminal):"
echo "    python3 tools/dev_capture_cli.py health --pretty"
echo "    python3 tools/dev_capture_cli.py record --seconds 5 --fps 12"
echo "    python3 tools/dev_capture_cli.py analyze --last"
echo "    python3 tools/dev_capture_cli.py reload inventory"
echo "=================================================================="
echo ""

export WK_DEV_TOOLS=1
export WK_HMR=1
export WK_DEV_PORT="$DEV_PORT"
export WK_SERVER_URL="ws://127.0.0.1:${SERVER_PORT}/ws"

exec_rc=0
"$GODOT_BIN" --path "$CLIENT_DIR" || exec_rc=$?

# Se o Godot executou fast_restart() (Ctrl+F10 / OS.set_restart_on_exit(true)),
# o processo original encerra e uma nova instância nasce imediatamente.
# Aguardamos brevemente e acompanhamos qualquer nova instância do client antes de
# acionar o trap EXIT que encerraria o wkserver.
sleep 0.4
while true; do
  RESTARTED_PIDS="$(pgrep -f "godot.*${CLIENT_DIR}" 2>/dev/null || true)"
  if [[ -z "$RESTARTED_PIDS" ]]; then
    break
  fi
  echo "[dev_run] Fast-restart do Godot detectado (PID(s): ${RESTARTED_PIDS//$'\n'/ }) — mantendo wkserver ativo..."
  while pgrep -f "godot.*${CLIENT_DIR}" >/dev/null 2>&1; do
    sleep 0.5
  done
  # Pequena folga caso haja outro Ctrl+F10 consecutivo
  sleep 0.4
done

exit "$exec_rc"
