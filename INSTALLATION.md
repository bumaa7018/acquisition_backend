# Суулгалтын заавар (хоосон серверээс эхлэн)

## 0. Хурдан суулгах — нэг командаар

Бүх системийг (PostgreSQL, **MinIO**, Backend, Middleware, GeoServer, Frontend) **зөв
дарааллаар** нэг скриптээр суулгаж асаана. Скрипт нь `government` (Backend) репод байна.

**Урьдчилсан нөхцөл:** серверт `docker` (+ compose v2), `git`, `make`, `curl` суусан
(`make` нь скриптийн хамаарал — байхгүй бол эхлээд `sudo apt-get install -y make git curl`;
macOS: `xcode-select --install`; ямар нэгийг нь суулгаагүй бол скрипт зогсож зөвлөнө),
GitHub-аас репо татах SSH түлхүүртэй байх (суулгаагүй бол §3). Репонуудыг нэг эцэг
хавтсанд **доорх нэрээр** байрлуулах — байхгүй репог скрипт өөрөө татна.

```bash
mkdir -p ~/gov && cd ~/gov
git clone git@github.com:bumaa7018/acquisition_backend.git government
cd government

./scripts/install-all.sh            # (эсвэл: make install-all)
```

Бусад горим:

| Команд | Юу хийх |
|---|---|
| `./scripts/install-all.sh` | Суулгах / шинэчлэх / давтан ажиллуулах (аюулгүй) |
| `./scripts/install-all.sh --check` | Юу ч build/асаахгүй, зөвхөн бүх системийг шалгана (`make install-check`) |
| `./scripts/install-all.sh --env-only` | Зөвхөн `.env` файлуудыг бэлдээд гарна (production-д нууц үг засахаас өмнө) |

**Production дээр анхны ажиллуулалтаас өмнө:** `./scripts/install-all.sh --env-only`
ажиллуулж, `government/.env` дахь `ADMIN_PASSWORD`, `DB_PASSWORD`, `AUTH_DB_PASSWORD`,
`MINIO_ROOT_PASSWORD`, `S3_SECRET_KEY` (= `MINIO_ROOT_PASSWORD`), `S3_ACCESS_KEY`
(= `MINIO_ROOT_USER`)-ийг солиод, дараа нь бүтэн скриптийг ажиллуулна. PostgreSQL-ийн
нууц үгийг volume үүссэний дараа `.env`-ээр солих боломжгүй.

Анхны ажиллуулалт **15–40 минут** (image build). Дараагийн ажиллуулалт хурдан.
Амжилттай бол төгсгөлд `Систем: http://localhost:3000` гэж хэвлэнэ. Скрипт алдаа
гарвал **зогсоод шалтгааныг хэлнэ** — §15-аас харгалзах мөрийг хараад засаж, **скриптийг
дахин ажиллуулна** (давтахад аюулгүй, дууссан хэсгийг алгасна).

### Скрипт юу хийдэг вэ (дарааллаар)

| № | Скриптийн алхам | Хийх зүйл | Гараар хийх бол | Алдаа гарвал |
|:-:|---|---|---|---|
| 1 | Урьдчилсан шалгалт | `docker`, `compose`, `git`, `make`, `curl`, daemon, сул диск | §2, §3 | §15: `permission denied … docker.sock`, диск дүүрсэн |
| 2 | Репонууд | Байхгүй репог татна (байгааг алгасна) | §4 | SSH түлхүүр/хандалт; хавтасны нэр |
| 3 | `.env` файлууд | Байхгүй `.env`-г `.env.example`-ээс үүсгэнэ (**байгааг дарж бичихгүй**); шинэ Backend `.env`-д JWT түлхүүр, `MIDDLEWARE_PASSWORD`-ийг санамсаргүй болгож, Middleware/GeoServer `.env`-д ижил байх утгуудыг (нууц үг, `AUTH_DB_HOST=postgres`) хуулна | §6, §8, §9, §10 | Нууц үг зөрвөл Middleware/GeoServer холбогдохгүй — `.env` утгуудыг тулгаж, §6-ийн хүснэгтийг үз |
| 4 | Backend + PostgreSQL + MinIO | `gov_network` үүсгэж, `make up`; `/health/ready` хүртэл хүлээнэ. API migration, seed, `gov-files` bucket-ийг өөрөө үүсгэнэ | §5, §6 | Build сүлжээний алдаа → скрипт өөрөө 2 удаа дахин оролдоно; порт эзэлсэн → §15 |
| 5 | MinIO шалгалт | `mc ready`, bucket `gov-files`, бичих/унших туршилт, `api → minio:9000` | §7 | §7-гийн алдааны хүснэгт |
| 6 | Middleware | `make docker-up`; container ажиллаж, HTTP хариулж буйг шалгана (401 = хэвийн) | §8 | `AUTH_DB_HOST=postgres` эсэх; `docker logs goverment-middleware` |
| 7 | GeoServer | `make up` (build → асаах → view/давхарга/style нийтлэх); REST болон `land` давхаргыг шалгана | §9 | `make -C ../government-geoserver config`-ийг дахин ажиллуул; §15 |
| 8 | Frontend | `make up`; `/login` 200, `frontend → api/minio/geoserver` шалгана | §10 | `NEXT_*` утгууд; RAM (6 GB+); §15 |

