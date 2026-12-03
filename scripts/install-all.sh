#!/usr/bin/env bash
# Газар чөлөөлөлтийн системийг БҮХЭЛД нь (backend → MinIO → middleware →
# GeoServer → frontend) нэг командаар суулгаж асаана.
#
#   ./scripts/install-all.sh            # суулгах / шинэчлэх / давтан ажиллуулах
#   ./scripts/install-all.sh --check    # зөвхөн шалгана (юу ч build/асаахгүй)
#   ./scripts/install-all.sh --env-only # зөвхөн .env файлуудыг бэлдээд гарна
#
# Давтан ажиллуулахад аюулгүй: .env-г дарж бичихгүй, volume устгахгүй, байгаа
# репог зөвхөн алгасна. Дэлгэрэнгүй: INSTALLATION.md
#
# Орчны хувьсагч:
#   GIT_BASE   репо татах хаяг     (анхдагч git@github.com:bumaa7018)
#   ROOT_DIR   4 репо байх хавтас  (анхдагч: энэ репогийн эцэг хавтас)
#   RETRIES    build унахад дахин оролдох тоо (анхдагч 2)
set -Eeuo pipefail

BACKEND_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOT_DIR="${ROOT_DIR:-$(dirname "$BACKEND_DIR")}"
GIT_BASE="${GIT_BASE:-git@github.com:bumaa7018}"
RETRIES="${RETRIES:-2}"
MODE="install"
case "${1:-}" in
  --check) MODE="check" ;;
  --env-only) MODE="env" ;;
  "" ) ;;
  *) echo "Үл мэдэгдэх сонголт: $1 (--check | --env-only)" >&2; exit 2 ;;
esac

# локал хавтас → GitHub репо
BE="$BACKEND_DIR"
MW="$ROOT_DIR/goverment-middleware"
GS="$ROOT_DIR/government-geoserver"
FE="$ROOT_DIR/government-frontend"

STEP=0
step() { STEP=$((STEP + 1)); printf '\n\033[1;34m[%s] %s\033[0m\n' "$STEP" "$*"; }
ok()   { printf '  \033[32m✓\033[0m %s\n' "$*"; }
warn() { printf '  \033[33m!\033[0m %s\n' "$*"; }
die()  { printf '\n\033[1;31m✗ %s\033[0m\n' "$*" >&2; exit 1; }

