## Índice

0. [Ficha del proyecto](#0-ficha-del-proyecto)
1. [Descripción general del producto](#1-descripción-general-del-producto)
2. [Arquitectura del sistema](#2-arquitectura-del-sistema)
3. [Modelo de datos](#3-modelo-de-datos)
4. [Especificación de la API](#4-especificación-de-la-api)
5. [Historias de usuario](#5-historias-de-usuario)
6. [Tickets de trabajo](#6-tickets-de-trabajo)
7. [Pull requests](#7-pull-requests)

---

## 0. Ficha del proyecto

### **0.1. Tu nombre completo:**

Javier Ortega Cirugeda 

### **0.2. Nombre del proyecto:**

**CorreduCloud**: repositorio unificado multicompañía para corredurías de seguros, construido sobre Nextcloud y alimentado con ficheros EIAC.

### **0.3. Descripción breve del proyecto:**

CorreduCloud da a una correduría de seguros una **visión única de cada cliente**, sea cual sea la aseguradora con la que tenga contratadas sus pólizas. Un back-end en Go recibe los ficheros **EIAC** (XML) que distribuye la plataforma **CIMA** (https://www.cimaseg.es/wp-content/uploads/2026/10/209_IAC_ESP_DOC_DOCS-ESTANDAR-EIAC-V07-1_V06.pdf). Los valida, los normaliza en un repositorio unificado (PostgreSQL) y **publica la información en Nextcloud**: fichas de cliente, pólizas, recibos y siniestros como documentos etiquetados; contactos en la libreta de direcciones; y vencimientos en el calendario. Nextcloud es la interfaz de trabajo diaria y el gestor documental de la correduría.

La información se publica en Nextcloud como un **árbol de directorios con ficheros Markdown navegable** desde la aplicación [Markdown Wiki](https://github.com/JoaoMSacramento/markdown-wiki) de Nextcloud. El árbol funciona como una wiki: de la ficha del cliente se pasa a sus pólizas, recibos y siniestros, y de vuelta, siguiendo enlaces. Por eso los generadores de ficheros resuelven todas las referencias con **rutas relativas** a la posición de cada fichero dentro del árbol general, nunca con rutas absolutas ni URLs del servidor. Así los enlaces siguen funcionando aunque el árbol se mueva, se comparta o se sincronice con el cliente de escritorio.

### **0.4. URL del proyecto:**

**Pendiente de Generar el MPV**

### 0.5. URL o archivo comprimido del repositorio

https://github.com/jocirugeda/CorreduCloud

---

## 1. Descripción general del producto

### **1.1. Objetivo:**

**Problema.** Una correduría trabaja con muchas aseguradoras, y cada una entrega su información (pólizas, recibos, siniestros, liquidaciones) por canales y formatos distintos. Por eso:

- El mismo cliente aparece duplicado en varios sistemas y no hay una vista consolidada de su cartera.
- Los vencimientos, los recibos devueltos y los siniestros abiertos se controlan con hojas de cálculo o consultando cada portal de compañía.
- La documentación (condicionados, suplementos, partes, correos) está dispersa entre carpetas locales, correo electrónico y portales.

**Solución.** El sector ya cuenta con un estándar de intercambio, **EIAC** ("Estándar para el intercambio de información entre aseguradoras y corredores"), que la plataforma **CIMA** (operada por TIREA) promueve y documenta. CorreduCloud aprovecha ese estándar para:

1. **Ingerir** automáticamente los ficheros EIAC de todas las compañías.
2. **Unificar** clientes, pólizas, recibos y siniestros en un modelo de datos común, deduplicando clientes por NIF/NIE/CIF.
3. **Publicar** esa información en **Nextcloud**, una suite colaborativa *open source* y autoalojada. El equipo ya trabaja allí con archivos, contactos, calendario, chat y ofimática en línea.

**Para quién.**

| Perfil | Valor que obtiene |
|---|---|
| Gerente de correduría | Visión de la cartera completa por cliente, compañía y ramo. Control de vencimientos y comisiones. |
| Técnico/administrativo de cartera | Encuentra en segundos la póliza, el recibo o el documento de un cliente, sin entrar en portales de compañía. |
| Tramitador de siniestros | Ve todos los siniestros abiertos y su documentación en un único expediente. |
| Comercial | Ficha 360º del cliente para detectar oportunidades de venta cruzada. |

**Diferencial.** No se construye un ERP de correduría desde cero (como los productos comerciales tipo SoftQS). Se reutiliza Nextcloud como interfaz y almacén documental, y se aporta el valor en la **capa de integración EIAC y unificación de datos**. Los datos quedan bajo control de la correduría (soberanía del dato y RGPD).

### **1.2. Características y funcionalidades principales:**

| # | Funcionalidad | Descripción |
|---|---|---|
| F1 | **Ingesta de ficheros EIAC** | Recepción de ficheros XML EIAC (versiones **V06** y **V07.1**, que conviven desde el 16/11/2026) desde una carpeta de entrada en Nextcloud, un buzón SFTP o una subida por API. Validación contra los XSD oficiales, control de duplicados por hash e idempotencia. |
| F2 | **Repositorio unificado** | Normalización a un modelo común: compañías, clientes, pólizas, intervinientes (tomador, asegurado, beneficiario), recibos, siniestros y liquidaciones. Histórico de movimientos (nueva producción, suplemento, anulación, cartera). |
| F3 | **Deduplicación de clientes** | Identificación del cliente por documento (NIF/NIE/CIF normalizado), con fusión asistida cuando hay coincidencias dudosas (nombre + fecha de nacimiento + dirección). |
| F4 | **Publicación en Nextcloud** | Árbol de carpetas por cliente (`/Clientes/{NIF} - {Nombre}/Pólizas/{Compañía}-{Nº póliza}/…`) con ficha en Markdown/PDF por entidad, generada y actualizada automáticamente. |
| F5 | **Etiquetado** | Etiquetas colaborativas de Nextcloud (*system tags*) por compañía, ramo, estado (vigente, anulada, pendiente de cobro, siniestro abierto), año y tipo de documento, para búsquedas y filtros. |
| F6 | **Contactos unificados** | Cada cliente se sincroniza como contacto (CardDAV) en una libreta compartida "Clientes", con enlace a su carpeta. |
| F7 | **Vencimientos y recibos** | Calendarios compartidos (CalDAV) "Vencimientos" y "Recibos pendientes", con alertas configurables (p. ej. 60/30/15 días antes del vencimiento). |
| F8 | **Siniestros** | Expediente por siniestro con estado, fechas, notas de tramitación (V07.1 "Emisión de mensaje") y documentación vinculada. |
| F9 | **Repositorio documental** | Los documentos ajenos a EIAC (condicionados, DNI, correos, partes) se suben a la carpeta del cliente y se etiquetan. La búsqueda unificada se hace con Nextcloud *Unified Search* / *Full text search*. |
| F10 | **Comunicaciones** | Registro de comunicaciones por cliente (correo vía app Mail, conversaciones Talk) enlazadas desde su ficha. |
| F11 | **Panel de ingesta** | Estado de cada fichero procesado (OK, con avisos, rechazado), errores de validación y reintentos. |
| F12 | **Auditoría** | Trazabilidad de qué fichero EIAC originó cada dato, con fecha y versión. |

**Fuera de alcance del MVP:** emisión de pólizas hacia la compañía (flujo bidireccional EIAC), contabilidad, liquidación de comisiones a colaboradores y tarificación multicompañía.

### **1.3. Diseño y experiencia de usuario:**

El usuario **no aprende una aplicación nueva**: trabaja en Nextcloud (web, escritorio o móvil).

**Recorrido principal:**

1. **Acceso**: inicio de sesión en Nextcloud (SSO/2FA). El *Dashboard* muestra los widgets "Vencimientos próximos", "Recibos pendientes" y "Siniestros abiertos".
2. **Búsqueda de cliente**: en la búsqueda unificada se escribe el NIF o el nombre y aparecen la carpeta del cliente, su contacto y sus eventos de calendario.
3. **Carpeta del cliente**:
   ```
   /Clientes/12345678Z - GARCÍA LÓPEZ, MARÍA/
   ├── 00_Ficha_cliente.md            ← resumen 360º (pólizas, recibos, siniestros)
   ├── Pólizas/
   │   ├── MAPFRE-0960123456 (Autos)/
   │   │   ├── Ficha_poliza.md
   │   │   ├── Recibos/2026-01_R00123.md
   │   │   └── Documentos/Condicionado.pdf
   │   └── ALLIANZ-H77881 (Hogar)/…
   ├── Siniestros/
   │   └── 2026-0042 MAPFRE Autos/Ficha_siniestro.md
   └── Documentación/                 ← DNI, correos, otros
   ```
4. **Filtrado por etiquetas**: en *Files → Etiquetas*, por ejemplo `estado:pendiente_cobro` + `compañia:MAPFRE`.
5. **Calendario**: cada vencimiento es un evento con enlace a la ficha de la póliza.
6. **Panel de ingesta** (rol administrador): carpeta `/_EIAC/Entrada` donde se dejan los ficheros, más el informe `/_EIAC/Informes/{fecha}.md` con el resultado.

> _[Completar con capturas o vídeo cuando exista el MVP.]_

### **1.4. Instrucciones de instalación:**

**Requisitos:** Docker ≥ 24 y Docker Compose v2, Go ≥ 1.25 (solo para desarrollo), `make`.

```bash
# 1. Clonar
git clone <url-repositorio> correducloud && cd correducloud

# 2. Variables de entorno
cp .env.example .env
#   NC_URL, NC_ADMIN_USER, NC_APP_PASSWORD   → Nextcloud destino
#   DB_DSN=postgres://corredu:***@db:5432/corredu?sslmode=disable
#   EIAC_INBOX=/data/inbox  EIAC_XSD_DIR=/app/xsd

# 3. Entorno local completo (Nextcloud + PostgreSQL + Redis + back-end)
docker compose -f deploy/docker-compose.dev.yml up -d

# 4. Migraciones y datos semilla (compañías, ramos, etiquetas)
make migrate-up
make seed

# 5. Inicializar Nextcloud (carpetas raíz, etiquetas, libreta y calendarios compartidos)
docker compose exec backend correducloud bootstrap-nextcloud

# 6. Probar con ficheros EIAC de ejemplo
cp testdata/eiac/v06/*.xml ./data/inbox/
docker compose logs -f backend

# Desarrollo
make test        # go test ./... -race
make lint        # golangci-lint run
make run         # go run ./cmd/correducloud serve
```

Nextcloud local: `http://localhost:8080` (admin/admin, solo desarrollo). API: `http://localhost:8081/api/v1`.

> Los XSD y ejemplos oficiales EIAC se descargan de la Biblioteca EIAC de CIMA y **no se redistribuyen** en el repositorio. `make fetch-xsd` explica cómo colocarlos en `./xsd/{v06,v07_1}`.

---

## 2. Arquitectura del Sistema

### **2.1. Diagrama de arquitectura:**

```mermaid
flowchart LR
    subgraph EXT["Fuentes externas"]
        CIA[("Aseguradoras")]
        CIMA["Plataforma CIMA / EIAC"]
        CIA -->|"XML EIAC"| CIMA
    end

    subgraph VPS2["VPS 2 · Back-end de integración (Go)"]
        direction TB
        ING["Ingestor<br/>watcher Nextcloud / SFTP / API"]
        VAL["Validador XSD<br/>V06 · V07.1"]
        PAR["Parser + Mapper<br/>EIAC → dominio"]
        UNI["Servicio de unificación<br/>deduplicación de clientes"]
        DB[("PostgreSQL<br/>repositorio unificado")]
        Q[("Cola de trabajos<br/>tabla outbox")]
        PUB["Publicador<br/>GCS · refresco · CardDAV · CalDAV · OCS"]
        API["API REST admin<br/>/api/v1"]
        ING --> VAL
        VAL --> PAR
        PAR --> UNI
        UNI --> DB
        DB --> Q
        Q --> PUB
        API --> DB
    end

    subgraph VPS1["VPS 1 · Nextcloud Hub"]
        direction TB
        NC["Nextcloud<br/>Files · Contacts · Calendar · Talk · Mail"]
        NCDB[("BD Nextcloud<br/>MariaDB / PostgreSQL")]
        RED[("Redis")]
        OFF["Nextcloud Office"]
        RFR["Agente de refresco<br/>occ files:scan --shallow"]
        NC --- NCDB
        NC --- RED
        NC --- OFF
        RFR --> NC
    end

    subgraph GCP["Google Cloud Storage"]
        GCS[("Buckets de clientes<br/>fichas Markdown e informes")]
    end

    U["Usuarios correduría"]
    ADM["Administrador"]

    CIMA -->|"descarga / buzón SFTP"| ING
    U -->|"HTTPS"| NC
    NC -->|"carpeta /_EIAC/Entrada (WebDAV)"| ING
    PUB -->|"escribe ficheros (SDK GCS)"| GCS
    PUB -->|"refresco por directorio tocado"| RFR
    PUB -->|"CardDAV · CalDAV · etiquetas"| NC
    NC -->|"almacenamiento externo S3 / HMAC"| GCS
    ADM -->|"HTTPS + token"| API
```

**Patrón.** El back-end sigue una **arquitectura hexagonal** (puertos y adaptadores) con un *pipeline* de ingesta por etapas y el **patrón outbox** para publicar en Nextcloud:

- El **dominio** (cliente, póliza, recibo, siniestro) no depende de EIAC ni de Nextcloud.
- **Adaptadores de entrada:** lectores EIAC por versión (V06, V07.1) y API REST.
- **Adaptadores de salida:** PostgreSQL, Google Cloud Storage (ficheros) y Nextcloud (refresco de caché, CardDAV, CalDAV, etiquetas OCS).
- Cada cambio en el repositorio genera un evento en la tabla `outbox` dentro de la misma transacción. Un *worker* lo publica con reintentos, de modo que una caída de Nextcloud no hace perder datos.
- **Ficheros en GCS ([ADR 0001](docs/adr/0001-almacenamiento-gcs-externo.md)):** el back-end escribe las fichas directamente en buckets de GCP, que Nextcloud monta como **almacenamiento externo**. No envía ficheros a Nextcloud: tras escribir, pide un **refresco por cada directorio tocado** para actualizar la caché del sistema de ficheros de Nextcloud.

**Justificación y beneficios.**

| Decisión | Beneficio | Coste/limitación |
|---|---|---|
| Nextcloud como front-end | Sin desarrollo de UI. Gestor documental, contactos, calendario, móvil, 2FA y compartición ya resueltos. | Menos control sobre la UX; la "ficha" es un documento, no un formulario editable. |
| Back-end separado en otro VPS | Aísla la carga de proceso y los datos sensibles. Nextcloud se actualiza de forma independiente. | Dos servidores que operar y comunicación por red. |
| PostgreSQL como fuente de verdad | Consultas, deduplicación e históricos que Nextcloud no ofrece. Permite regenerar Nextcloud entero desde la BD. | Duplicación controlada de datos (BD + ficheros generados). |
| Go | Binario único, buen rendimiento con XML y concurrencia, despliegue simple en contenedor. | Ecosistema WebDAV/CalDAV menos maduro (se usan librerías `emersion/go-webdav`). |
| Outbox + worker | Consistencia eventual robusta e idempotente. | Retardo de segundos entre ingesta y visualización. |
| Ficheros en GCS montados como almacenamiento externo | Sin límite de capacidad en el VPS de Nextcloud; publicación rápida e independiente de su disponibilidad; el árbol se regenera entero desde la BD. | Agente de refresco en el VPS de Nextcloud; las ACL de *Group folders* no aplican dentro del montaje; los renombrados deben pasar por Nextcloud para conservar el `fileid`; coste de salida de GCS. |
| Adaptador por versión EIAC | V06 y V07.1 conviven sin tocar el dominio. | Mantener dos *mappers*. |

### **2.2. Descripción de componentes principales:**

| Componente | Tecnología | Responsabilidad |
|---|---|---|
| **Nextcloud Hub** | Nextcloud 31+ (Apache/PHP-FPM), MariaDB/PostgreSQL, Redis, Nextcloud Office (Collabora), *External storage support* | Interfaz de usuario, acceso a los buckets de GCS montados como almacenamiento externo, contactos (CardDAV), calendario (CalDAV), etiquetas colaborativas, búsqueda unificada, Talk y Mail. |
| **Ingestor** | Go, `net/http` + cliente WebDAV, `fsnotify` (modo SFTP/local) | Detecta ficheros nuevos en `/_EIAC/Entrada` (sondeo WebDAV con `PROPFIND` cada N minutos) o en el buzón SFTP. Calcula el SHA-256, registra `fichero_eiac` y mueve el fichero a `/_EIAC/Procesados` o `/_EIAC/Rechazados`. |
| **Validador XSD** | `libxml2` vía `xmllint` en contenedor (o `lestrrat-go/libxml2`) | Valida contra los XSD oficiales de la versión detectada (atributo de versión / *namespace*). |
| **Parser / Mapper EIAC** | Go `encoding/xml` en *streaming* (`xml.Decoder.Token`) | Convierte los mensajes EIAC (pólizas, recibos, siniestros, liquidaciones) en entidades de dominio. Un *mapper* por versión implementa la interfaz `eiac.Reader`. |
| **Servicio de unificación** | Go, reglas en código | Normaliza documentos (NIF/NIE/CIF con dígito de control), hace *upsert* idempotente por claves naturales (compañía + nº póliza, compañía + nº recibo…) y propone fusiones de clientes dudosos. |
| **Repositorio** | PostgreSQL 16, `pgx`, migraciones `golang-migrate`, consultas `sqlc` | Fuente de verdad, histórico de movimientos, outbox y auditoría. |
| **Publicador** | Go, SDK de Google Cloud Storage, WebDAV (`emersion/go-webdav`) para `MOVE` y etiquetas, OCS API, CardDAV, CalDAV, plantillas `text/template` | Genera fichas Markdown (y PDF opcional con `gotenberg`) y las escribe en GCS; pide el refresco de cada directorio tocado; asigna etiquetas, sincroniza contactos y eventos. |
| **Agente de refresco** | Servicio mínimo en el VPS de Nextcloud (o app de Nextcloud con endpoint OCS) | Recibe la lista de directorios tocados y ejecuta `occ files:scan --path … --shallow` para actualizar la caché de Nextcloud. |
| **API REST** | Go `net/http` (`chi`), OpenAPI 3 | Consultas de estado de ingesta, subida manual de ficheros, reprocesado y búsqueda de clientes. Uso administrativo e integraciones futuras. |
| **Observabilidad** | `log/slog` (JSON), Prometheus `/metrics`, Grafana opcional | Métricas de ficheros procesados, errores y latencia de publicación. |

### **2.3. Descripción de alto nivel del proyecto y estructura de ficheros**

Estructura basada en el *Standard Go Project Layout* con capas hexagonales:

```
correducloud/
├── cmd/
│   └── correducloud/          # main: subcomandos serve | worker | bootstrap-nextcloud | reprocess
├── internal/
│   ├── domain/                # Entidades y reglas de negocio puras (Cliente, Poliza, Recibo, Siniestro)
│   ├── app/                   # Casos de uso: IngestFile, UnifyClient, PublishEntity
│   ├── ports/                 # Interfaces: Repository, DocumentStore, ContactStore, CalendarStore, EIACReader
│   ├── adapters/
│   │   ├── eiac/
│   │   │   ├── v06/           # Mapper EIAC V06 → dominio
│   │   │   └── v071/          # Mapper EIAC V07.1 → dominio
│   │   ├── postgres/          # Implementación Repository (sqlc + pgx)
│   │   ├── nextcloud/         # WebDAV, OCS tags, CardDAV, CalDAV
│   │   └── httpapi/           # Handlers REST + middleware auth
│   ├── render/                # Plantillas de fichas (Markdown/PDF)
│   └── platform/              # config, logging, métricas
├── db/
│   ├── migrations/            # golang-migrate (*.up.sql / *.down.sql)
│   ├── queries/               # SQL para sqlc
│   └── seed/                  # compañías, ramos, etiquetas
├── api/openapi.yaml           # Contrato API
├── templates/                 # *.md.tmpl de fichas
├── testdata/eiac/             # Ficheros EIAC sintéticos (anonimizados)
├── deploy/                    # docker-compose dev/prod, Caddyfile, scripts de backup
├── docs/                      # ADRs y diagramas
├── Makefile
├── readme.md
└── prompts.md
```

`internal/domain` no importa ningún otro paquete del proyecto. Los adaptadores dependen de `ports`, nunca al revés.

### **2.4. Infraestructura y despliegue**

```mermaid
flowchart TB
    subgraph NET["Internet"]
        USR["Usuarios correduría"]
        ADMIN["Administrador"]
        CIMA["Plataforma CIMA"]
    end

    subgraph VPS1["VPS 1 · Nextcloud - 2 vCPU · 8 GB"]
        CADDY1["Caddy<br/>reverse proxy TLS"]
        NCAPP["Nextcloud AIO<br/>Docker"]
        NCDB1[("BD Nextcloud")]
        REDIS[("Redis")]
        STOR[("Volumen de datos<br/>aplicación y BD")]
        RFR1["Agente de refresco"]
        CADDY1 --> NCAPP
        CADDY1 --> RFR1
        NCAPP --> NCDB1
        NCAPP --> REDIS
        NCAPP --> STOR
        RFR1 --> NCAPP
    end

    subgraph GCP1["Google Cloud · región UE"]
        BKT[("Buckets GCS<br/>clientes · datos de salud")]
    end

    subgraph VPS2["VPS 2 · Back-end - 2 vCPU · 4 GB"]
        CADDY2["Caddy<br/>TLS"]
        BE["correducloud<br/>serve + worker"]
        PG[("PostgreSQL 16")]
        SFTP["Buzón SFTP<br/>opcional"]
        CADDY2 --> BE
        BE --> PG
        SFTP --> BE
    end

    BCK[("Backup externo S3<br/>restic cifrado")]

    USR -->|"HTTPS 443"| CADDY1
    ADMIN -->|"HTTPS 443 + lista blanca IP"| CADDY2
    CIMA -.->|"ficheros EIAC"| SFTP
    BE -->|"HTTPS 443 refresco · CardDAV · CalDAV · OCS"| CADDY1
    BE -->|"HTTPS · cuenta de servicio"| BKT
    NCAPP -->|"almacenamiento externo S3 / HMAC"| BKT
    STOR -->|"restic diario"| BCK
    PG -->|"pg_dump + restic"| BCK
```

- **VPS 1:** Nextcloud All-in-One (imagen oficial) en un VPS tipo Hostinger "Nextcloud hosting", con dominio propio y TLS automático. Aloja también el agente de refresco.
- **Google Cloud Storage:** buckets en una región de la UE con versionado de objetos, montados en Nextcloud como almacenamiento externo. Uno general y otro para los ramos con datos de salud, asignado solo al grupo autorizado ([ADR 0001](docs/adr/0001-almacenamiento-gcs-externo.md)).
- **VPS 2:** back-end en Docker Compose (`backend`, `postgres`, `caddy`). La red entre servidores va por HTTPS; opcionalmente se añade un túnel WireGuard.
- **CI/CD (GitHub Actions):**
  1. En cada PR: `gofmt`, `golangci-lint`, `go test -race ./...` y tests de integración con `testcontainers-go` (PostgreSQL + Nextcloud).
  2. En *merge* a `main`: construcción de imagen *distroless* multi-arch y publicación en GHCR con etiqueta `sha` + `semver`.
  3. Despliegue: *job* manual (`workflow_dispatch`) que entra por SSH en VPS 2 y hace `docker compose pull && docker compose up -d`. Las migraciones se ejecutan al arrancar con *advisory lock*.
- **Backups:** `restic` diario de PostgreSQL (`pg_dump`) y de la aplicación y BD de Nextcloud a almacenamiento S3 externo (los ficheros de clientes se protegen con el versionado y la retención de los buckets), con retención 7 d / 4 s / 12 m. Restauración probada trimestralmente.

### **2.5. Seguridad**

Se tratan **datos personales y, en salud y vida, datos de categoría especial** (RGPD art. 9). Prácticas:

- **Transporte:** TLS 1.2+ en todos los extremos (Caddy) y HSTS.
- **Autenticación en Nextcloud:** 2FA obligatoria (TOTP/WebAuthn), política de contraseñas y *brute-force protection* activada. SSO OIDC opcional.
- **Back-end → Nextcloud:** usuario técnico `svc-correducloud` con **app password** revocable, para contactos, calendarios, etiquetas y `MOVE`. El agente de refresco exige token y lista blanca de IP, y solo admite `files:scan --shallow` sobre rutas de los montajes de CorreduCloud.
- **Back-end → GCS:** cuenta de servicio con permiso de escritura solo sobre sus buckets. Nextcloud accede con claves HMAC de otra cuenta de servicio. Datos en región UE, contrato de encargado del tratamiento con Google y versionado de objetos.
- **API admin:** tokens Bearer con *scopes* (`ingest:write`, `clients:read`), almacenados con hash (argon2id), lista blanca de IPs y *rate limiting*.
- **Secretos:** solo por variables de entorno o *Docker secrets*, nunca en el repositorio. `gitleaks` se ejecuta en CI.
- **Mínimo privilegio en Nextcloud:** grupos `cartera`, `siniestros` y `gerencia`. Los montajes de almacenamiento externo se asignan por grupo; como las ACL de *Group folders* no aplican dentro de un montaje, los datos de salud van en un bucket y montaje propios.
- **Cifrado en reposo:** volúmenes cifrados (LUKS) y backups cifrados con restic.
- **Entrada no confiable:** el XML EIAC se procesa con `encoding/xml` (no resuelve entidades externas, lo que evita XXE), con tamaño máximo de fichero y validación XSD previa. Los nombres de carpeta se sanean para impedir *path traversal* (`../`) en las rutas de GCS, WebDAV y refresco.
- **SQL:** solo consultas parametrizadas (`sqlc`/`pgx`).
- **Auditoría y RGPD:** tabla `auditoria` con autor y fecha de cada cambio. Registro de actividades de tratamiento. Se puede exportar y suprimir los datos de un cliente (derechos ARSOPOL).
- **Dependencias:** `govulncheck` y Dependabot en CI. Imágenes *distroless* sin shell.

### **2.6. Tests**

| Tipo | Qué cubre | Ejemplo |
|---|---|---|
| Unitarios (dominio) | Validación NIF/NIE/CIF, reglas de estado de recibo y póliza, cálculo de próximo vencimiento | `TestNormalizeTaxID` con tabla de casos válidos e inválidos. |
| Unitarios (mappers EIAC) | V06 y V07.1 → dominio con ficheros *golden* en `testdata/` | `TestV06PolizaMapper_Autos`: compara la entidad resultante con `.golden.json`. |
| Integración repositorio | *Upsert* idempotente, deduplicación, outbox | `testcontainers-go` con PostgreSQL: ingerir el mismo fichero dos veces produce 0 cambios. |
| Integración Nextcloud | Escritura en el bucket, refresco, etiquetas, contactos y eventos | Contenedor `nextcloud:31` efímero con un bucket de pruebas montado como almacenamiento externo. Tras el refresco se verifica por `PROPFIND` que la ficha existe con sus etiquetas. |
| *Fuzzing* | Robustez del parser frente a XML malformado | `FuzzEIACDecoder` (Go nativo). |
| API | Contrato OpenAPI y autorización | `httptest` + validación del esquema con `kin-openapi`. |
| E2E | Fichero en `/_EIAC/Entrada` → ficha visible en Nextcloud | *Smoke test* en CI tras el despliegue a *staging*. |

---

## 3. Modelo de Datos

### **3.1. Diagrama del modelo de datos:**

```mermaid
erDiagram
    COMPANIA ||--o{ POLIZA : emite
    RAMO ||--o{ POLIZA : clasifica
    POLIZA ||--|{ POLIZA_INTERVINIENTE : tiene
    CLIENTE ||--o{ POLIZA_INTERVINIENTE : participa
    CLIENTE |o--o{ CLIENTE : "fusionado en"
    CLIENTE ||--o{ CONTACTO_CLIENTE : tiene
    CLIENTE ||--o{ COMUNICACION : registra
    POLIZA ||--o{ MOVIMIENTO_POLIZA : registra
    POLIZA ||--o{ RECIBO : genera
    POLIZA ||--o{ SINIESTRO : declara
    SINIESTRO ||--o{ NOTA_SINIESTRO : contiene
    CLIENTE |o--o{ DOCUMENTO : posee
    POLIZA |o--o{ DOCUMENTO : adjunta
    SINIESTRO |o--o{ DOCUMENTO : adjunta
    DOCUMENTO ||--o{ DOCUMENTO_ETIQUETA : etiquetado
    ETIQUETA ||--o{ DOCUMENTO_ETIQUETA : asignada
    COMPANIA |o--o{ FICHERO_EIAC : envia
    FICHERO_EIAC ||--o{ INCIDENCIA_INGESTA : produce
    FICHERO_EIAC ||--o{ MOVIMIENTO_POLIZA : origina
    FICHERO_EIAC |o--o{ RECIBO : origina
    FICHERO_EIAC |o--o{ CONTACTO_CLIENTE : origina

    COMPANIA {
        uuid id PK
        varchar codigo_dgs UK "clave DGSFP"
        varchar nombre "NOT NULL"
        varchar cif UK
        boolean activa "NOT NULL default true"
        varchar etiqueta_nc "NOT NULL"
    }
    RAMO {
        smallint id PK
        varchar codigo UK "codigo de ramo EIAC"
        varchar nombre "NOT NULL"
        boolean datos_salud "NOT NULL default false"
        varchar etiqueta_nc "NOT NULL"
    }
    CLIENTE {
        uuid id PK
        varchar tipo_documento "NIF / NIE / CIF / PAS - NOT NULL"
        varchar documento UK "normalizado - NOT NULL"
        varchar tipo_persona "F / J - NOT NULL"
        varchar nombre "NOT NULL"
        varchar apellido1
        varchar apellido2
        date fecha_nacimiento
        varchar nc_carpeta_path UK
        varchar nc_contacto_uid UK
        uuid fusionado_en FK "CLIENTE.id si fue fusionado"
        timestamptz creado_en "NOT NULL"
        timestamptz actualizado_en "NOT NULL"
    }
    CONTACTO_CLIENTE {
        uuid id PK
        uuid cliente_id FK "NOT NULL"
        varchar tipo "EMAIL / TEL / MOVIL / DIRECCION - NOT NULL"
        text valor "NOT NULL"
        boolean principal "NOT NULL default false"
        uuid origen_fichero_id FK "FICHERO_EIAC.id"
    }
    POLIZA {
        uuid id PK
        uuid compania_id FK "NOT NULL"
        smallint ramo_id FK "NOT NULL"
        varchar numero_poliza "NOT NULL - UK con compania_id y certificado"
        varchar certificado "NOT NULL default vacio - IdAplicacion de colectivas"
        varchar estado "VIGENTE / ANULADA / SUSPENDIDA / VENCIDA - NOT NULL"
        date fecha_efecto "NOT NULL"
        date fecha_vencimiento
        varchar forma_pago "ANUAL / SEMESTRAL / CUATRIMESTRAL / TRIMESTRAL / BIMESTRAL / MENSUAL / UNICA / IRREGULAR"
        numeric prima_total "precision 12.2"
        varchar producto
        text descripcion_riesgo
        varchar nc_carpeta_path UK
        timestamptz actualizado_en "NOT NULL"
    }
    POLIZA_INTERVINIENTE {
        uuid poliza_id PK, FK
        uuid cliente_id PK, FK
        varchar rol PK "TOMADOR / ASEGURADO / BENEFICIARIO / CONDUCTOR"
    }
    MOVIMIENTO_POLIZA {
        bigint id PK
        uuid poliza_id FK "NOT NULL"
        uuid fichero_id FK "NOT NULL"
        varchar tipo "NUEVA_PRODUCCION / SUPLEMENTO / ANULACION / CARTERA / REHABILITACION"
        date fecha_movimiento "NOT NULL"
        jsonb datos_origen "fragmento EIAC normalizado"
    }
    RECIBO {
        uuid id PK
        uuid poliza_id FK "NOT NULL"
        varchar numero_recibo "NOT NULL - UK con poliza_id"
        varchar tipo "NUEVA_PRODUCCION / CARTERA / SUPLEMENTO / EXTORNO"
        varchar estado "PENDIENTE / COBRADO / DEVUELTO / ANULADO - NOT NULL"
        date fecha_efecto "NOT NULL"
        date fecha_vencimiento
        numeric prima_neta "precision 12.2"
        numeric impuestos "precision 12.2"
        numeric prima_total "precision 12.2 - NOT NULL"
        numeric comision "precision 12.2"
        varchar nc_evento_uid
        uuid fichero_id FK "FICHERO_EIAC.id"
    }
    SINIESTRO {
        uuid id PK
        uuid poliza_id FK "NOT NULL"
        varchar numero_siniestro "NOT NULL - UK con poliza_id"
        date fecha_ocurrencia "NOT NULL"
        date fecha_apertura
        date fecha_cierre
        varchar estado "ABIERTO / EN_TRAMITE / CERRADO / RECHAZADO - NOT NULL"
        text descripcion
        numeric importe_reserva "precision 12.2"
        numeric importe_pagado "precision 12.2"
        varchar nc_carpeta_path UK
    }
    NOTA_SINIESTRO {
        bigint id PK
        uuid siniestro_id FK "NOT NULL"
        timestamptz fecha "NOT NULL"
        text texto "NOT NULL"
        varchar origen "EIAC / USUARIO"
    }
    DOCUMENTO {
        uuid id PK
        uuid cliente_id FK "nullable"
        uuid poliza_id FK "nullable"
        uuid siniestro_id FK "nullable - al menos una FK informada"
        varchar tipo "FICHA / CONDICIONADO / RECIBO / PARTE / IDENTIFICACION / OTRO"
        varchar nc_file_id UK "fileid de Nextcloud"
        varchar nc_path "NOT NULL"
        varchar sha256
        boolean generado "NOT NULL - true si es ficha automatica"
        timestamptz creado_en "NOT NULL"
    }
    ETIQUETA {
        int id PK
        varchar nombre UK "ej. compania:MAPFRE"
        varchar categoria "COMPANIA / RAMO / ESTADO / ANIO / TIPO_DOC"
        int nc_tag_id UK
    }
    DOCUMENTO_ETIQUETA {
        uuid documento_id PK, FK
        int etiqueta_id PK, FK
    }
    COMUNICACION {
        uuid id PK
        uuid cliente_id FK "NOT NULL"
        varchar canal "EMAIL / TELEFONO / TALK / CARTA"
        varchar sentido "ENTRANTE / SALIENTE"
        varchar asunto
        text resumen
        varchar nc_referencia
        timestamptz fecha "NOT NULL"
    }
    FICHERO_EIAC {
        uuid id PK
        varchar nombre_original "NOT NULL"
        char sha256 UK "64 caracteres - NOT NULL"
        varchar version_eiac "V06 / V07.1 - NOT NULL"
        varchar tipo_mensaje "POLIZA / RECIBO / SINIESTRO / LIQUIDACION / MIXTO"
        uuid compania_id FK "nullable"
        varchar estado "RECIBIDO / VALIDADO / PROCESADO / CON_AVISOS / RECHAZADO - NOT NULL"
        int registros_total
        int registros_ok
        timestamptz recibido_en "NOT NULL"
        timestamptz procesado_en
    }
    INCIDENCIA_INGESTA {
        bigint id PK
        uuid fichero_id FK "NOT NULL"
        varchar severidad "ERROR / AVISO - NOT NULL"
        varchar codigo "NOT NULL"
        text mensaje "NOT NULL"
        varchar xpath
    }
    AUDITORIA {
        bigint id PK
        varchar tabla "NOT NULL"
        text registro_id
        uuid cliente_id "sin FK - para RGPD"
        varchar accion "INSERT / UPDATE / DELETE - NOT NULL"
        varchar autor "NOT NULL"
        timestamptz fecha "NOT NULL"
        jsonb datos_antes
        jsonb datos_despues
    }
    OUTBOX {
        bigint id PK
        varchar agregado "CLIENTE / POLIZA / RECIBO / SINIESTRO - NOT NULL"
        uuid agregado_id "NOT NULL - referencia polimorfica sin FK"
        varchar evento "UPSERT / DELETE - NOT NULL"
        int intentos "NOT NULL default 0"
        timestamptz publicado_en
        text ultimo_error
    }
```

### **3.2. Descripción de entidades principales:**

**COMPANIA**: aseguradora emisora. `codigo_dgs` (clave de la Dirección General de Seguros) es la clave natural con la que se identifica la compañía en los ficheros EIAC. `etiqueta_nc` es el nombre de la etiqueta en Nextcloud (`compañia:MAPFRE`). Relación 1:N con `POLIZA` y `FICHERO_EIAC`.

**RAMO**: catálogo de ramos, cargado como semilla con las claves `claves_ramo` de EIAC (`2101`, `281`…) y la denominación del catálogo DGS. `datos_salud = true` marca los ramos con datos de categoría especial (salud, vida, accidentes), lo que restringe el acceso a sus documentos a grupos concretos. `etiqueta_nc` es su etiqueta en Nextcloud: la agrupación comercial para los ramos principales (`ramo:auto`, `ramo:salud`, `ramo:multirriesgo`) y la denominación del ramo para el resto (`ramo:vida`, `ramo:decesos`…).

**CLIENTE**: persona física o jurídica **unificada**. `documento` se guarda normalizado (mayúsculas, sin guiones, dígito de control validado) con restricción `UNIQUE`, y es el pivote de unificación entre compañías. `fusionado_en` (FK autorreferenciada) permite fusionar duplicados sin perder trazabilidad. `nc_carpeta_path` y `nc_contacto_uid` vinculan el cliente con su carpeta y su vCard en Nextcloud.

**CONTACTO_CLIENTE**: medios de contacto (N por cliente). Distintas compañías pueden enviar teléfonos o correos distintos, así que se conservan todos con su fichero de origen y se marca uno como principal por tipo: el que consta cuando el cliente actúa como tomador.

**POLIZA**: contrato con una compañía. Clave natural `UNIQUE (compania_id, numero_poliza, certificado)`: `certificado` (`IdAplicacion` de EIAC) distingue los certificados de una misma póliza colectiva y queda vacío en las individuales. `estado` y `fecha_vencimiento` alimentan el calendario de vencimientos y las etiquetas de estado.

**POLIZA_INTERVINIENTE**: tabla N:M entre `POLIZA` y `CLIENTE` con `rol`. PK compuesta (`poliza_id`, `cliente_id`, `rol`). Gracias a ella, un cliente que es asegurado (no tomador) en otra póliza también la ve en su ficha.

**MOVIMIENTO_POLIZA**: histórico inmutable de cada operación EIAC sobre una póliza (nueva producción, suplemento, anulación, cartera). `datos_origen` (JSONB) guarda el fragmento normalizado para auditoría. FK a `FICHERO_EIAC`.

**RECIBO**: recibos de prima. `UNIQUE (poliza_id, numero_recibo)`. `estado` (`PENDIENTE`, `COBRADO`, `DEVUELTO`, `ANULADO`) controla el calendario "Recibos pendientes" (`nc_evento_uid`). Incluye importes desglosados y comisión. `CHECK (prima_total >= 0 OR tipo = 'EXTORNO')`.

**SINIESTRO**: siniestro de una póliza. `UNIQUE (poliza_id, numero_siniestro)`. Lleva el estado de tramitación, las fechas y los importes de reserva y pago. 1:N con `NOTA_SINIESTRO`, que recoge las notas de tramitación (mensajes V07.1) o las añadidas por usuarios.

**DOCUMENTO**: índice de los ficheros de Nextcloud vinculados a cliente, póliza o siniestro (al menos uno no nulo: `CHECK (num_nonnulls(cliente_id, poliza_id, siniestro_id) >= 1)`). `nc_file_id` es el identificador estable del fichero en Nextcloud, que no cambia aunque se mueva. `generado` distingue las fichas automáticas, que se regeneran, de los documentos subidos por usuarios, que nunca se sobrescriben.

**ETIQUETA / DOCUMENTO_ETIQUETA**: espejo de las etiquetas colaborativas de Nextcloud (`nc_tag_id`) y su asignación N:M a documentos, organizadas por `categoria` para construir filtros.

**COMUNICACION**: registro de interacciones con el cliente. `nc_referencia` enlaza con un correo (app Mail) o una conversación de Talk.

**FICHERO_EIAC**: cada fichero recibido. `sha256 UNIQUE` garantiza la idempotencia (el mismo fichero no se procesa dos veces). Guarda la versión detectada, el tipo de mensaje y las estadísticas. 1:N con `INCIDENCIA_INGESTA`, que guarda los errores y avisos con su `xpath` para localizarlos en el XML.

**AUDITORIA**: registro de cada alta, cambio o baja en las tablas de clientes, contactos, comunicaciones, pólizas, intervinientes, recibos, siniestros, notas y documentos, con autor y fecha (RGPD). Lo rellena un trigger; en las actualizaciones solo guarda los campos que cambian y una reingesta sin cambios no deja rastro. Sin FK, para conservar el histórico; `cliente_id` permite exportar o suprimir el rastro de un cliente.

**OUTBOX**: cola transaccional de publicación hacia Nextcloud. El *worker* la consume con `SELECT … FOR UPDATE SKIP LOCKED` y reintenta con *backoff* exponencial (`intentos`, `ultimo_error`).

---

## 4. Especificación de la API

API administrativa del back-end. La interacción del usuario final se hace en Nextcloud.

```yaml
openapi: 3.0.3
info:
  title: CorreduCloud Admin API
  version: 1.0.0
servers:
  - url: https://api.correducloud.example/api/v1
security:
  - bearerAuth: []
paths:
  /eiac/files:
    post:
      summary: Subir un fichero EIAC para su procesamiento
      operationId: uploadEiacFile
      requestBody:
        required: true
        content:
          multipart/form-data:
            schema:
              type: object
              required: [file]
              properties:
                file: { type: string, format: binary }
      responses:
        '202':
          description: Fichero aceptado y encolado
          content:
            application/json:
              schema: { $ref: '#/components/schemas/EiacFile' }
        '409':
          description: Fichero ya procesado (mismo SHA-256)
          content:
            application/json:
              schema: { $ref: '#/components/schemas/Error' }
        '422':
          description: XML inválido o versión EIAC no soportada
          content:
            application/json:
              schema: { $ref: '#/components/schemas/Error' }
  /eiac/files/{id}:
    get:
      summary: Consultar estado e incidencias de un fichero
      operationId: getEiacFile
      parameters:
        - { name: id, in: path, required: true, schema: { type: string, format: uuid } }
      responses:
        '200':
          description: Estado del fichero
          content:
            application/json:
              schema:
                allOf:
                  - $ref: '#/components/schemas/EiacFile'
                  - type: object
                    properties:
                      incidencias:
                        type: array
                        items: { $ref: '#/components/schemas/Incidencia' }
        '404': { description: No encontrado }
  /clientes/{documento}:
    get:
      summary: Vista 360º de un cliente por NIF/NIE/CIF
      operationId: getCliente360
      parameters:
        - { name: documento, in: path, required: true, schema: { type: string, example: 12345678Z } }
      responses:
        '200':
          description: Cliente con pólizas, recibos pendientes y siniestros abiertos
          content:
            application/json:
              schema: { $ref: '#/components/schemas/Cliente360' }
        '404': { description: Cliente no encontrado }
components:
  securitySchemes:
    bearerAuth: { type: http, scheme: bearer }
  schemas:
    EiacFile:
      type: object
      properties:
        id: { type: string, format: uuid }
        nombreOriginal: { type: string }
        sha256: { type: string }
        versionEiac: { type: string, enum: [V06, V07.1] }
        tipoMensaje: { type: string, enum: [POLIZA, RECIBO, SINIESTRO, LIQUIDACION] }
        estado: { type: string, enum: [RECIBIDO, VALIDADO, PROCESADO, CON_AVISOS, RECHAZADO] }
        registrosTotal: { type: integer }
        registrosOk: { type: integer }
        recibidoEn: { type: string, format: date-time }
    Incidencia:
      type: object
      properties:
        severidad: { type: string, enum: [ERROR, AVISO] }
        codigo: { type: string }
        mensaje: { type: string }
        xpath: { type: string }
    Cliente360:
      type: object
      properties:
        id: { type: string, format: uuid }
        documento: { type: string }
        nombreCompleto: { type: string }
        carpetaNextcloud: { type: string, format: uri }
        polizas:
          type: array
          items:
            type: object
            properties:
              compania: { type: string }
              ramo: { type: string }
              numeroPoliza: { type: string }
              rol: { type: string }
              estado: { type: string }
              fechaVencimiento: { type: string, format: date }
        recibosPendientes: { type: integer }
        siniestrosAbiertos: { type: integer }
    Error:
      type: object
      properties:
        codigo: { type: string }
        mensaje: { type: string }
```

**Ejemplo:**

```http
GET /api/v1/clientes/12345678Z
Authorization: Bearer ***
```

```json
{
  "id": "7d3e…",
  "documento": "12345678Z",
  "nombreCompleto": "GARCÍA LÓPEZ, MARÍA",
  "carpetaNextcloud": "https://cloud.correducloud.example/apps/files/?dir=/Clientes/12345678Z%20-%20GARC%C3%8DA%20L%C3%93PEZ%2C%20MAR%C3%8DA",
  "polizas": [
    {"compania": "MAPFRE", "ramo": "Autos", "numeroPoliza": "0960123456", "rol": "TOMADOR", "estado": "VIGENTE", "fechaVencimiento": "2027-03-01"},
    {"compania": "ALLIANZ", "ramo": "Hogar", "numeroPoliza": "H77881", "rol": "TOMADOR", "estado": "VIGENTE", "fechaVencimiento": "2027-06-15"}
  ],
  "recibosPendientes": 1,
  "siniestrosAbiertos": 0
}
```

---

## 5. Historias de Usuario

**Historia de Usuario 1: Ingesta automática de ficheros EIAC**

> **Como** administrador de la correduría,
> **quiero** dejar los ficheros EIAC de las compañías en una carpeta de Nextcloud y que se procesen solos,
> **para** tener la información de pólizas, recibos y siniestros actualizada sin teclearla a mano.

*Criterios de aceptación (Gherkin):*
```gherkin
Escenario: Fichero EIAC válido
  Dado un fichero XML EIAC V06 válido de pólizas de MAPFRE
  Cuando lo dejo en "/_EIAC/Entrada"
  Entonces en menos de 5 minutos se mueve a "/_EIAC/Procesados/2026/12/"
  Y se genera el informe "/_EIAC/Informes/<fecha>_<fichero>.md" con estado PROCESADO y nº de registros

Escenario: Fichero repetido
  Dado un fichero ya procesado
  Cuando lo dejo otra vez en "/_EIAC/Entrada"
  Entonces no se modifica ningún dato
  Y el informe indica "Duplicado (mismo SHA-256)"

Escenario: Fichero inválido
  Dado un XML que no cumple el XSD de su versión
  Cuando lo dejo en "/_EIAC/Entrada"
  Entonces se mueve a "/_EIAC/Rechazados/"
  Y el informe lista cada error con su XPath
```
*Prioridad:* Must · *Estimación:* 8 SP · *Dependencias:* modelo de datos, XSD V06/V07.1 disponibles.

**Historia de Usuario 2: Vista unificada del cliente**

> **Como** técnico de cartera,
> **quiero** encontrar a un cliente por NIF o nombre y ver en una sola carpeta todas sus pólizas de cualquier compañía,
> **para** atenderle sin consultar cada portal de aseguradora.

*Criterios de aceptación:*
```gherkin
Escenario: Cliente con pólizas en dos compañías
  Dado que se han procesado ficheros de MAPFRE y ALLIANZ con el tomador NIF "12345678-z"
  Cuando busco "12345678Z" en la búsqueda de Nextcloud
  Entonces aparece una única carpeta "/Clientes/12345678Z - GARCÍA LÓPEZ, MARÍA"
  Y "00_Ficha_cliente.md" lista las 2 pólizas con compañía, ramo, estado y vencimiento
  Y aparece un único contacto en la libreta "Clientes"

Escenario: Cliente asegurado no tomador
  Dado una póliza donde el cliente figura como ASEGURADO
  Entonces la póliza aparece en su ficha con rol "Asegurado"
```
*Notas:* el NIF se normaliza (mayúsculas, sin guiones ni espacios) y se valida su dígito de control. Si dos registros tienen nombres muy distintos con el mismo NIF, se crea un aviso `NOMBRE_DISCREPANTE` y se conserva el nombre guardado en lugar de sobrescribirlo (`domain.NombreMuyDistinto`: se toleran tildes, orden, erratas y nombres incompletos). *Prioridad:* Must · *Estimación:* 5 SP.

**Historia de Usuario 3: Control de vencimientos y recibos pendientes**

> **Como** gerente de la correduría,
> **quiero** ver en el calendario de Nextcloud los vencimientos de pólizas y los recibos pendientes o devueltos, con avisos previos,
> **para** anticipar renovaciones y evitar anulaciones por impago.

*Criterios de aceptación:*
```gherkin
Escenario: Vencimiento de póliza
  Dado una póliza VIGENTE con fecha de vencimiento 01/03/2027
  Cuando se publica
  Entonces existe un evento de día completo en el calendario "Vencimientos" el 01/03/2027
  Y el evento incluye alarmas a 60, 30 y 15 días y el enlace a la ficha de la póliza

Escenario: Recibo cobrado
  Dado un recibo PENDIENTE con evento en "Recibos pendientes"
  Cuando llega un fichero EIAC que lo marca como COBRADO
  Entonces el evento se elimina
  Y la ficha del recibo pierde la etiqueta "estado:pendiente_cobro"

Escenario: Póliza anulada
  Cuando una póliza pasa a ANULADA
  Entonces su evento de vencimiento se elimina
```
*Prioridad:* Should · *Estimación:* 5 SP.

---

## 6. Tickets de Trabajo

**Ticket 1 (Back-end): `CC-12` Parser y mapper EIAC V06 de pólizas**

| Campo | Valor |
|---|---|
| Tipo | Feature · Back-end |
| Historia | HU1, HU2 |
| Estimación | 5 SP |
| Prioridad | Alta |

*Descripción:* implementar el adaptador `internal/adapters/eiac/v06` que lee en *streaming* un fichero XML EIAC V06 de pólizas y devuelve entidades de dominio (`domain.Poliza`, `domain.Cliente`, `domain.Interviniente`, `domain.MovimientoPoliza`) sin depender de la base de datos.

*Tareas:*
1. Definir en `internal/ports` la interfaz:
   ```go
   type EIACReader interface {
       Version() string
       Supports(header eiac.Header) bool
       Read(ctx context.Context, r io.Reader, emit func(eiac.Record) error) error
   }
   ```
2. Implementar la detección de versión y tipo de mensaje leyendo solo la cabecera (`eiac.DetectHeader`).
3. Crear structs Go con etiquetas `xml:"…"` para los nodos de póliza, tomador, asegurado y datos económicos, según el diccionario de datos V06.
4. Recorrer el fichero con `xml.Decoder.Token()`, decodificando cada póliza con `DecodeElement`, para no cargar el fichero entero en memoria.
5. Mapear a dominio: normalizar el NIF (`domain.NormalizeTaxID`), convertir fechas (`AAAAMMDD` → `time.Time`) e importes (`decimal`), y traducir códigos de ramo, estado y tipo de movimiento con las tablas del diccionario.
6. Acumular los errores por registro con su XPath (`eiac.RecordError`) sin abortar el fichero completo.
7. Envolver los errores con contexto (`fmt.Errorf("mapear póliza %s: %w", num, err)`).

*Criterios de aceptación:*
- Los tests *golden* con 3 ficheros sintéticos (autos, hogar, vida) pasan.
- Un fichero de 50 MB se procesa con menos de 100 MB de RSS.
- Un registro con NIF inválido genera un `RecordError` y el resto se procesa.
- Cobertura ≥ 85 % del paquete. `golangci-lint` sin avisos.

*Fuera de alcance:* recibos y siniestros (tickets CC-13 y CC-14), y V07.1 (CC-15).

---

**Ticket 2 (Front-end / Nextcloud): `CC-21` Publicación de la ficha de cliente y su carpeta en Nextcloud**

| Campo | Valor |
|---|---|
| Tipo | Feature · Front-end (capa de presentación Nextcloud) |
| Historia | HU2 |
| Estimación | 5 SP |
| Prioridad | Alta |

*Descripción:* dado que la interfaz es Nextcloud, el "front-end" consiste en generar y mantener lo que el usuario ve: la estructura de carpetas, la ficha `00_Ficha_cliente.md`, las etiquetas y el contacto.

*Tareas:*
1. Plantilla `templates/ficha_cliente.md.tmpl` con:
   - Cabecera: nombre y documento.
   - Contacto principal.
   - Tabla de pólizas (compañía, ramo, nº póliza, rol, estado, vencimiento, con enlace relativo a la carpeta de la póliza).
   - Recibos pendientes y siniestros abiertos.
   - Pie: "Generado automáticamente, no editar" y fecha.
2. Adaptador `gcs.DocumentStore` y refresco ([ADR 0001](docs/adr/0001-almacenamiento-gcs-externo.md)):
   - `PutFile(path, content)`: escribe el objeto en GCS con `ifGenerationMatch` para no pisar ediciones concurrentes; si el hash no cambia, no escribe.
   - `EnsureFolder(path)`: objeto marcador `…/` para las carpetas que deban existir vacías.
   - `Refresh(dirs)`: una petición al agente de refresco con los directorios tocados del lote, sin duplicados.
   - `SetTags(fileID, tags)`: OCS/WebDAV `systemtags-relations` **después** del refresco, creando la etiqueta si no existe.
3. Adaptador `nextcloud.ContactStore` (CardDAV): crear o actualizar la vCard con `UID = cliente.id`, `NOTE` y `URL` hacia la carpeta.
4. Saneamiento de nombres de carpeta: quitar `/ \ : * ? " < > |` y limitar a 120 caracteres.
5. Si cambia el nombre del cliente, renombrar la carpeta con `MOVE` **por WebDAV a través de Nextcloud**, nunca directamente en GCS (así se conserva el `fileid` con sus etiquetas y comparticiones).
6. Caso de uso `app.PublishCliente` invocado por el *worker* de outbox.

*Criterios de aceptación:*
- Tras ingerir los ficheros de prueba, la carpeta y la ficha existen y las etiquetas `compañia:*` y `ramo:*` aparecen en el panel de etiquetas.
- Al republicar sin cambios no se crea una nueva versión del fichero (se compara el hash antes del `PUT`).
- Los documentos subidos por usuarios en `Documentación/` no se modifican nunca.
- El test de integración con el contenedor `nextcloud:31`, un bucket de pruebas montado como almacenamiento externo y el agente de refresco pasa en CI (el emulador de GCS a usar se decide en la prueba de concepto del ADR 0001).

---

**Ticket 3 (Base de datos): `CC-05` Esquema inicial del repositorio unificado y migraciones**

| Campo | Valor |
|---|---|
| Tipo | Feature · Base de datos |
| Historia | HU1, HU2, HU3 |
| Estimación | 3 SP |
| Prioridad | Crítica (bloqueante) |

*Descripción:* crear las migraciones `golang-migrate` del modelo de la sección 3, con restricciones, índices y datos semilla.

*Tareas:*
1. `000001_init.up.sql`: tablas `compania`, `ramo`, `cliente`, `contacto_cliente`, `poliza`, `poliza_interviniente`, `movimiento_poliza`, `recibo`, `siniestro`, `nota_siniestro`, `documento`, `etiqueta`, `documento_etiqueta`, `comunicacion`, `fichero_eiac`, `incidencia_ingesta` y `outbox`, más su `.down.sql`.
2. Restricciones:
   - `UNIQUE (compania_id, numero_poliza)`, `UNIQUE (poliza_id, numero_recibo)`, `UNIQUE (poliza_id, numero_siniestro)`, `UNIQUE (sha256)`, `UNIQUE (documento)` en cliente.
   - `CHECK` de los enumerados (o tipos `ENUM` de PostgreSQL).
   - `CHECK (num_nonnulls(cliente_id, poliza_id, siniestro_id) >= 1)` en `documento`.
   - `ON DELETE RESTRICT` en todas las FK de negocio (no se borran datos en cascada).
3. Índices:
   - `poliza (fecha_vencimiento) WHERE estado = 'VIGENTE'`
   - `recibo (estado, fecha_vencimiento)`
   - `siniestro (estado)`
   - `outbox (publicado_en) WHERE publicado_en IS NULL`
   - `gin (to_tsvector('spanish', nombre || ' ' || coalesce(apellido1,'') || ' ' || coalesce(apellido2,'')))` en cliente
4. Trigger `set_actualizado_en` en las tablas mutables.
5. Semillas `db/seed`: ramos del diccionario EIAC, compañías iniciales y etiquetas base.
6. Consultas `sqlc` de *upsert* (`INSERT … ON CONFLICT … DO UPDATE … RETURNING`) y generación del código Go.

*Criterios de aceptación:*
- `make migrate-up && make migrate-down && make migrate-up` funciona sin errores sobre una BD vacía.
- El test de integración inserta la misma póliza dos veces y queda una sola fila; `actualizado_en` **no** cambia si los datos son idénticos (reingerir un fichero produce 0 cambios, sección 2.6) y avanza en cuanto cambia algún dato.
- `EXPLAIN` de la consulta de vencimientos a 60 días usa el índice parcial.

---

## 7. Pull Requests

> _[Completar durante el desarrollo con las PR reales. Plan previsto:]_

**Pull Request 1: `feat(db): esquema inicial del repositorio unificado` (CC-05)**
Migraciones, semillas, consultas `sqlc` y tests de integración con `testcontainers-go`.

**Pull Request 2: `feat(eiac): lector V06 de pólizas con validación XSD` (CC-12)**
Interfaz `EIACReader`, detección de versión, mapper V06, tests *golden* y *fuzzing*.

**Pull Request 3: `feat(nextcloud): publicación de ficha de cliente, etiquetas y contacto` (CC-21)**
Adaptadores WebDAV/OCS/CardDAV, plantillas, *worker* de outbox y test E2E con Nextcloud en contenedor.