Гараар алхам алхмаар суулгах эсвэл тодорхой хэсгийг дахин хийхэд доорх §1–§15-г ашиглана.

> Энэ файл 4 репо (`government`, `goverment-middleware`, `government-geoserver`,
> `government-frontend`) болгонд **ижил** байна. Аль нэгийг нь уншаад бүх системийг
> суулгаж болно.

---

# Алхам бүрийн дэлгэрэнгүй (гараар суулгах, алдаа засах)

Доорх нь скрипт дотор яг юу болдгийг тайлбарласан хэсэг. Дараалал чухал —
өмнөх алхам бэлэн болоогүй байхад дараагийнхыг асаахгүй.

## 1. Системийн бүтэц ба асаах дараалал

| Дараалал | Бүрэлдэхүүн | Репо (локал хавтас) | Порт | Юунаас хамаарах |
|:-:|---|---|---|---|
| 0 | Docker сүлжээ `gov_network` | — | — | — |
| 1 | PostgreSQL + PostGIS (`appdb`, `authdb`) | `government` | 5432 | сүлжээ |
| 1 | **MinIO** (файлын систем, bucket `gov-files`) | `government` | 9000, 9001 (зөвхөн localhost) | сүлжээ |
| 1 | Backend API (Go) | `government` | 8080 | PostgreSQL, MinIO |
| 1 | Loki / Promtail / Grafana (лог) | `government` | 3001 | сүлжээ |
| 2 | Дундын сервис (middleware) | `goverment-middleware` | 8081 | PostgreSQL (`authdb`) |
| 3 | GeoServer (газрын зураг) | `government-geoserver` | 8600 (зөвхөн localhost) | PostgreSQL `appdb` — Backend-ийн **migration дууссан** байх ёстой |
| 4 | Frontend (Next.js) | `government-frontend` | 3000 (`.env`-д `FRONTEND_PORT`) | Backend, GeoServer, MinIO |

Яагаад ийм дараалал вэ:

* **Backend эхлээд.** `make up` нь PostgreSQL, MinIO, API-г нэг дор асаана. API асахдаа
  өгөгдлийн сангийн migration болон анхны өгөгдлийг (админ хэрэглэгч, эрх, лавлах)
  **өөрөө** үүсгэнэ, MinIO-д `gov-files` bucket-ийг үүсгэнэ.
* **Middleware Backend-ийн дараа.** Тэр Backend-ийн PostgreSQL дахь `authdb`-д холбогдоно
  (`authdb`-г Backend-ийн PostgreSQL container үүсгэдэг).
* **GeoServer Backend-ийн дараа.** `make up` нь `appdb` доторх хүснэгтүүдээс (`parcel`,
  `land_acquisition` …) view үүсгэж давхарга нийтэлдэг — эдгээр хүснэгтийг Backend-ийн
  migration үүсгэдэг.
* **Frontend хамгийн сүүлд.** Тэр Backend (`api:8080`), GeoServer (`geoserver:8080`),
  MinIO (`minio:9000`)-д `gov_network` дотроос хандана.

## 2. Серверт тавигдах шаардлага