# env_get FILE KEY — .env-ээс утга уншина
env_get() { grep -E "^$2=" "$1" 2>/dev/null | tail -1 | cut -d= -f2- || true; }
# env_set FILE KEY VALUE — байвал солино, байхгүй бол нэмнэ
env_set() {
  local f="$1" k="$2" v="$3" tmp
  tmp="$(mktemp)"
  if grep -qE "^$k=" "$f"; then
    awk -v k="$k" -v v="$v" 'BEGIN{FS=OFS="="} $1==k{print k"="v; next} {print}' "$f" >"$tmp"
  else
    cat "$f" >"$tmp"; printf '%s=%s\n' "$k" "$v" >>"$tmp"
  fi
  cat "$tmp" >"$f"; rm -f "$tmp"
}
rand_hex() { openssl rand -hex 32 2>/dev/null || head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n'; }

retry() { # retry <тайлбар> <команд...> — сүлжээний түр алдаанд дахин оролдоно
  local desc="$1"; shift
  local n=0
  until "$@"; do
    n=$((n + 1))
    if [ "$n" -gt "$RETRIES" ]; then die "$desc амжилтгүй ($((RETRIES + 1)) удаа оролдсон). Лог дээрх алдааг INSTALLATION.md §15-тай тулгаарна уу."; fi
    warn "$desc унав — ${n}/${RETRIES} дахин оролдож байна (10 сек)"; sleep 10
  done
}

wait_for() { # wait_for <тайлбар> <секунд> <команд...>
  local desc="$1" max="$2"; shift 2
  local i=0
  until "$@" >/dev/null 2>&1; do
    i=$((i + 5)); [ "$i" -ge "$max" ] && die "$desc: ${max} секундэд бэлэн болсонгүй"; sleep 5
  done
  ok "$desc"
}

# ─── 0. Урьдчилсан шалгалт ────────────────────────────────────────────────
preflight() {
  step "Урьдчилсан шалгалт"
  local miss=0
  for c in docker git make curl; do
    if command -v "$c" >/dev/null 2>&1; then ok "$c"; else warn "$c олдсонгүй"; miss=1; fi
  done
  if [ "$miss" = 1 ]; then
    warn "Дутуу програмыг суулгана уу:"
    warn "  Ubuntu/Debian: sudo apt-get update && sudo apt-get install -y make git curl   (Docker: INSTALLATION.md §3)"
    warn "  RHEL/CentOS:   sudo dnf install -y make git curl"
    warn "  macOS:         xcode-select --install   (make, git) ; Docker Desktop-ийг тусад нь"
    die "Дутуу програм байна — суулгаад скриптийг дахин ажиллуулна уу"
  fi
  docker compose version >/dev/null 2>&1 || die "'docker compose' (v2 plugin) олдсонгүй — INSTALLATION.md §3"
  docker info >/dev/null 2>&1 || die "Docker daemon ажиллахгүй байна (эсвэл docker группд ороогүй: sudo usermod -aG docker \$USER)"
  ok "docker daemon ажиллаж байна"
  local free_kb
  free_kb="$(df -Pk "$ROOT_DIR" | awk 'NR==2{print $4}')"
  if [ "${free_kb:-0}" -lt 15000000 ]; then
    warn "Сул диск 15 GB-аас бага — image build унаж магадгүй (docker builder prune -af && docker image prune -f)"
  fi
}

# ─── 1. Репонууд ──────────────────────────────────────────────────────────
ensure_repos() {
  step "Репонууд ($ROOT_DIR)"
  clone_if_missing "$MW" acquisition_middleware
  clone_if_missing "$GS" acquisition_geoserver
  clone_if_missing "$FE" acquisition_frontend
}
clone_if_missing() {
  if [ -d "$1" ]; then ok "$(basename "$1") байна — алгасав"; return; fi
  [ "$MODE" = "install" ] || die "$(basename "$1") байхгүй"
  git clone "$GIT_BASE/$2.git" "$1" || die "$2 татаж чадсангүй (SSH түлхүүр/хандалтаа шалга)"
  ok "$(basename "$1") татлаа"
}

# ─── 2. .env файлууд ──────────────────────────────────────────────────────
ensure_env() {
  step ".env файлууд"
  local be_new=0 mw_new=0 gs_new=0 fe_new=0 d
  for d in "$BE" "$MW" "$GS" "$FE"; do
    if [ -f "$d/.env" ]; then ok "$(basename "$d")/.env байна — хөндөхгүй"; else
      [ "$MODE" = "check" ] && die "$(basename "$d")/.env байхгүй"
      cp "$d/.env.example" "$d/.env"; ok "$(basename "$d")/.env үүсгэлээ"
      case "$d" in "$BE") be_new=1;; "$MW") mw_new=1;; "$GS") gs_new=1;; "$FE") fe_new=1;; esac
    fi
  done

  # Backend анх үүссэн үед JWT түлхүүрийг санамсаргүй болгоно
  if [ "$be_new" = 1 ]; then
    env_set "$BE/.env" JWT_ACCESS_SECRET "$(rand_hex)"
    env_set "$BE/.env" JWT_REFRESH_SECRET "$(rand_hex)"
    env_set "$BE/.env" MIDDLEWARE_PASSWORD "$(rand_hex | cut -c1-32)"
    ok "JWT түлхүүр, MIDDLEWARE_PASSWORD санамсаргүй утгаар үүсгэлээ"
    warn "ADMIN_PASSWORD, DB_PASSWORD, MINIO_ROOT_PASSWORD зэргийг production-д $BE/.env дотор СОЛЬ (анхны асаалтаас өмнө)"
  fi
  # Backend-тэй ЯГ ИЖИЛ байх ёстой утгуудыг шинээр үүссэн .env-д хуулна
  if [ "$mw_new" = 1 ]; then
    env_set "$MW/.env" MIDDLEWARE_USERNAME "$(env_get "$BE/.env" MIDDLEWARE_USERNAME)"
    env_set "$MW/.env" MIDDLEWARE_PASSWORD "$(env_get "$BE/.env" MIDDLEWARE_PASSWORD)"
    env_set "$MW/.env" AUTH_DB_HOST postgres      # Docker дотор PostgreSQL-ийн нэр (localhost БИШ)
    env_set "$MW/.env" AUTH_DB_USER "$(env_get "$BE/.env" AUTH_DB_USER)"
    env_set "$MW/.env" AUTH_DB_PASSWORD "$(env_get "$BE/.env" AUTH_DB_PASSWORD)"
    env_set "$MW/.env" AUTH_DB_NAME "$(env_get "$BE/.env" AUTH_DB_NAME)"
  fi
  if [ "$gs_new" = 1 ]; then
    env_set "$GS/.env" DB_USER "$(env_get "$BE/.env" DB_USER)"
    env_set "$GS/.env" DB_PASSWORD "$(env_get "$BE/.env" DB_PASSWORD)"
    env_set "$GS/.env" DB_NAME "$(env_get "$BE/.env" DB_NAME)"
    env_set "$GS/.env" GEOSERVER_ADMIN "$(env_get "$BE/.env" GEOSERVER_ADMIN)"
    env_set "$GS/.env" GEOSERVER_PASS "$(env_get "$BE/.env" GEOSERVER_PASS)"
  fi
  # Frontend-ийн NEXT_S3_* нь Backend-ийн S3_ENDPOINT-ийн хост (minio:9000)-той ижил — .env.example-д зөв
  : "$fe_new"
}