### 2.1 Техник хангамж

| | Доод хэмжээ | Санал болгох |
|---|---|---|
| CPU | 4 цөм | 8 цөм |
| RAM | 8 GB | 16 GB |
| Диск | 30 GB сул | 100 GB+ (файл, ортофото MinIO-д хуримтлагдана) |

> Docker Desktop (Mac/Windows) ашиглаж байгаа бол Settings → Resources → Memory-г
> **6 GB+** болгоно. 4 GB-д frontend-ийн `next build` OOM-оор унах магадлалтай.

### 2.2 Програм хангамж

Сервер дээр **зөвхөн дараах** хэрэгтэй. Go, Node.js, PostgreSQL-ийг сервер дээр
суулгах **шаардлагагүй** — бүгд Docker image дотор build хийгдэнэ.

| Програм | Хувилбар | Шалгах команд |
|---|---|---|
| Docker Engine | 24+ | `docker --version` |
| Docker Compose plugin (v2) | 2.20+ | `docker compose version` |
| git | дурын | `git --version` |
| make | дурын | `make --version` |
| curl | дурын | `curl --version` |

Үйлдлийн систем: Ubuntu 22.04 / 24.04 LTS (санал болгох), эсвэл Docker Desktop-тэй macOS.

### 2.3 Сүлжээ

Суулгах үед дараах хаягуудад **гарах** холболт нээлттэй байх ёстой:

* `github.com` — репо татах (SSH түлхүүр эсвэл token шаардана)
* `registry-1.docker.io`, `docker.osgeo.org`, `docker.io/bitnamilegacy` — Docker image (MinIO: `bitnamilegacy/minio`)
* `build.geoserver.org` — GeoServer-ийн COG plugin (image build хийх үед татна)
* `proxy.golang.org`, `registry.npmjs.org`, `dl-cdn.alpinelinux.org` — build хамаарал

Гаднаас нээх порт (firewall): зөвхөн **80/443 (эсвэл `FRONTEND_PORT`)**. Бусдыг нь
нээхгүй. Анхаар: PostgreSQL `5432` нь `0.0.0.0`-д нийтлэгддэг — firewall-аар
**заавал хаана** (`ufw deny 5432`), эс бөгөөс баазад интернетээс хандана.
MinIO (9000/9001), GeoServer (8600) нь зөвхөн `127.0.0.1`-д нийтлэгдэнэ.

### 2.4 Аль хэдийн суусан сервер дээр давтан ажиллуулах

Заавар **давтан ажиллуулахад аюулгүй** (idempotent):

* Docker/git/make аль хэдийн байвал Алхам 0-г алгасна.
* Репо хавтас байвал `git clone` алгасагдана.
* `[ -f .env ] || cp .env.example .env` — **одоо байгаа `.env`-г дарж бичихгүй** (байхгүй бол л үүсгэнэ).
  Хуучин `.env`-д шинэ хувьсагч нэмэгдсэн эсэхийг `diff .env.example .env`-ээр харна.
* `docker network create` нь сүлжээ байвал алгасагдана.
* `make up` нь volume-ийг **хөндөхгүй** — PostgreSQL/MinIO-ийн өгөгдөл хэвээр, зөвхөн
  image дахин build хийгдэж container шинэчлэгдэнэ. Backend нь шинэ migration-г өөрөө хийнэ.
* GeoServer-ийн `make config` нь давтахад аюулгүй.
* Диск дүүрсэн бол ашиглагдаагүй зүйлийг цэвэрлэнэ (**ажиллаж буй/зогссон container-ийн
  volume-д хүрдэггүй**): `docker builder prune -af && docker image prune -f && docker volume prune -f`.
  Яг ашиглагдаагүй гэдгийг шалгахгүйгээр `docker system prune -a --volumes` ажиллуулахгүй.

## 3. Алхам 0 — Docker суулгах (Ubuntu)

`docker compose version` амжилттай ажиллаж байвал **энэ алхмыг алгасна**.

```bash
sudo apt-get update
sudo apt-get install -y ca-certificates curl gnupg git make
sudo install -m 0755 -d /etc/apt/keyrings
curl -fsSL https://download.docker.com/linux/ubuntu/gpg | sudo gpg --dearmor -o /etc/apt/keyrings/docker.gpg
sudo chmod a+r /etc/apt/keyrings/docker.gpg
echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.gpg] https://download.docker.com/linux/ubuntu $(. /etc/os-release && echo $VERSION_CODENAME) stable" \
  | sudo tee /etc/apt/sources.list.d/docker.list >/dev/null
sudo apt-get update
sudo apt-get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
sudo systemctl enable --now docker
sudo usermod -aG docker "$USER"     # дараа нь logout/login хийнэ
```

Шалгах:

```bash
docker --version && docker compose version && make --version | head -1
docker run --rm hello-world
```

## 4. Алхам 1 — Репонуудыг татах

**Дөрвөн репо нэг эцэг хавтсанд, доорх НЭРЭЭР зэрэгцэж байх ёстой.** Backend-ийн
`Makefile` нь `../goverment-middleware` (дундын сервис) болон `../government-frontend`
гэж харьцангуй замаар хандана. GitHub дээрх нэр нь локал хавтасны нэрээс **өөр**
тул хавтасны нэрийг заавал зааж өгнө:

```bash
mkdir -p ~/gov && cd ~/gov

[ -d government ]            || git clone git@github.com:bumaa7018/acquisition_backend.git     government
[ -d goverment-middleware ]  || git clone git@github.com:bumaa7018/acquisition_middleware.git  goverment-middleware
[ -d government-geoserver ]   || git clone git@github.com:bumaa7018/acquisition_geoserver.git   government-geoserver
[ -d government-frontend ]    || git clone git@github.com:bumaa7018/acquisition_frontend.git    government-frontend

ls    # government  goverment-middleware  government-geoserver  government-frontend
```

> Хавтас аль хэдийн байвал дээрх команд түүнийг алгасна. Шинэчлэх бол `git -C <хавтас> pull --ff-only`.

## 5. Алхам 2 — Docker сүлжээ үүсгэх

Бүх сервис нэг `gov_network` сүлжээнд нэгдэнэ (`external: true`). Үүнийг **гараар,
эхлээд** үүсгэнэ:

```bash
docker network inspect gov_network >/dev/null 2>&1 || docker network create gov_network
docker network ls | grep gov_network
```

## 6. Алхам 3 — Backend + PostgreSQL + MinIO (`government`)

```bash
cd ~/gov/government
[ -f .env ] || cp .env.example .env
```

`.env`-г засна. **Production дээр дараах утгуудыг заавал солино:**

| Хувьсагч | Юу хийх |
|---|---|
| `JWT_ACCESS_SECRET`, `JWT_REFRESH_SECRET` | 32+ тэмдэгт санамсаргүй: `openssl rand -hex 32` |
| `DB_PASSWORD`, `AUTH_DB_PASSWORD` | PostgreSQL нууц үг (хоёр утга **ижил**, анхны асаалтаас өмнө) |
| `ADMIN_PASSWORD`, `FINANCE_PASSWORD` | Системийн админ / санхүүгийн анхны нууц үг |
| `MINIO_ROOT_USER`, `MINIO_ROOT_PASSWORD` | MinIO нэвтрэх нэр/нууц үг |
| `S3_ACCESS_KEY`, `S3_SECRET_KEY` | **`MINIO_ROOT_USER` / `MINIO_ROOT_PASSWORD`-тай яг ижил** |
| `MIDDLEWARE_PASSWORD` | Дундын сервистэй **ижил** байх ёстой (Алхам 5) |
| `GRAFANA_ADMIN_PASSWORD` | Grafana нууц үг |
| `EMAIL_*`, `EMAIL_RESET_URL` | Нууц үг сэргээх имэйл (хоосон орхивол log-д хэвлэнэ) |

Хэвээр үлдээх утгууд (Docker compose өөрөө container дотор override хийдэг):
`DB_HOST`, `AUTH_DB_HOST`, `S3_ENDPOINT`, `MIDDLEWARE_BASE_URL`, `GEOSERVER_URL`.