# ─── 3. Backend + PostgreSQL + MinIO ──────────────────────────────────────
GOV_COMPOSE() {
  docker compose -f "$BE/deployments/docker-compose.yml" \
    -f "$BE/deployments/docker-compose.minio.yml" \
    -f "$BE/deployments/docker-compose.logging.yml" --env-file "$BE/.env" "$@"
}

start_backend() {
  step "Backend + PostgreSQL + MinIO (make up)"
  docker network inspect gov_network >/dev/null 2>&1 || { docker network create gov_network >/dev/null; ok "gov_network үүсгэлээ"; }
  if [ "$MODE" = "install" ]; then
    retry "Backend build/up" make -C "$BE" up
  fi
  local port; port="$(env_get "$BE/.env" APP_PORT)"; port="${port:-8080}"
  wait_for "Backend /health/ready (DB холбогдсон, migration дууссан)" 180 curl -sf "http://localhost:$port/health/ready"
}

check_minio() {
  step "MinIO (файлын систем) шалгалт"
  local u p
  u="$(env_get "$BE/.env" MINIO_ROOT_USER)"; u="${u:-minioadmin}"
  p="$(env_get "$BE/.env" MINIO_ROOT_PASSWORD)"; p="${p:-minioadmin}"
  wait_for "MinIO ready" 90 GOV_COMPOSE exec -T minio curl -sf http://localhost:9000/minio/health/ready
  GOV_COMPOSE exec -T minio sh -c "mc alias set local http://localhost:9000 '$u' '$p' >/dev/null && mc ls local" 2>/dev/null | grep -q "gov-files" \
    && ok "bucket gov-files байна" \
    || die "bucket gov-files алга — Backend логийг шалга: docker compose ... logs api | grep -i bucket (INSTALLATION.md §7)"
  echo "install-check" | GOV_COMPOSE exec -T minio sh -c "mc pipe local/gov-files/_install_check/ping.txt" >/dev/null 2>&1 \
    && [ "$(GOV_COMPOSE exec -T minio mc cat local/gov-files/_install_check/ping.txt 2>/dev/null | tr -d '\r\n')" = "install-check" ] \
    && ok "бичих/унших туршилт амжилттай" || die "MinIO дээр бичих/унших амжилтгүй"
  GOV_COMPOSE exec -T minio mc rm local/gov-files/_install_check/ping.txt >/dev/null 2>&1 || true
  GOV_COMPOSE exec -T api wget -qO- http://minio:9000/minio/health/live >/dev/null 2>&1 \
    && ok "api → minio:9000 (gov_network) холбогдож байна" || die "api container minio:9000-д хүрэхгүй байна"
}

# ─── 4. Middleware ────────────────────────────────────────────────────────
start_middleware() {
  step "Дундын сервис (middleware)"
  [ "$MODE" = "install" ] && retry "Middleware build/up" make -C "$MW" docker-up
  local port; port="$(env_get "$MW/.env" APP_PORT)"; port="${port:-8081}"
  wait_for "middleware container ажиллаж байна" 60 sh -c "docker ps --filter name=^goverment-middleware\$ --filter status=running -q | grep -q ."
  # 401 = ажиллаж байна, нэвтрэлт шаардаж байна (хэвийн). Дөнгөж асаж байгаа үед хүлээнэ.
  wait_for "middleware HTTP хариулж байна (401 = хэвийн)" 60 sh -c "c=\$(curl -s -o /dev/null -w '%{http_code}' http://localhost:$port/parcel/info/0); case \$c in 200|400|401|404) exit 0;; *) exit 1;; esac"
}

# ─── 5. GeoServer ─────────────────────────────────────────────────────────
start_geoserver() {
  step "GeoServer"
  [ "$MODE" = "install" ] && retry "GeoServer build/up/config" make -C "$GS" up
  local port user pass
  port="$(env_get "$GS/.env" GEOSERVER_PORT)"; port="${port:-8600}"
  user="$(env_get "$GS/.env" GEOSERVER_ADMIN)"; user="${user:-admin}"
  pass="$(env_get "$GS/.env" GEOSERVER_PASS)"; pass="${pass:-geoserver}"
  wait_for "GeoServer REST" 180 curl -sf -u "$user:$pass" "http://localhost:$port/geoserver/rest/about/version.json"
  curl -sf -u "$user:$pass" "http://localhost:$port/geoserver/rest/workspaces/land/layers.json" | grep -q '"name"' \
    && ok "land workspace-ийн давхаргууд нийтлэгдсэн" \
    || die "GeoServer давхарга алга — make -C $GS config (INSTALLATION.md §9)"
}

# ─── 6. Frontend ──────────────────────────────────────────────────────────
start_frontend() {
  step "Frontend"
  [ "$MODE" = "install" ] && retry "Frontend build/up" make -C "$FE" up
  local port; port="$(env_get "$FE/.env" FRONTEND_PORT)"; port="${port:-3000}"
  wait_for "Frontend /login (порт $port)" 120 sh -c "[ \"\$(curl -s -o /dev/null -w '%{http_code}' http://localhost:$port/login)\" = 200 ]"
  local fe_c
  fe_c="$(docker compose -f "$FE/docker-compose.yml" ps -q frontend | head -1)"
  [ -n "$fe_c" ] || die "frontend container олдсонгүй"
  docker exec "$fe_c" wget -qO- http://api:8080/health >/dev/null 2>&1 && ok "frontend → api" || die "frontend api-д хүрэхгүй"
  docker exec "$fe_c" wget -qO- http://minio:9000/minio/health/live >/dev/null 2>&1 && ok "frontend → minio" || die "frontend minio-д хүрэхгүй"
  docker exec "$fe_c" sh -c 'wget -S -O /dev/null http://geoserver:8080/geoserver/web/ 2>&1 | grep -q "HTTP/"' && ok "frontend → geoserver" || die "frontend geoserver-т хүрэхгүй"
}

# ─── Гүйцэтгэл ────────────────────────────────────────────────────────────
preflight
ensure_repos
ensure_env
[ "$MODE" = "env" ] && { printf '\n✓ .env файлууд бэлэн\n'; exit 0; }
start_backend
check_minio
start_middleware
start_geoserver
start_frontend

step "Дууслаа"
fe_port="$(env_get "$FE/.env" FRONTEND_PORT)"; fe_port="${fe_port:-3000}"
ok "Систем:   http://localhost:$fe_port"
ok "Нэвтрэх:  $(env_get "$BE/.env" ADMIN_USERNAME) / (Backend .env дэх ADMIN_PASSWORD) — анхны нэвтрэлтийн дараа СОЛИНО"
ok "Grafana:  http://localhost:3001   MinIO консол: http://localhost:9001 (зөвхөн localhost)"