> **Анхаар:** PostgreSQL-ийн нууц үгийг **анхны асаалтаас өмнө** тогтооно. Volume
> үүссэний дараа `.env` дахь нууц үгийг солиход бааз дахь нууц үг солигдохгүй.
> `XYP_BASE_URL`, `SOURCE_FTP_*` нь гадаад (УБЕГ/ГУС) системийн хаяг — холболтгүй
> орчинд хэвээр үлдээж болно, зөвхөн тэр функцууд "холбогдоогүй" гэж хариулна.

Асаах:

```bash
make up
```

`make up` нь дарааллаар: image build (**анхны удаа 5–15 минут**) → `postgres`
(healthcheck-ээр хүлээнэ) → `minio` (healthcheck-ээр хүлээнэ) → `api` (migration +
seed) → `loki`/`promtail`/`grafana`. Бүгд `healthy` болтол `--wait` хүлээнэ.

Шалгах. Эхлээд `government` хавтсанд compose-ийн товчлолыг тодорхойлно (энэ
shell-д л хүчинтэй; дараагийн алхмуудад дахин хэрэглэнэ):

```bash
cd ~/gov/government
export GOV_COMPOSE="docker compose -f deployments/docker-compose.yml -f deployments/docker-compose.minio.yml -f deployments/docker-compose.logging.yml --env-file .env"

$GOV_COMPOSE ps
curl -s http://localhost:8080/health          # {"status":"ok"...}
curl -s http://localhost:8080/health/ready    # DB ping
$GOV_COMPOSE logs api 2>&1 | grep -iE "migrat|seed|bucket|listening|error" | tail -20
```

Хүлээгдэх үр дүн: `postgres`, `minio`, `api` — `healthy`; `/health/ready` — OK;
логд migration/seed дууссан, `ERROR` байхгүй.

## 7. Алхам 4 — MinIO (файлын систем) ажиллаж байгааг шалгах

MinIO нь Алхам 3-д Backend-тэй хамт асна (тусдаа репо байхгүй). **Системд оруулсан
бүх файл (баримт, зураг, тайлан, ортофото) энд хадгалагдана**, иймд frontend асаахаас
өмнө заавал шалгана.

```bash
cd ~/gov/government
set -a; . ./.env; set +a
# $GOV_COMPOSE нь Алхам 3-д тодорхойлогдсон (шинэ shell бол дахин export хий)

# 1) Container healthy эсэх  → "healthy"
$GOV_COMPOSE ps minio

# 2) MinIO өөрөө бэлэн эсэх
$GOV_COMPOSE exec -T minio curl -sf http://localhost:9000/minio/health/ready && echo "minio ready"

# 3) API bucket үүсгэсэн эсэх (gov-files харагдах ёстой)
$GOV_COMPOSE exec -T minio sh -c \
  "mc alias set local http://localhost:9000 '$MINIO_ROOT_USER' '$MINIO_ROOT_PASSWORD' >/dev/null && mc ls local"

# 4) Бичих/унших бодит туршилт
echo "install-check" | $GOV_COMPOSE exec -T minio sh -c \
  "mc pipe local/gov-files/_install_check/ping.txt"
$GOV_COMPOSE exec -T minio mc cat local/gov-files/_install_check/ping.txt   # install-check
$GOV_COMPOSE exec -T minio mc rm local/gov-files/_install_check/ping.txt

# 5) Backend (api) container-аас minio:9000-д хүрч байгаа эсэх (gov_network дотор)
$GOV_COMPOSE exec -T api wget -qO- http://minio:9000/minio/health/live && echo "minio live (api -> minio)"

# 6) Хост дээрээс (S3 API зөвхөн localhost-д)
curl -sf http://localhost:9000/minio/health/ready && echo "minio ready"
```

Консол: `http://localhost:9001` (зөвхөн сервер дээрээс; алсаас SSH tunnel:
`ssh -L 9001:localhost:9001 user@server`). Нэвтрэх: `MINIO_ROOT_USER` /
`MINIO_ROOT_PASSWORD`.

Алдаа гарвал:

| Шинж тэмдэг | Шалтгаан / засвар |
|---|---|
| `unauthorized: access to the requested resource is not authorized` / `pull access denied for minio/minio` | MinIO албан ёсны image-ээ (`minio/minio`, `quay.io/minio/minio`) нийтлэхээ больсон. `docker-compose.minio.yml` нь `docker.io/bitnamilegacy/minio:2025.7.23`-г ашиглах ёстой — `git pull` хийж шинэ хувилбараа ав. Энэ image-ийг татаж чадахгүй бол `docker pull docker.io/bitnamilegacy/minio:2025.7.23`-аар сүлжээгээ шалга |
| API логд `bucket check failed` | MinIO унтарсан эсвэл `S3_ACCESS_KEY` ≠ `MINIO_ROOT_USER`. `docker compose ... restart api` |
| Frontend-ээс файл `403 SignatureDoesNotMatch` | Frontend-ийн `NEXT_S3_ENDPOINT` нь Backend-ийн `S3_ENDPOINT`-той ижил хаяг (`minio:9000`) биш |

## 8. Алхам 5 — Дундын сервис (`goverment-middleware`)

Backend нь ГУС-ийн өгөгдлийг (нэгж талбар, төлөвлөгөө) энэ сервисээр дамжуулан
уншдаг. Энэ нь Алхам 3-ын PostgreSQL-ийн `authdb`-д холбогдоно.

```bash
cd ~/gov/goverment-middleware
[ -f .env ] || cp .env.example .env
```

`.env`-г засна:

```ini
APP_PORT=8081
# Backend-ийн .env дэх MIDDLEWARE_USERNAME / MIDDLEWARE_PASSWORD-той ЯГ ИЖИЛ
MIDDLEWARE_USERNAME=government-api
MIDDLEWARE_PASSWORD=<Backend-ийн MIDDLEWARE_PASSWORD>

# Docker дотор ажиллах үед PostgreSQL container-ийн нэр "postgres" (localhost БИШ)
AUTH_DB_HOST=postgres
AUTH_DB_PORT=5432
AUTH_DB_USER=postgres
AUTH_DB_PASSWORD=<Backend-ийн AUTH_DB_PASSWORD>
AUTH_DB_NAME=authdb
AUTH_DB_SSLMODE=disable
```

> Бодит ГУС (ЛМ) сангаар ажиллуулах бол `AUTH_DB_*`-г ГУС-ийн сангийн (`lm_0003`)
> хаяг/эрхээр солино. Тэр сан руу зөвхөн **унших** (SELECT) эрх хангалттай.

Асаах:

```bash
make docker-up
```

Шалгах:

```bash
docker ps --filter name=goverment-middleware --format '{{.Names}}  {{.Status}}'
docker logs goverment-middleware 2>&1 | tail -5
curl -s -o /dev/null -w "%{http_code}\n" http://localhost:8081/parcel/info/0   # 401 — сервис ажиллаж, нэвтрэлт шаардаж байна
```

Backend-тэй нэг сүлжээнд байгааг шалгах (`HTTP/1.1 401 Unauthorized` ирвэл сүлжээ зөв):

```bash
cd ~/gov/government
$GOV_COMPOSE exec -T api wget -S -O- http://goverment-middleware:8081/ 2>&1 | head -3
```

## 9. Алхам 6 — GeoServer (`government-geoserver`)

```bash
cd ~/gov/government-geoserver
[ -f .env ] || cp .env.example .env
```

`.env`-г засна:

```ini
GEOSERVER_PORT=8600
GEOSERVER_ADMIN=admin
GEOSERVER_PASS=<шинэ нууц үг>        # Backend .env-ийн GEOSERVER_PASS-тай ижил

DB_HOST=postgres                     # PostgreSQL container-ийн нэр
DB_PORT=5432
DB_USER=postgres
DB_PASSWORD=<Backend-ийн DB_PASSWORD>
DB_NAME=appdb

# ГУС-ийн бүртгэлийн сан. Хоосон орхивол ГУС-ийн 2 давхарга алгасагдана (хэвийн).
GUS_DB_HOST=
```

> Backend `.env`-ийн `GEOSERVER_PASS`-г мөн ижил утгаар тохируулна (API нь дроны
> давхаргыг GeoServer REST-ээр үүсгэдэг). Нууц үг солих бол Backend-ийг
> `docker compose ... up -d api`-аар дахин ачаална.

Асаах (image build → асаах → бэлэн болтол хүлээх → давхарга нийтлэх бүгд нэг командаар):

```bash
make up
```

`make up` дараах зүйлийг дарааллаар хийнэ: image build (COG plugin татна) →
`geoserver` container асаах → REST бэлэн болтол хүлээх → `make config`:
view-ууд үүсгэх, `land` workspace + `postgis_main` datastore, давхаргууд, SLD style.
`make config` нь **давтан ажиллуулж болно** (idempotent).

Шалгах:

```bash
cd ~/gov/government-geoserver
set -a; . ./.env; set +a
docker compose ps geoserver                                                        # healthy

# Давхаргууд нийтлэгдсэн эсэх (v_parcel_status, v_parcel_public … харагдах ёстой)
curl -s -u "$GEOSERVER_ADMIN:$GEOSERVER_PASS" \
  "http://localhost:${GEOSERVER_PORT:-8600}/geoserver/rest/workspaces/land/layers.json" | head -c 600; echo

# WMS ажиллаж байгаа эсэх
curl -s "http://localhost:${GEOSERVER_PORT:-8600}/geoserver/land/wms?service=WMS&request=GetCapabilities" | grep -c "<Layer"

# Frontend-ийн хандах дотоод хаяг (gov_network дотроос)
docker run --rm --network gov_network alpine:3.20 \
  wget -S -O /dev/null http://geoserver:8080/geoserver/web/ 2>&1 | head -2
```

Хэрэв `make up` "▶ [1/4]" дээр унавал: PostgreSQL ажиллаж, Алхам 3 амжилттай
дууссан эсэх, `.env`-ийн `DB_PASSWORD` зөв эсэхийг шалгана. Засаад `make config`-г
дахин ажиллуулна.

## 10. Алхам 7 — Frontend (`government-frontend`)

```bash
cd ~/gov/government-frontend
[ -f .env ] || cp .env.example .env
```

`.env.example`-ийн анхдагч утгууд Docker орчинд зөв. Зөвхөн хэрэгтэйг нь засна
(GeoServer-ийн хаяг container дотор **8080**, host-ийн 8600 биш):

```ini
NEXT_API_URL=http://api:8080
NEXT_GS_URL=http://geoserver:8080
NEXT_S3_ENDPOINT=http://minio:9000         # Backend-ийн S3_ENDPOINT-той ИЖИЛ хост (minio:9000)
NEXT_S3_BUCKET=gov-files
FRONTEND_PORT=3000                         # production дээр 80
NEXT_PUBLIC_CESIUM_ION_TOKEN=              # 3D газрын зураг; https://ion.cesium.com (хоосон бол өндөршилгүй)
```

> `NEXT_API_URL`, `NEXT_GS_URL`, `NEXT_PUBLIC_CESIUM_ION_TOKEN` нь **image build үед**
> бэхлэгдэнэ — солих бол `make up`-г (дахин build) дахин ажиллуулна.

Асаах:

```bash
make up
```

(`make up` нь `gov_network` байгаа эсэхийг шалгаад, image build хийж (**анхны удаа
5–20 минут**), асаана.)

Шалгах:

```bash
docker compose ps
curl -s -o /dev/null -w "%{http_code}\n" http://localhost:${FRONTEND_PORT:-3000}/login    # 200
```

Frontend-ээс Backend, MinIO, GeoServer-т хүрч буйг шалгах:

```bash
docker compose exec -T frontend wget -qO- http://api:8080/health
docker compose exec -T frontend wget -qO- http://minio:9000/minio/health/live && echo "minio ok"
docker compose exec -T frontend wget -S -O /dev/null http://geoserver:8080/geoserver/web/ 2>&1 | head -2
```

## 11. Алхам 8 — Бүхэл системийн эцсийн шалгалт

1. Хөтөч дээр `http://<сервер>:3000` нээж, `.env` дахь `ADMIN_USERNAME` /
   `ADMIN_PASSWORD`-оор нэвтэрнэ (анхдагч: `admin` / `Admin123!` — **нэн даруй солино**).
2. Нэвтэрмэгц Dashboard харагдаж, газрын зурагт суурь зураг ачаалагдах ёстой.
3. API-аар шалгах:

```bash
curl -s -X POST http://localhost:8080/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"<ADMIN_PASSWORD>"}' | head -c 300
```

4. Бүх container-ийн төлөв:

```bash
docker ps --format 'table {{.Names}}\t{{.Status}}\t{{.Ports}}'
```

Хүлээгдэх 9 container: `postgres`, `minio`, `api` (Backend), `gov_loki`, `gov_promtail`,
`gov_grafana`, `goverment-middleware`, `geoserver`, `frontend` — бүгд `Up` (боломжтой
бол `healthy`).

## 12. Зогсоох, дахин асаах дараалал

**Асаах дараалал** (сервер reboot хийсний дараа): PostgreSQL/MinIO/API → middleware →
GeoServer → frontend. Container-ууд `restart` бодлоготой тул Docker асмагц ихэнх нь
өөрөө босно. Хэрэв ямар нэг нь буруу дарааллаар босож унасан бол:

```bash
cd ~/gov/government && make up                      # postgres, minio, api, лог
cd ~/gov/goverment-middleware && make docker-up
cd ~/gov/government-geoserver && make up
cd ~/gov/government-frontend && make up
```

**Зогсоох** (урвуу дараалал — өгөгдөл **устахгүй**):

```bash
cd ~/gov/government-frontend && make down
cd ~/gov/government-geoserver && make down
cd ~/gov/goverment-middleware && make docker-down
cd ~/gov/government && make down
```

> **ХЭЗЭЭ Ч** `make reset` (`docker compose down -v`) ажиллуулахгүй — PostgreSQL ба
> MinIO volume-ийг устгаж бүх өгөгдөл, файлыг арчина.

## 13. Шинэчлэх (update)

Ижил дарааллаар, репо бүрд:

```bash
git pull --ff-only
```

дараа нь тухайн репогийн `make up` (frontend, geoserver) / `make deploy` (backend) /
`make docker-up` (middleware). Backend migration-ийг өөрөө хийнэ.

## 14. Нөөцлөлт (backup)

```bash
cd ~/gov/government && set -a && . ./.env && set +a
$GOV_COMPOSE exec -T postgres pg_dump -U "$DB_USER" -Fc "$DB_NAME"       > appdb_$(date +%F).dump
$GOV_COMPOSE exec -T postgres pg_dump -U "$DB_USER" -Fc "$AUTH_DB_NAME"  > authdb_$(date +%F).dump
# MinIO файлууд (өгөгдөл /bitnami/minio/data): volume нэрийг `docker volume ls | grep minio_data`-аас хар
docker run --rm -v "$(docker volume ls -q | grep minio_data | head -1)":/data -v "$PWD":/backup alpine:3.20 \
  tar czf /backup/minio_$(date +%F).tgz -C /data .
```

## 15. Түгээмэл алдаа

| Шинж тэмдэг | Засвар |
|---|---|
| `network gov_network declared as external, but could not be found` | Алхам 2-ыг хийгээгүй: `docker network create gov_network` |
| `make up` (backend) `port is already allocated` (5432/8080/9000) | Порт эзэлсэн: `sudo lsof -i :5432`; тэр програмыг зогсооно |
| Image build үед `npm error network` / `go mod download` timeout | Сүлжээ түр тасарсан — тухайн репогийн `make up`-г дахин ажиллуул (cache-тэй тул үргэлжилнэ). Тогтмол бол §2.3-ийн хаягууд нээлттэй эсэхийг шалга |
| Frontend `next build` `SIGKILL` | RAM хүрэлцэхгүй (Docker VM-д 6 GB+ өг) |
| Frontend нэвтэрмэгц бүх хүсэлт 502 | Frontend `.env`-ийн `NEXT_API_URL` буруу, эсвэл Backend `unhealthy` |
| Газрын зураг хоосон, WMS 404 | GeoServer-ийн `make config` дууссан эсэх; `NEXT_GS_URL=http://geoserver:8080` эсэх |
| Файл татах/байршуулах 502/403 | Алхам 4-ийн хүснэгтийг үз |
| Middleware `connection refused` | `AUTH_DB_HOST=postgres` (localhost биш) эсэх; `make docker-down && make docker-up` |
| `permission denied ... docker.sock` | `sudo usermod -aG docker $USER` хийж logout/login |

Логууд: `docker logs <container> --tail 200`; Grafana (`http://localhost:3001`) дахь
Loki-оор бүх container-ийн лог.
