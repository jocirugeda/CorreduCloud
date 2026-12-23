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

**CorreduCloud**: repositorio unificado multicompañía para corredurías de seguros, alimentado con ficheros EIAC y publicado como un vault de Obsidian.

### **0.3. Descripción breve del proyecto:**

CorreduCloud da a una correduría de seguros una **visión única de cada cliente**, sea cual sea la aseguradora con la que tenga contratadas sus pólizas. Un back-end en Go recibe los ficheros **EIAC** (XML) que distribuye la plataforma **CIMA** (https://www.cimaseg.es/wp-content/uploads/2026/10/209_IAC_ESP_DOC_DOCS-ESTANDAR-EIAC-V07-1_V06.pdf). Los valida, los normaliza en un repositorio unificado (PostgreSQL) y **publica la información como un vault de [Obsidian](https://obsidian.md)**: una nota por cliente, póliza, recibo y siniestro, con propiedades y etiquetas, más paneles de vencimientos, recibos pendientes y siniestros abiertos. Obsidian es la interfaz de consulta diaria de la correduría.

Procesa las dos versiones de EIAC que conviven desde el 16/11/2026, **V06 y V07.1**, con pólizas, recibos y **siniestros** en ambas. De V07.1 procesa además los **mensajes de siniestro** (proceso 601), que se guardan como **notas de tramitación** del siniestro con sus adjuntos:

| Objeto EIAC | V06 | V07.1 | Dónde acaba |
|---|---|---|---|
| Pólizas (`<Poliza>`, incluidas las colectivas) | ✅ | ✅ | Ficha de póliza y de cada persona |
| Recibos (`<Recibo>`) | ✅ | ✅ | Nota del recibo |
| Siniestros (`<Siniestro>`: declaraciones, movimientos y pagos) | ✅ | ✅ | Nota del siniestro, con su estado, fechas, reservas y pagos |
| Mensajes de siniestro (`<Mensaje>`, proceso 601) | — | ✅ | **Notas de tramitación** dentro de la nota del siniestro, con sus adjuntos enlazados (en `_EIAC/Adjuntos/`) |
| Liquidaciones y cuenta de efectivo | ❌ | ❌ | Sin lector (V2): un fichero de solo liquidaciones queda RECHAZADO con `SIN_LECTOR`; dentro de un MIXTO solo se rechaza esa parte (`PARTE_RECHAZADO`) y el resto se procesa |

El vault es un **árbol de directorios con ficheros Markdown** que funciona como una wiki: de la ficha del cliente se pasa a sus pólizas, recibos y siniestros, y de vuelta por los enlaces entrantes (*backlinks*). Cada nota tiene un **nombre único** en todo el vault y los generadores enlazan con **`[[wikilinks]]` por nombre**, nunca con rutas absolutas ni URLs, de modo que los enlaces siguen funcionando aunque una carpeta se mueva. Los metadatos van en **propiedades YAML** y las etiquetas son anidadas (`compania/MAPFRE`, `estado/vigente`), lo que permite filtrar con la búsqueda, el panel de etiquetas y las vistas **Bases** de Obsidian. El back-end escribe el vault en un directorio (`VAULT_DIR`); cómo se distribuye a los equipos queda fuera del alcance actual ([ADR 0002](docs/adr/0002-vault-obsidian.md)).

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
3. **Publicar** esa información como un **vault de Obsidian**: ficheros Markdown planos, enlazados y con metadatos, que se consultan sin servidor y sin conexión.

**Para quién.**

| Perfil | Valor que obtiene |
|---|---|
| Gerente de correduría | Visión de la cartera completa por cliente, compañía y ramo. Control de vencimientos y comisiones. |
| Técnico/administrativo de cartera | Encuentra en segundos la póliza, el recibo o el documento de un cliente, sin entrar en portales de compañía. |
| Tramitador de siniestros | Ve todos los siniestros abiertos y su documentación en un único expediente. |
| Comercial | Ficha 360º del cliente para detectar oportunidades de venta cruzada. |

**Captura de ficheros desde CIMA.** Los ficheros EIAC no se piden a cada aseguradora. CIMA, la plataforma de TIREA, hace de *hub*: cada compañía deja en ella los ficheros del mediador y este los recoge con un único **Web Service de descarga**, por HTTPS con certificado digital o credenciales de entidad. CorreduCloud incorpora un **captador** que consulta ese servicio periódicamente (*polling*) y deja los ficheros en el buzón de entrada (`EIAC_INBOX`), del que los toma la ingesta. El ciclo tiene tres fases ([guía de integración con CIMA](xsd/integraci_n_y_polling_de_ficheros_en_cima.md)):

1. **Consulta de pendientes.** El captador pide la lista de ficheros en estado `PENDIENTE`/`DISPONIBLE`, filtrada por la clave DGSFP del mediador y, si se quiere, por compañía o tipo de movimiento (pólizas, recibos, siniestros, liquidaciones). CIMA devuelve un manifiesto con un `id_fichero` por fichero, la compañía de origen, la versión EIAC, la fecha de puesta a disposición y el tamaño.
2. **Descarga.** Por cada `id_fichero`, el captador descarga el contenido (`.zip`, Base64/MTOM en la respuesta o URL temporal firmada, según la versión del servicio). Si llega comprimido, lo descomprime (solo entradas que sean un fichero simple, con límites de tamaño y número). Cada fichero se escribe como temporal oculto (`.cima-<id_fichero>-<nombre>.tmp`), se hace `fsync`, se renombra dentro de `EIAC_INBOX` actualizando su fecha de modificación (`os.Chtimes`) y se hace `fsync` del directorio. El orden es primero los adjuntos y **el XML de cada mensaje el último**. La ingesta no puede leer un fichero a medio escribir porque solo ve el nombre definitivo tras el renombrado. La espera de 10 s del buzón cuenta desde ese momento gracias a `Chtimes`: sin él, el renombrado conservaría la fecha del temporal.
3. **Acuse.** Solo cuando **todos** los ficheros del `id_fichero` están renombrados y el directorio sincronizado (`fsync`) se confirma la recepción con su `id_fichero`. CIMA lo marca como `DESCARGADO` y no lo vuelve a ofrecer en el siguiente ciclo. Si un fichero falla después en la ingesta, CIMA ofrece un flujo de consulta y notificación de "ficheros no procesados".

```mermaid
sequenceDiagram
    autonumber
    participant CAP as Captador CIMA<br/>(correducloud capture)
    participant CIMA as WS de descarga CIMA<br/>(TIREA)
    participant FS as EIAC_INBOX<br/>(disco local)
    participant BUZ as Buzón + ingesta
    loop cada intervalo
        CAP->>CIMA: Consulta de pendientes (clave DGSFP, filtros)
        CIMA-->>CAP: Manifiesto: id_fichero, compañía, versión, fecha, tamaño
        loop por cada id_fichero
            CAP->>CIMA: Descarga(id_fichero)
            CIMA-->>CAP: Contenido EIAC (.zip / Base64)
            CAP->>CAP: Descomprime (sin rutas, con límites)
            CAP->>FS: Escribe .cima-ID-NOMBRE.tmp + fsync
            CAP->>FS: Renombra (adjuntos primero, XML el último) + Chtimes + fsync del directorio
            CAP->>CIMA: Acuse(id_fichero) → DESCARGADO
        end
    end
    BUZ->>FS: Sondea la raíz e ignora .tmp y ficheros recientes
```

CIMA ofrece tres familias de servicios. El MVP solo usa la primera:

| Familia de API / servicio | Modalidad | Propósito | En CorreduCloud |
|---|---|---|---|
| **WS de descarga de ficheros EIAC** | Asíncrono (*batch* / *polling*) | Intercambio masivo de movimientos de cartera: pólizas, suplementos, recibos, liquidaciones y siniestros | **Sí**: captador CIMA (V2, bloqueado por la adhesión a CIMA) |
| API de bidireccionalidad de recibos | Asíncrono / síncrono | Devolver a la compañía estados de cobro, devoluciones o liquidaciones de recibos | Fuera de alcance |
| API de Póliza Digital (CIMA Conectividad) | Síncrono (tiempo real) | Tarificación, emisión, consulta puntual de póliza o siniestro y firma electrónica | Fuera de alcance |

**Requisitos previos.** Los contratos técnicos (WSDL/XSD u OpenAPI, URLs de entorno, códigos de retorno y certificados) no son públicos. Para obtenerlos, la correduría:

1. Tramita la adhesión en [cimaseg.es](https://cimaseg.es/) en la modalidad **"Corredor con software propio"** (o la de su proveedor de software).
2. Recibe de TIREA las credenciales del repositorio documental de **`homologacioncima.tirea.es`**, de donde descarga los contratos del servicio de descarga, el manual de códigos de retorno y gestión de ficheros no procesados, y los certificados del entorno de preproducción (homologación).
3. Registra en el portal de CIMA sus claves de acceso de cada aseguradora, para que TIREA recoja y encole sus ficheros en el buzón del mediador.

Hasta disponer de esos contratos, el captador está diseñado pero no implementado (historias de usuario 4 a 7): los ficheros se dejan en `EIAC_INBOX` a mano o por SFTP, y el resto de la cadena funciona igual.

**Diferencial.** No se construye un ERP de correduría desde cero (como los productos comerciales tipo SoftQS). Se reutiliza Obsidian como interfaz de consulta, y se aporta el valor en la **capa de integración EIAC y unificación de datos**. Los datos quedan bajo control de la correduría en ficheros Markdown estándar, sin dependencia de un proveedor (soberanía del dato y RGPD).

### **1.2. Características y funcionalidades principales:**

Alcance acotado tras la revisión de la primera entrega: el **MVP es un único Docker Compose con el motor de procesamiento de ficheros EIAC y Nextcloud**. La columna *MVP* indica qué entra; el detalle, el estado y los pendientes están en [docs/ajuste_alcance_Pendientes.md](docs/ajuste_alcance_Pendientes.md).

| # | Funcionalidad | Descripción | MVP |
|---|---|---|---|
| F1 | **Ingesta de ficheros EIAC** | Recepción de ficheros XML EIAC (versiones **V06** y **V07.1**, que conviven desde el 16/11/2026) por **captura automática del WS de descarga de CIMA** (*polling* con acuse), por una carpeta de entrada local o buzón SFTP, o por subida por API. Todos los canales dejan el fichero en el mismo buzón (`EIAC_INBOX`). Validación contra los XSD oficiales, control de duplicados por hash e idempotencia. Pólizas, recibos y siniestros de V06 y V07.1, y mensajes de siniestro V07.1 (notas de tramitación). | ✅ Buzón local (volumen del compose). CIMA, SFTP y API: V2 |
| F2 | **Repositorio unificado** | Normalización a un modelo común: compañías, clientes, pólizas, intervinientes (tomador, asegurado, beneficiario), recibos y siniestros, con el estado de liquidación de cada recibo con la compañía. Histórico de movimientos (nueva producción, suplemento, anulación, cartera). | ✅ |
| F3 | **Deduplicación de clientes** | Identificación del cliente por documento (NIF/NIE/CIF normalizado), con fusión asistida cuando hay coincidencias dudosas (nombre + fecha de nacimiento + dirección). | Parcial: unificación por documento. Fusión asistida: V2 |
| F4 | **Publicación en un vault de Obsidian** | Árbol de carpetas por cliente (`Clientes/{NIF} - {Nombre}/Pólizas/{Compañía}-{Nº póliza} ({ramo})/…`) con una nota Markdown por entidad, generada y actualizada automáticamente, enlazada con wikilinks. | ✅ |
| F5 | **Propiedades y etiquetas** | Propiedades YAML en cada nota (compañía, ramo, estado, fechas, importes) y etiquetas anidadas de Obsidian por compañía, ramo, estado (vigente, anulada, pendiente de cobro, siniestro abierto), año y tipo de documento, para búsquedas y filtros. | ✅ |
| F6 | **Contactos unificados** | Un cliente por NIF/CIF/NIE con todos sus teléfonos, emails y domicilios. Son principales los que constan cuando es tomador. La ficha lista además las personas relacionadas: tomadores, asegurados, conductores y beneficiarios de sus pólizas. En Nextcloud, el canal `contactos` sincroniza por CardDAV una libreta con una tarjeta por persona, agrupadas por tomador ([ADR 0005](docs/adr/0005-agenda-carddav.md)). | ✅ Implementado; agenda CardDAV opcional |
| F7 | **Vencimientos y recibos** | Paneles Bases "Vencimientos" (próximos 60 días y todas por vencimiento) y "Recibos pendientes" (pendientes, devueltos y por compañía, para conciliar con la liquidación), ordenados por fecha. En Markdown puro y en la wiki IA, partidos por mes y por compañía ([ADR 0009](docs/adr/0009-notas-partidas.md)). Exportación `.ics` con alarmas como mejora futura. | ✅ Paneles. Exportación `.ics`/CalDAV: V2 |
| F8 | **Siniestros** | Expediente por siniestro con estado, fechas, notas de tramitación (V07.1 "Emisión de mensaje") y documentación vinculada. | ✅ |
| F9 | **Repositorio documental** | Los documentos ajenos a EIAC (condicionados, DNI, correos, partes) se guardan en las carpetas `Documentos/` y `Documentación/`, que el back-end nunca toca. La búsqueda se hace con la búsqueda de Obsidian (nombres, contenido, propiedades y etiquetas). | ✅ |
| F10 | **Comunicaciones** | Registro de comunicaciones por cliente (correo, teléfono, chat, carta) listadas en su ficha, con referencia al original. | V2 |
| F11 | **Panel de ingesta** | Estado de cada fichero procesado (OK, con avisos, rechazado), errores de validación y reintentos. | ✅ Informes de ingesta |
| F12 | **Auditoría** | Trazabilidad de qué fichero EIAC originó cada dato, con fecha y versión. | ✅ |

**Fuera de alcance del MVP:** las **liquidaciones** como entidad propia (solo se guarda si cada recibo está liquidado o retenido en la compañía; un fichero EIAC de solo liquidaciones se rechaza con `SIN_LECTOR`; dentro de un fichero `MIXTO` solo se rechaza esa parte), emisión de pólizas hacia la compañía (flujo bidireccional EIAC), las APIs de CIMA de **bidireccionalidad de recibos** y de **Póliza Digital** (CIMA Conectividad), contabilidad, liquidación de comisiones a colaboradores y tarificación multicompañía.

### **1.3. Diseño y experiencia de usuario:**

El usuario trabaja en **Obsidian** (escritorio o móvil), una aplicación de notas sobre ficheros Markdown: no hay servidor ni inicio de sesión, y funciona sin conexión.

**Recorrido principal:**

1. **Inicio**: la nota `Inicio.md` enlaza los paneles "Vencimientos", "Nueva producción", "Recibos pendientes", "Siniestros abiertos", "Clientes" y "Compañías" (vistas Bases; cada compañía enlaza a su nota de `Compañías/`, con sus pólizas desglosadas por ramo) y los últimos informes de ingesta.
2. **Búsqueda de cliente**: con el selector rápido (`Ctrl/Cmd+O`) se escribe el NIF o el nombre y se abre la ficha del cliente.
3. **Carpeta del cliente**:
   ```
   Clientes/12345678Z - GARCÍA LÓPEZ, MARÍA/
   ├── 12345678Z - GARCÍA LÓPEZ, MARÍA.md     ← ficha 360º (pólizas, recibos, siniestros)
   ├── Pólizas/
   │   ├── MAPFRE-0960123456 (auto)/
   │   │   ├── MAPFRE-0960123456 (auto).md
   │   │   ├── Recibos/2026-01 MAPFRE-0960123456 R00123.md
   │   │   └── Documentos/Condicionado.pdf
   │   └── ALLIANZ-H77881 (Hogar)/…
   ├── Siniestros/
   │   └── 2026-0042 MAPFRE-0960123456/2026-0042 MAPFRE-0960123456.md
   └── Documentación/                          ← DNI, correos, otros
   ```
4. **Filtrado por etiquetas y propiedades**: en el panel de etiquetas o en la búsqueda, por ejemplo `tag:#estado/pendiente_cobro tag:#compania/MAPFRE`.
5. **Vencimientos**: el panel "Vencimientos" lista las pólizas vigentes que vencen en 60 días, con enlace a su nota.
6. **Ingesta** (rol administrador): los ficheros se dejan en la carpeta de entrada del servidor (`EIAC_INBOX`) o se suben por la API; el informe de cada uno aparece en `_EIAC/Informes/` dentro del vault.

El diseño detallado del vault está en [docs/obsidian-vault.md](docs/obsidian-vault.md).

> _[Completar con capturas o vídeo cuando exista el MVP.]_

### **1.4. Instrucciones de instalación:**

**Requisitos:** Docker ≥ 24 y Docker Compose ≥ 2.20, `make`, los XSD oficiales EIAC en `./xsd/{v06,v07_1}` y, para desarrollo, Go ≥ 1.26. [Obsidian](https://obsidian.md) 1.15 si se quiere abrir el vault.

**MVP en contenedores** (motor EIAC + Nextcloud, guía completa en [docs/despliegue.md](docs/despliegue.md)):

```bash
# 1. Clonar
git clone <url-repositorio> correducloud && cd correducloud

# 2. XSD oficiales (no se redistribuyen): comprueba qué falta e instálalos
make fetch-xsd                               # ver docs/ci.md#xsd-oficiales-make-fetch-xsd

# 3. Variables de entorno: un único fichero para el motor y Nextcloud
cp deploy/.env.example deploy/.env           # cambia TODAS las contraseñas

# 4. Arrancar: PostgreSQL, migraciones, semillas, vault, ingesta, publicador y Nextcloud
make stack-up

# 5. Cartera de ejemplo al buzón: aparece en Nextcloud (http://localhost:8080, carpeta markEiac)
make stack-demo
make stack-logs
```

**Desarrollo:**

```bash
cp .env.example .env
make db-up migrate-up seed   # PostgreSQL local con esquema y semillas
make test                    # go test ./... -race (integración con testcontainers-go si no hay TEST_DB_DSN)
make lint                    # golangci-lint v2.15.0 con .golangci.yml
go run ./cmd/correducloud ingest        # procesa los ficheros de EIAC_INBOX
go run ./cmd/correducloud worker -una-vez   # publica la outbox en VAULT_DIR
```

La API (`serve`, `http://localhost:8081/api/v1`) es V2: aún no tiene código.

> Los XSD y ejemplos oficiales EIAC se descargan de la Biblioteca EIAC de CIMA y **no se redistribuyen** en el repositorio. `make fetch-xsd` comprueba cuáles faltan en `./xsd/{v06,v07_1}` y los instala desde una URL o un fichero, comprobando su SHA-256.

---

## 2. Arquitectura del Sistema

### **2.1. Diagrama de arquitectura:**

```mermaid
flowchart LR
    subgraph EXT["Fuentes externas"]
        CIA[("Aseguradoras")]
        CIMA["Plataforma CIMA (TIREA)<br/>WS de descarga EIAC"]
        CIA -->|"XML EIAC"| CIMA
    end

    subgraph SRV["Servidor · Back-end de integración (Go)"]
        direction TB
        CAP["Captador CIMA<br/>polling · descarga · acuse<br/>(planificado)"]
        INB[("EIAC_INBOX<br/>buzón de entrada")]
        ING["Buzón / Ingestor<br/>sondeo de EIAC_INBOX"]
        VAL["Validador XSD<br/>V06 · V07.1"]
        PAR["Parser + Mapper<br/>EIAC → dominio"]
        UNI["Servicio de unificación<br/>deduplicación de clientes"]
        DB[("PostgreSQL<br/>repositorio unificado")]
        Q[("Cola de trabajos<br/>tabla outbox")]
        PUB["Publicador<br/>notas Markdown · propiedades · Bases"]
        API["API REST admin<br/>/api/v1"]
        VLT[("Vault de Obsidian<br/>VAULT_DIR")]
        CAP -->|".tmp + fsync + renombrado"| INB
        INB --> ING
        ING --> VAL
        VAL --> PAR
        PAR --> UNI
        UNI --> DB
        DB --> Q
        Q --> PUB
        PUB -->|"escritura atómica"| VLT
        API --> DB
    end

    OBS["Obsidian<br/>puestos de la correduría"]
    ADM["Administrador"]

    CIMA -->|"1 pendientes · 2 descarga<br/>HTTPS + certificado"| CAP
    CAP -->|"3 acuse DESCARGADO"| CIMA
    CIMA -.->|"alternativa: buzón SFTP / copia manual"| INB
    ADM -->|"subida por API"| API
    API -.->|"deja el fichero (planificado, 3.9)"| INB
    VLT -.->|"distribución fuera de alcance"| OBS
    ADM -->|"HTTPS + token"| API
```

**Flujo completo de un fichero EIAC.** Del *polling* a CIMA a la nota en el vault, con los módulos de código que intervienen:

```mermaid
sequenceDiagram
    autonumber
    participant CIMA as CIMA (WS de descarga)
    participant CAP as app.Captador<br/>(planificado)
    participant INB as EIAC_INBOX
    participant BUZ as app.Buzon<br/>(buzon.go)
    participant ING as app.Ingesta.IngestFile<br/>(ingesta.go)
    participant DB as PostgreSQL<br/>(adapters/postgres)
    participant PUB as app.Publicador<br/>(publicador.go)
    participant VLT as Vault de Obsidian

    CAP->>CIMA: Consulta de pendientes
    CIMA-->>CAP: Manifiesto (id_fichero…)
    CAP->>CIMA: Descarga(id_fichero)
    CAP->>INB: descomprime → .tmp → fsync → renombrado (XML el último) → fsync dir
    CAP->>CIMA: Acuse(id_fichero)
    BUZ->>INB: ReadDir cada intervalo (ingest -vigilar)
    BUZ->>ING: fichero listo (≥ 10 s, no .tmp)
    ING->>ING: SHA-256 y cabecera (eiac.DetectHeader)
    ING->>DB: fichero_eiac (¿duplicado por SHA-256?)
    ING->>ING: Validación XSD (adapters/xsd) y lector por versión (eiac/v06, eiac/v071)
    ING->>DB: Una transacción: clientes, pólizas, recibos, siniestros, mensajes + outbox
    BUZ->>INB: mueve a procesados/AAAA-MM/ o rechazados/
    PUB->>DB: ReservarOutbox (worker)
    PUB->>VLT: Notas de cliente, póliza, recibo, siniestro e informe _EIAC/Informes/
```

**Patrón.** El back-end sigue una **arquitectura hexagonal** (puertos y adaptadores) con un *pipeline* de ingesta por etapas y el **patrón outbox** para publicar en el vault:

- El **dominio** (cliente, póliza, recibo, siniestro) no depende de EIAC ni de Obsidian.
- **Adaptadores de entrada:** lectores EIAC por versión (V06, V07.1) y API REST.
- **Adaptadores de salida:** PostgreSQL y el vault de Obsidian (sistema de ficheros).
- Cada cambio en el repositorio genera un evento en la tabla `outbox` dentro de la misma transacción. Un *worker* lo publica con reintentos, de modo que un fallo de escritura no hace perder datos.
- **Vault de Obsidian ([ADR 0002](docs/adr/0002-vault-obsidian.md)):** el publicador escribe una nota Markdown por entidad, con propiedades YAML, etiquetas y wikilinks, más los paneles Bases. La escritura es atómica (fichero temporal + renombrado) y Obsidian detecta los cambios solo. La distribución del vault a los puestos queda fuera del alcance actual.

**Justificación y beneficios.**

| Decisión | Beneficio | Coste/limitación |
|---|---|---|
| Obsidian como front-end | Sin desarrollo de UI. Enlaces, *backlinks*, búsqueda, etiquetas, grafo y vistas Bases sobre ficheros Markdown; escritorio y móvil, sin conexión. | Sin control de acceso por carpeta, sin contactos ni calendario con alarmas; la "ficha" es una nota, no un formulario editable. La distribución del vault está por resolver. |
| Un solo servidor | Sin integraciones por protocolo (WebDAV, CardDAV, CalDAV): el publicador solo escribe ficheros. | La copia del vault en cada puesto exige cifrado de disco y control de la distribución. |
| PostgreSQL como fuente de verdad | Consultas, deduplicación e históricos que un vault no ofrece. Permite regenerar el vault entero desde la BD. | Duplicación controlada de datos (BD + ficheros generados). |
| Go | Binario único, buen rendimiento con XML y concurrencia, despliegue simple en contenedor. | — |
| Outbox + worker | Consistencia eventual robusta e idempotente. | Retardo de segundos entre ingesta y visualización. |
| Wikilinks con nombres de nota únicos | Los enlaces no dependen de la ruta: sobreviven a renombrados de carpeta y alimentan *backlinks*, grafo y Bases. | Nombres de fichero más largos; renombrar una nota obliga a regenerar las que la enlazan. |
| Adaptador por versión EIAC | V06 y V07.1 conviven sin tocar el dominio. | Mantener dos *mappers*. |

### **2.2. Descripción de componentes principales:**

| Componente | Tecnología | Responsabilidad |
|---|---|---|
| **Obsidian** | Obsidian 1.15 en los puestos, con los plugins principales Bases, Propiedades, Etiquetas, Enlaces entrantes y Grafo | Interfaz de consulta: abre el vault generado, navega por enlaces, busca y filtra por propiedades y etiquetas, y muestra los paneles. |
| **Captador CIMA** *(planificado, HU 4–7)* | Go, cliente HTTPS del WS de descarga de CIMA (SOAP o REST según el contrato de homologación) con certificado digital; `archive/zip` con límites | Ciclo de *polling*: consulta de pendientes, descarga por `id_fichero`, escritura en `EIAC_INBOX` (temporal oculto propio + `fsync` + renombrado con `Chtimes` + `fsync` del directorio, adjuntos antes que su XML) y acuse `DESCARGADO` del lote completo. Un único captador por buzón (bloqueo de fichero). Puerto `ports.CIMAClient` (`ListarPendientes`, `Descargar`, `Acusar`), caso de uso `app.Captador`, adaptador `internal/adapters/cima` y subcomando `correducloud capture`. Registra cada descarga (`id_fichero`, compañía, fecha de puesta a disposición) y el SHA-256 de **cada fichero extraído** (un `id_fichero` puede traer varios XML y adjuntos) para trazarlos con `fichero_eiac`. |
| **Buzón / Ingestor** | Go, sondeo del directorio (`app.Buzon`: `os.ReadDir` cada intervalo con `ingest -vigilar`); caso de uso `app.Ingesta.IngestFile` | Recorre la raíz de `EIAC_INBOX`, a la que llegan los ficheros por cualquier canal (captador, SFTP, copia manual o API). Ignora los ficheros ocultos, `.tmp`, `.part` y `~` y los modificados en los últimos 10 s. Calcula el SHA-256 (un duplicado no toca datos y se archiva en `rechazados/`), registra `fichero_eiac`, valida, lee y guarda, y mueve el fichero a `procesados/AAAA-MM/` o `rechazados/`. Los adjuntos V07.1 esperan en el buzón a su XML. Los ficheros EIAC no entran en el vault. Ver [docs/ingesta.md](docs/ingesta.md). |
| **Validador XSD** | `libxml2` vía `xmllint` en contenedor (o `lestrrat-go/libxml2`) | Valida contra los XSD oficiales de la versión detectada (atributo de versión / *namespace*). |
| **Parser / Mapper EIAC** | Go `encoding/xml` en *streaming* (`xml.Decoder.Token`) | Convierte los mensajes EIAC (pólizas, recibos, siniestros y mensajes de siniestro) en entidades de dominio; las liquidaciones están fuera de alcance. Un lector por versión implementa la interfaz `ports.EIACReader`. |
| **Servicio de unificación** | Go, reglas en código | Normaliza documentos (NIF/NIE/CIF con dígito de control), hace *upsert* idempotente por claves naturales (compañía + nº póliza, compañía + nº recibo…) y propone fusiones de clientes dudosos. |
| **Repositorio** | PostgreSQL 16, `pgx`, migraciones `golang-migrate`, consultas `sqlc` | Fuente de verdad, histórico de movimientos, outbox y auditoría. |
| **Publicador** | Go, plantillas `text/template` (`internal/render`), `os` (escritura atómica); worker de outbox ([docs/publicador.md](docs/publicador.md)) | Genera las notas Markdown con propiedades y etiquetas y las escribe en el vault; no reescribe lo que no cambia (SHA-256), conserva las ediciones de usuario y renombra carpetas; genera los paneles Bases y los informes de ingesta. Las notas que crecerían sin límite se parten: recibos por ejercicio, un fichero por movimiento y por mensaje de siniestro, compañía por ramo ([ADR 0009](docs/adr/0009-notas-partidas.md)). |
| **Réplica en Nextcloud** *(segundo canal, [ADR 0003](docs/adr/0003-publicacion-nextcloud.md))* | Go `net/http`, WebDAV de Nextcloud (`PROPFIND`/`MKCOL`/`PUT`/`DELETE`, `OC-Checksum`); Nextcloud 34 en Docker con la app Markdown Wiki ([deploy/nextcloud/](deploy/nextcloud/README.md)) | Replica el vault en la carpeta `eiac` de un usuario de servicio, subiendo solo lo que cambió y borrando lo que sobra. Replica también su versión en Markdown puro (sin propiedades, etiquetas ni wikilinks, con enlaces relativos y los paneles como tablas; [ADR 0004](docs/adr/0004-version-markdown-puro.md), estructura en [docs/markdown-puro.md](docs/markdown-puro.md)) en `markEiac`. Ambas carpetas se comparten en solo lectura con el grupo de lectores, que las consultan en el navegador con Markdown Wiki (raíz `markEiac`). Con `DB_DSN` y `NEXTCLOUD_CONTACTOS_LIBRETA`, sincroniza además por **CardDAV** la agenda de contactos: una vCard por persona, agrupadas por tomador ([ADR 0005](docs/adr/0005-agenda-carddav.md)). `correducloud publish-nextcloud`, `export-markdown` o el worker con `NEXTCLOUD_URL`/`MARKDOWN_DIR`. Guía de operación: [docs/nextcloud.md](docs/nextcloud.md). |
| **Wiki para la IA local** *(canal `ia_local`, [ADR 0006](docs/adr/0006-wiki-ia-local.md))* | Go, Markdown con cabecera YAML | Genera desde la BD, en una carpeta local (`IA_LOCAL_DIR`), una wiki de toda la cartera para que una IA que se ejecuta en la correduría responda preguntas: `AGENTS.md` con el contenido, cómo responder y las reglas de protección de datos; resúmenes ya calculados (cartera, años, vencimientos, recibos pendientes, siniestros), partidos por mes, año o compañía ([ADR 0009](docs/adr/0009-notas-partidas.md)), y una ficha por compañía, ramo, cliente y póliza. Los datos personales van minimizados (`IA_LOCAL_PRIVACIDAD=minimizada`: documentos y contactos enmascarados; `seudonimizada`: personas físicas solo por código) y sin datos de salud. `correducloud export-ia` o el worker con `IA_LOCAL_DIR`. Con `ia_local` en `NEXTCLOUD_CANALES` se replica además en la carpeta `ia-local` de Nextcloud, compartida solo con el grupo `correduria-ia`, para sincronizarla con el cliente de escritorio en el equipo de la IA ([ADR 0008](docs/adr/0008-ia-local-en-nextcloud.md)). Guía: [docs/ia-local.md](docs/ia-local.md). |
| **API REST** | Go `net/http` (`chi`), OpenAPI 3 | Consultas de estado de ingesta, subida manual de ficheros, reprocesado y búsqueda de clientes. Uso administrativo e integraciones futuras. |
| **Observabilidad** | `log/slog` (JSON), Prometheus `/metrics`, Grafana opcional | Métricas de ficheros procesados, errores y latencia de publicación. |

### **2.3. Descripción de alto nivel del proyecto y estructura de ficheros**

Estructura basada en el *Standard Go Project Layout* con capas hexagonales:

```
correducloud/
├── cmd/
│   └── correducloud/          # main: subcomandos ingest | worker | publish-nextcloud | export-markdown | export-ia | bootstrap-vault | serve | reprocess (| capture, planificado)
├── internal/
│   ├── domain/                # Entidades y reglas de negocio puras (Cliente, Poliza, Recibo, Siniestro)
│   ├── app/                   # Casos de uso: Buzon (sondeo de EIAC_INBOX), Ingesta.IngestFile, Publicador, Replicador,
│   │                          #   ExportadorMarkdown
│   │                          #   (+ Captador CIMA, planificado)
│   ├── ports/                 # Interfaces: Repository, EIACReader, XSDValidator, PublicacionRepo, VaultNotas, DestinoReplica
│   │                          #   (+ CIMAClient, planificado)
│   ├── adapters/
│   │   ├── eiac/
│   │   │   ├── v06/           # Mapper EIAC V06 → dominio
│   │   │   └── v071/          # Mapper EIAC V07.1 → dominio
│   │   ├── cima/              # Cliente del WS de descarga de CIMA (planificado)
│   │   ├── postgres/          # Implementación Repository (sqlc + pgx)
│   │   ├── xsd/               # Validador XSD (xmllint)
│   │   ├── vault/             # Escritura del vault de Obsidian (notas, propiedades, Bases)
│   │   ├── nextcloud/         # Clientes WebDAV (réplica del vault) y CardDAV (agenda de contactos) de Nextcloud
│   │   └── httpapi/           # Handlers REST + middleware auth
│   ├── render/                # Nombres, etiquetas y plantillas de notas (plantillas/) y paneles Bases (estaticos/)
│   └── platform/              # config, logging, métricas
├── db/
│   ├── migrations/            # golang-migrate (*.up.sql / *.down.sql)
│   ├── queries/               # SQL para sqlc
│   └── seed/                  # compañías, ramos, etiquetas
├── api/openapi.yaml           # Contrato de la API administrativa (V2)
├── testdata/eiac/             # Ficheros EIAC sintéticos (anonimizados)
├── deploy/                    # docker-compose.yml (MVP: motor + Nextcloud), docker-compose.dev.yml, .env.example
│   └── nextcloud/             # Nextcloud + Markdown Wiki (segundo canal, ADR 0003)
├── scripts/                   # generador de la cartera de ejemplo, fetch_xsd.py
├── .github/workflows/         # CI (ci.yml) y fuzzing nocturno (fuzz.yml)
├── Dockerfile                 # imagen del motor (debian:bookworm-slim + xmllint, sin root)
├── .golangci.yml              # linters fijados
├── docs/                      # ADRs y diagramas
├── Makefile
├── README.md
├── AGENTS.md                  # reglas de proceso para los agentes (rama, commit, PR, revisión)
├── CLAUDE.md                  # reglas de arquitectura y convenciones (importa AGENTS.md)
└── prompts.md
```

`internal/domain` no importa ningún otro paquete del proyecto. Los adaptadores dependen de `ports`, nunca al revés.

### **2.4. Infraestructura y despliegue**

```mermaid
flowchart TB
    subgraph NET["Internet"]
        ADMIN["Administrador"]
        CIMA["Plataforma CIMA"]
    end

    subgraph VPS["VPS · Back-end - 2 vCPU · 4 GB"]
        CADDY["Caddy<br/>TLS"]
        BE["correducloud<br/>serve + worker"]
        PG[("PostgreSQL 16")]
        CAPT["correducloud capture<br/>captador CIMA (planificado)"]
        INBOX[("Volumen EIAC_INBOX<br/>/data/inbox")]
        SFTP["Buzón SFTP<br/>alternativa"]
        VAULT[("Volumen del vault<br/>/data/vault")]
        CADDY --> BE
        BE --> PG
        BE -->|"escribe notas"| VAULT
        CAPT -->|".tmp + renombrado"| INBOX
        SFTP --> INBOX
        INBOX -->|"ingest -vigilar"| BE
    end

    PUESTOS["Puestos con Obsidian"]
    NC["Nextcloud + Markdown Wiki<br/>eiac (vault) · markEiac (Markdown puro)<br/>ia-local (wiki IA, grupo correduria-ia)<br/>libreta CardDAV de clientes<br/>solo lectura"]
    NAV["Lectores (navegador)"]
    BCK[("Backup externo S3<br/>restic cifrado")]

    ADMIN -->|"HTTPS 443 + lista blanca IP"| CADDY
    CAPT -->|"HTTPS saliente + certificado<br/>pendientes · descarga · acuse"| CIMA
    CIMA -.->|"ficheros EIAC (alternativa)"| SFTP
    VAULT -.->|"distribución fuera de alcance"| PUESTOS
    BE -->|"réplica WebDAV (ADR 0003/0004)<br/>agenda CardDAV (ADR 0005)"| NC
    NAV -->|"HTTPS"| NC
    PG -->|"pg_dump + restic"| BCK
    VAULT -->|"restic diario"| BCK
```

- **MVP (implementado):** un único Docker Compose, [`deploy/docker-compose.yml`](deploy/docker-compose.yml), con el motor (`corredu-db`, `corredu-migrate`, `corredu-seed`, `corredu-vault`, `corredu-ingest` y `corredu-worker`) que incluye el compose de Nextcloud. El buzón es un volumen del compose. Guía en [docs/despliegue.md](docs/despliegue.md), decisión en [ADR 0007](docs/adr/0007-contenedores-y-ci.md); tareas pendientes (D4 a D6) en [docs/ajuste_alcance_Pendientes.md](docs/ajuste_alcance_Pendientes.md). Lo que sigue describe el despliegue completo previsto para producción (V2), con otros nombres de servicio.
- **VPS:** back-end en Docker Compose (`backend`, `postgres`, `caddy`; el captador CIMA se añadirá como servicio `capture` que comparte con `backend` el volumen `EIAC_INBOX`), con el vault en un volumen propio (`VAULT_DIR`), que incluye también los datos de salud.
- **Nextcloud (segundo canal, opcional):** Docker Compose propio en [`deploy/nextcloud/`](deploy/nextcloud/README.md) (Nextcloud 34, PostgreSQL, Redis, cron) que instala y configura Markdown Wiki con la carpeta `markEiac` como raíz. El back-end replica en Nextcloud el vault (`eiac`) y su versión Markdown puro (`markEiac`) por WebDAV, y sincroniza la agenda de contactos por CardDAV (ADR [0003](docs/adr/0003-publicacion-nextcloud.md), [0004](docs/adr/0004-version-markdown-puro.md) y [0005](docs/adr/0005-agenda-carddav.md); guía en [docs/nextcloud.md](docs/nextcloud.md)).
- **Puestos:** Obsidian ≥ 1.9 abre una copia del vault. El mecanismo de distribución (Git, Syncthing, Obsidian Sync, carpeta de red…) queda fuera del alcance actual ([ADR 0002](docs/adr/0002-vault-obsidian.md)).
- **CI/CD (GitHub Actions):**
  1. En cada PR (**implementado**, [`.github/workflows/ci.yml`](.github/workflows/ci.yml), [docs/ci.md](docs/ci.md)): `gofmt`, `go vet`, `golangci-lint`, `go test -race ./...` con PostgreSQL, migraciones arriba y abajo, `sqlc compile`, `govulncheck`, `gitleaks`, construcción de la imagen y validación del compose. Cada noche, *fuzzing* de `FuzzEIACDecoder` ([`fuzz.yml`](.github/workflows/fuzz.yml)).
  2. En *merge* a `main` (V2): construcción de la imagen multi-arch del motor (`debian:bookworm-slim` con `xmllint` y usuario sin privilegios: *distroless* no trae `xmllint`, que usa el validador XSD) y publicación en GHCR con etiqueta `sha` + `semver`.
  3. Despliegue (V2): *job* manual (`workflow_dispatch`) que entra por SSH en el VPS y hace `docker compose pull && docker compose up -d`. Las migraciones se ejecutan al arrancar con *advisory lock*.
- **Backups:** `restic` diario de PostgreSQL (`pg_dump`) y del vault a almacenamiento S3 externo, con retención 7 d / 4 s / 12 m. Las notas generadas se pueden regenerar desde la BD, pero `Documentos/` y `Documentación/` (ficheros de usuarios) no. Restauración probada trimestralmente.

### **2.5. Seguridad**

Se tratan **datos personales y, en salud y vida, datos de categoría especial** (RGPD art. 9). Prácticas:

- **Transporte:** TLS 1.2+ en todos los extremos (Caddy) y HSTS.
- **Vault:** un vault no tiene permisos por carpeta: quien lo abre lo ve entero. Los datos de salud van en el mismo vault, marcados con la propiedad `datos_salud` ([obsidian-vault.md](docs/obsidian-vault.md) 6.2). El control de acceso depende del mecanismo de distribución, que queda fuera de alcance.
- **Puestos:** cada equipo con una copia del vault guarda datos personales en local. Su cifrado queda fuera del alcance del proyecto ([obsidian-vault.md](docs/obsidian-vault.md) 6.3).
- **Back-end → vault:** el proceso escribe solo bajo `VAULT_DIR`, con un usuario del sistema sin otros permisos.
- **Réplica en Nextcloud:** el back-end entra con un usuario de servicio sin privilegios de administración y una contraseña de aplicación, y solo escribe en sus carpetas (`eiac`, `markEiac`, `ia-local`) y en su libreta de contactos. La carpeta `ia-local` (wiki para la IA, datos minimizados) solo se comparte con el grupo `correduria-ia`. Todo se comparte en solo lectura con el grupo de lectores autorizados: las carpetas contienen datos de salud y la libreta contiene datos personales. La agenda solo se publica si se activa expresamente (`NEXTCLOUD_CONTACTOS_LIBRETA`). La contraseña no aparece en logs ni errores.
- **Wiki para la IA local:** se genera solo en una carpeta local con permisos `0600`, para una IA que se ejecuta en la correduría. Lleva los datos personales minimizados (RGPD art. 5.1.c): DNI/NIE, teléfonos y emails enmascarados, domicilio reducido a población y provincia, sin IBAN, adjuntos ni descripciones de siniestros, sin descripción del riesgo, y sin producto ni datos de siniestros por póliza en los ramos de salud. Con `IA_LOCAL_PRIVACIDAD=seudonimizada`, las personas físicas solo aparecen por código. Su `AGENTS.md` prohíbe a la IA reidentificar a nadie o especular sobre su salud ([ADR 0006](docs/adr/0006-wiki-ia-local.md)).
- **API admin:** tokens Bearer con *scopes* (`ingest:write`, `clients:read`), almacenados con hash (argon2id), lista blanca de IPs y *rate limiting*.
- **Secretos:** solo por variables de entorno o *Docker secrets*, nunca en el repositorio. `gitleaks` se ejecuta en CI.
- **Cifrado en reposo:** volúmenes cifrados (LUKS) y backups cifrados con restic.
- **Entrada no confiable:** el XML EIAC se procesa con `encoding/xml` (no resuelve entidades externas, lo que evita XXE), con tamaño máximo de fichero y validación XSD previa. Los nombres de carpeta y de nota se sanean para impedir *path traversal* (`../`) y caracteres que rompan los wikilinks, y toda ruta se comprueba dentro del vault antes de escribir.
- **Conexión con CIMA (captador):** solo tráfico saliente HTTPS hacia los *hosts* de CIMA del entorno configurado (homologación o producción). El certificado digital y las credenciales de entidad se montan como *Docker secrets*, nunca van en el log ni en la URL, y su caducidad se vigila (alerta antes de que venza). La URL temporal firmada de descarga es un secreto de portador: se enmascara en logs y errores igual que las credenciales. Un 401/403 no se reintenta en bucle (riesgo de bloqueo de la cuenta) y la falta de credenciales impide arrancar el captador. Los `.zip` se descomprimen con defensas. Un lote con alguna entrada inválida se rechaza entero, **sin acuse**, y genera una alerta. Son entradas inválidas: rutas, `..`, enlaces simbólicos, nombres vacíos o repetidos, o extensiones fuera de la lista admitida (`.xml` y los tipos de adjunto previstos). También se limitan el número de entradas y el tamaño total descomprimido (*zip bomb*), además de `EIAC_MAX_MB` por fichero.
- **SQL:** solo consultas parametrizadas (`sqlc`/`pgx`).
- **Auditoría y RGPD:** tabla `auditoria` con autor y fecha de cada cambio. Registro de actividades de tratamiento. Se puede exportar y suprimir los datos de un cliente (derechos ARSOPOL).
- **Dependencias:** `govulncheck` y Dependabot en CI. Imagen mínima del motor (`debian:bookworm-slim`, solo `xmllint`, usuario sin privilegios).

### **2.6. Tests**

| Tipo | Qué cubre | Ejemplo |
|---|---|---|
| Unitarios (dominio) | Validación NIF/NIE/CIF, reglas de estado de recibo y póliza, cálculo de próximo vencimiento | `TestNormalizeTaxID` con tabla de casos válidos e inválidos. |
| Unitarios (mappers EIAC) | V06 y V07.1 → dominio con ficheros *golden* en `testdata/` | `TestV06PolizaMapper_Autos`: compara la entidad resultante con `.golden.json`. |
| Integración repositorio | *Upsert* idempotente, deduplicación, outbox | PostgreSQL efímero con `testcontainers-go` (o `TEST_DB_DSN`): ingerir el mismo fichero dos veces produce 0 cambios. |
| Integración vault | Escritura atómica, propiedades, etiquetas, enlaces, renombrados y ediciones de usuario | Vault en `t.TempDir()`: se publica un cliente, se comprueban las notas con *golden files* y que los wikilinks resuelven a notas existentes; republicar sin cambios no modifica ningún fichero. |
| *Fuzzing* | Robustez del parser frente a XML malformado | `FuzzEIACDecoder` (Go nativo). |
| API | Contrato OpenAPI y autorización | `httptest` + validación del esquema con `kin-openapi`. |
| E2E | Fichero en `EIAC_INBOX` → nota del cliente en el vault | *Smoke test* en CI tras el despliegue a *staging*. |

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
    NOTA_SINIESTRO |o--o{ DOCUMENTO : adjunta
    DOCUMENTO ||--o{ DOCUMENTO_ETIQUETA : etiquetado
    ETIQUETA ||--o{ DOCUMENTO_ETIQUETA : asignada
    COMPANIA |o--o{ FICHERO_EIAC : envia
    FICHERO_EIAC ||--o{ INCIDENCIA_INGESTA : produce
    FICHERO_EIAC ||--o{ MOVIMIENTO_POLIZA : origina
    FICHERO_EIAC ||--o{ OBJETO_EIAC : origina
    FICHERO_EIAC |o--o{ RECIBO : origina
    FICHERO_EIAC |o--o{ CONTACTO_CLIENTE : origina

    COMPANIA {
        uuid id PK
        varchar codigo_dgs UK "clave DGSFP"
        varchar nombre "NOT NULL"
        varchar cif UK
        boolean activa "NOT NULL default true"
        varchar etiqueta "NOT NULL - etiqueta de Obsidian"
    }
    RAMO {
        smallint id PK
        varchar codigo UK "codigo de ramo EIAC"
        varchar nombre "NOT NULL"
        boolean datos_salud "NOT NULL default false"
        varchar etiqueta "NOT NULL - etiqueta de Obsidian"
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
        varchar vault_carpeta UK "carpeta en el vault"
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
        date fecha_efecto "NOT NULL - periodo en curso"
        date fecha_efecto_inicial "NOT NULL - primer efecto"
        date fecha_primer_vencimiento "si el primer periodo no es anual"
        boolean nueva_produccion "generada - primer año hasta la renovación"
        date fecha_vencimiento
        varchar forma_pago "ANUAL / SEMESTRAL / CUATRIMESTRAL / TRIMESTRAL / BIMESTRAL / MENSUAL / UNICA / IRREGULAR"
        numeric prima_total "precision 12.2"
        varchar producto
        text descripcion_riesgo
        varchar vault_carpeta UK "carpeta en el vault"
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
    OBJETO_EIAC {
        bigint id PK
        varchar agregado "POLIZA / RECIBO / SINIESTRO"
        uuid agregado_id "NOT NULL (sin FK)"
        varchar elemento "Poliza / Recibo / Siniestro / Mensaje"
        uuid fichero_id FK "NOT NULL"
        char huella "SHA-256 de datos"
        jsonb datos "árbol completo del objeto EIAC"
        timestamptz recibido_en "última recepción"
    }
    RECIBO {
        uuid id PK
        uuid poliza_id FK "NOT NULL"
        varchar numero_recibo "NOT NULL - UK con poliza_id"
        varchar tipo "11 clases EIAC: NUEVA_PRODUCCION / CARTERA / EXTORNO..."
        varchar estado "PENDIENTE / COBRADO / DEVUELTO / ANULADO - NOT NULL"
        date fecha_efecto "NOT NULL"
        date fecha_vencimiento
        numeric prima_neta "precision 12.2"
        numeric impuestos "precision 12.2"
        numeric prima_total "precision 12.2 - NOT NULL"
        numeric comision "precision 12.2"
        uuid fichero_id FK "FICHERO_EIAC.id"
        boolean liquidado_cia "EIAC LI - NOT NULL"
        date fecha_liquidacion
        boolean retenido_cia "EIAC RE - NOT NULL"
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
        varchar vault_carpeta UK "carpeta en el vault"
    }
    NOTA_SINIESTRO {
        bigint id PK
        uuid siniestro_id FK "NOT NULL"
        timestamptz fecha "NOT NULL"
        text texto "NOT NULL"
        varchar origen "EIAC / USUARIO"
        varchar id_mensaje "IdMensaje V07.1 - UK con siniestro_id"
        boolean sistema "nota automatica de la compania"
        varchar ambito "claves_mensajeambito"
        varchar titulo "claves_mensajetitulo"
        text titulo_entidad
        uuid origen_fichero_id FK "FICHERO_EIAC.id"
    }
    DOCUMENTO {
        uuid id PK
        uuid cliente_id FK "nullable"
        uuid poliza_id FK "nullable"
        uuid siniestro_id FK "nullable - al menos una FK informada"
        varchar tipo "FICHA / CONDICIONADO / RECIBO / PARTE / IDENTIFICACION / OTRO / INFORME"
        varchar vault_path UK "ruta en el vault - NOT NULL"
        varchar sha256
        boolean generado "NOT NULL - true si es ficha automatica"
        bigint nota_siniestro_id FK "mensaje que trae el adjunto"
        text descripcion
        varchar clase_eiac "claves_clasedocumento (SIN-03...)"
        varchar agregado "nota generada de CLIENTE / POLIZA / RECIBO / SINIESTRO / FICHERO / COMPANIA"
        uuid agregado_id "UK con agregado y parte - sin FK"
        varchar parte "'' nota principal; recibos/AAAA, movimiento/n, mensaje/id, ramo/codigo"
        timestamptz creado_en "NOT NULL"
    }
    ETIQUETA {
        int id PK
        varchar nombre UK "ej. compania/MAPFRE"
        varchar categoria "COMPANIA / RAMO / ESTADO / ANIO / TIPO_DOC"
    }
    DOCUMENTO_ETIQUETA {
        uuid documento_id PK, FK
        int etiqueta_id PK, FK
    }
    COMUNICACION {
        uuid id PK
        uuid cliente_id FK "NOT NULL"
        varchar canal "EMAIL / TELEFONO / CHAT / CARTA"
        varchar sentido "ENTRANTE / SALIENTE"
        varchar asunto
        text resumen
        varchar referencia
        timestamptz fecha "NOT NULL"
    }
    FICHERO_EIAC {
        uuid id PK
        varchar nombre_original "NOT NULL"
        char sha256 UK "64 caracteres - NOT NULL"
        varchar version_eiac "V06 / V07.1 - NOT NULL"
        varchar tipo_mensaje "POLIZA / RECIBO / SINIESTRO / LIQUIDACION / MENSAJE / MIXTO"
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
        varchar agregado "CLIENTE / POLIZA / RECIBO / SINIESTRO / FICHERO - NOT NULL"
        uuid agregado_id "NOT NULL - referencia polimorfica sin FK"
        varchar evento "UPSERT / DELETE - NOT NULL"
        int intentos "NOT NULL default 0"
        timestamptz publicado_en
        text ultimo_error
    }
```

### **3.2. Descripción de entidades principales:**

**COMPANIA**: aseguradora emisora. `codigo_dgs` (clave de la Dirección General de Seguros) es la clave natural con la que se identifica la compañía en los ficheros EIAC. `etiqueta` es su etiqueta en el vault de Obsidian (`compania/MAPFRE`). Relación 1:N con `POLIZA` y `FICHERO_EIAC`.

**RAMO**: catálogo de ramos, cargado como semilla con las claves `claves_ramo` de EIAC (`2101`, `281`…) y la denominación del catálogo DGS. `datos_salud = true` marca los ramos con datos de categoría especial (salud, vida, accidentes), por lo que sus pólizas se publican en el vault de datos de salud. `etiqueta` es su etiqueta en el vault: la agrupación comercial para los ramos principales (`ramo/auto`, `ramo/salud`, `ramo/multirriesgo`) y la denominación del ramo para el resto (`ramo/vida`, `ramo/decesos`…).

**CLIENTE**: persona física o jurídica **unificada**. `documento` se guarda normalizado (mayúsculas, sin guiones, dígito de control validado) con restricción `UNIQUE`, y es el pivote de unificación entre compañías. `fusionado_en` (FK autorreferenciada) permite fusionar duplicados sin perder trazabilidad. `vault_carpeta` es la carpeta del cliente en el vault, relativa a su raíz.

**CONTACTO_CLIENTE**: medios de contacto (N por cliente). Distintas compañías pueden enviar teléfonos o correos distintos, así que se conservan todos con su fichero de origen y se marca uno como principal por tipo: el que consta cuando el cliente actúa como tomador.

**POLIZA**: contrato con una compañía. Clave natural `UNIQUE (compania_id, numero_poliza, certificado)`: `certificado` (`IdAplicacion` de EIAC) distingue los certificados de una misma póliza colectiva y queda vacío en las individuales. `estado` y `fecha_vencimiento` alimentan el panel de vencimientos y las etiquetas de estado. `vault_carpeta` es la carpeta de la póliza, dentro de la del tomador.

**POLIZA_INTERVINIENTE**: tabla N:M entre `POLIZA` y `CLIENTE` con `rol`. PK compuesta (`poliza_id`, `cliente_id`, `rol`). Gracias a ella, un cliente que es asegurado (no tomador) en otra póliza también la ve en su ficha.

**MOVIMIENTO_POLIZA**: histórico inmutable de cada operación EIAC sobre una póliza (nueva producción, suplemento, anulación, cartera). `datos_origen` (JSONB) guarda el fragmento normalizado para auditoría. FK a `FICHERO_EIAC`.

**OBJETO_EIAC**: cada objeto EIAC (`<Poliza>`, `<Recibo>`, `<Siniestro>`, `<Mensaje>`) completo, con todos sus bloques y campos, tal como llegó. Las notas de póliza, recibo y siniestro lo vuelcan en su sección *Datos EIAC* ([obsidian-vault.md § 2.1](docs/obsidian-vault.md#21-datos-eiac)). `agregado`/`agregado_id` apuntan a la póliza, el recibo o el siniestro (los mensajes, a su siniestro); `huella` evita guardar dos veces un objeto idéntico. FK a `FICHERO_EIAC`.

**RECIBO**: recibos de prima. `UNIQUE (poliza_id, numero_recibo)`. `estado` (`PENDIENTE`, `COBRADO`, `DEVUELTO`, `ANULADO`) alimenta el panel "Recibos pendientes". Incluye importes desglosados y comisión. `CHECK (prima_total >= 0 OR tipo = 'EXTORNO')`. `tipo` es la clase de recibo EIAC (11 valores). `liquidado_cia` y `fecha_liquidacion` registran la liquidación con la compañía (situación EIAC `LI`, que es COBRADO para el cliente) y `retenido_cia` la retención o incidencia en la compañía (situación `RE`).

**SINIESTRO**: siniestro de una póliza. `UNIQUE (poliza_id, numero_siniestro)`. Lleva el estado de tramitación, las fechas y los importes de reserva y pago. La ingesta EIAC asigna ABIERTO (situaciones `AP` y `RA`), CERRADO (`CE`) o RECHAZADO (`RC`); EN_TRAMITE queda para la gestión manual. 1:N con `NOTA_SINIESTRO`, que recoge las notas de tramitación (mensajes V07.1) o las añadidas por usuarios.

**DOCUMENTO**: índice de los ficheros del vault vinculados a cliente, póliza, siniestro o a un agregado publicado (al menos uno no nulo: `CHECK (num_nonnulls(cliente_id, poliza_id, siniestro_id, agregado_id) >= 1)`). `agregado` y `agregado_id` señalan la nota que el publicador genera para cada cliente, póliza, recibo, siniestro, compañía o informe de ingesta. `parte` distingue la nota principal (`''`) de las notas parciales del mismo agregado ([ADR 0009](docs/adr/0009-notas-partidas.md)): los recibos de un ejercicio, un movimiento o un mensaje de un siniestro, o un ramo de una compañía. `(agregado, agregado_id, parte)` es única. `vault_path` es la ruta del fichero relativa a la raíz del vault y su clave única; si se renombra una carpeta, `MoverDocumentosCarpeta` actualiza las rutas. `generado` distingue las notas automáticas, que se regeneran, de los documentos subidos por usuarios, que nunca se sobrescriben. `sha256` es el del último contenido escrito: si el fichero en disco no coincide, un usuario lo ha editado.

**ETIQUETA / DOCUMENTO_ETIQUETA**: catálogo de etiquetas de Obsidian (anidadas con `/`, sin espacios ni `:`) y su asignación N:M a documentos, organizadas por `categoria`. Es el espejo de la propiedad `tags` de cada nota.

**COMUNICACION**: registro de interacciones con el cliente. `referencia` identifica el original (id del correo, de la conversación o de la carta).

**FICHERO_EIAC**: cada fichero recibido. `sha256 UNIQUE` garantiza la idempotencia (el mismo fichero no se procesa dos veces). Guarda la versión detectada, el tipo de mensaje y las estadísticas. 1:N con `INCIDENCIA_INGESTA`, que guarda los errores y avisos con su `xpath` para localizarlos en el XML.

**AUDITORIA**: registro de cada alta, cambio o baja en las tablas de clientes, contactos, comunicaciones, pólizas, intervinientes, recibos, siniestros, notas y documentos, con autor y fecha (RGPD). Lo rellena un trigger; en las actualizaciones solo guarda los campos que cambian y una reingesta sin cambios no deja rastro. Sin FK, para conservar el histórico; `cliente_id` permite exportar o suprimir el rastro de un cliente.

**OUTBOX**: cola transaccional de publicación hacia el vault. El *worker* reserva lotes con `FOR UPDATE SKIP LOCKED` durante un plazo y reintenta con *backoff* exponencial (`intentos`, `ultimo_error`). `FICHERO` publica el informe de ingesta de un fichero EIAC ([docs/publicador.md](docs/publicador.md)).

---

## 4. Especificación de la API

API administrativa del back-end. La consulta del usuario final se hace en Obsidian.

El contrato OpenAPI 3.0 está en **[api/openapi.yaml](api/openapi.yaml)**: es la fuente única, y los handlers se validarán contra él con `kin-openapi`. La API (subcomando `serve`) queda para la V2 ([ajuste de alcance](docs/ajuste_alcance_Pendientes.md)): en el MVP los ficheros entran por el buzón.

| Método y ruta | Operación | Respuestas |
|---|---|---|
| `POST /api/v1/eiac/files` | Subir un fichero EIAC (`multipart/form-data`) para procesarlo | `202` aceptado (`EiacFile`), `409` duplicado (mismo SHA-256), `422` XML inválido o versión no soportada |
| `GET /api/v1/eiac/files/{id}` | Estado e incidencias de un fichero | `200` `EiacFile` + `incidencias`, `404` |
| `GET /api/v1/clientes/{documento}` | Vista 360º de un cliente por NIF/NIE/CIF | `200` `Cliente360`, `404` |

Autenticación con token Bearer. `EiacFile.tipoMensaje` admite `POLIZA`, `RECIBO`, `SINIESTRO`, `LIQUIDACION`, `MENSAJE` y `MIXTO` (varios tipos en un fichero, que se desglosa en uno por tipo), como `fichero_eiac.tipo_mensaje`.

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
  "notaVault": "Clientes/12345678Z - GARCÍA LÓPEZ, MARÍA/12345678Z - GARCÍA LÓPEZ, MARÍA.md",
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
> **quiero** dejar los ficheros EIAC de las compañías en una carpeta de entrada y que se procesen solos,
> **para** tener la información de pólizas, recibos y siniestros actualizada sin teclearla a mano.

*Criterios de aceptación (Gherkin):*
```gherkin
Escenario: Fichero EIAC válido
  Dado un fichero XML EIAC V06 válido de pólizas de MAPFRE
  Cuando lo dejo en la carpeta de entrada (EIAC_INBOX)
  Entonces en menos de 5 minutos se mueve a "procesados/2026-12/"
  Y en el vault se genera el informe "_EIAC/Informes/<fecha> <fichero>.md" con estado PROCESADO y nº de registros

Escenario: Fichero repetido
  Dado un fichero ya procesado
  Cuando lo dejo otra vez en la carpeta de entrada
  Entonces no se modifica ningún dato
  Y el informe indica "Duplicado (mismo SHA-256)"

Escenario: Fichero inválido
  Dado un XML que no cumple el XSD de su versión
  Cuando lo dejo en la carpeta de entrada
  Entonces se mueve a "rechazados/"
  Y el informe lista cada error con su XPath
```
*Prioridad:* Must · *Estimación:* 8 SP · *Dependencias:* modelo de datos, XSD V06/V07.1 disponibles.

**Historia de Usuario 2: Vista unificada del cliente**

> **Como** técnico de cartera,
> **quiero** encontrar a un cliente por NIF o nombre y ver en una sola nota todas sus pólizas de cualquier compañía,
> **para** atenderle sin consultar cada portal de aseguradora.

*Criterios de aceptación:*
```gherkin
Escenario: Cliente con pólizas en dos compañías
  Dado que se han procesado ficheros de MAPFRE y ALLIANZ con el tomador NIF "12345678-z"
  Cuando busco "12345678Z" en el selector rápido de Obsidian
  Entonces aparece una única carpeta "Clientes/12345678Z - GARCÍA LÓPEZ, MARÍA"
  Y su ficha "12345678Z - GARCÍA LÓPEZ, MARÍA.md" enlaza las 2 pólizas con compañía, ramo, estado y vencimiento
  Y aparece una única fila en el panel "Clientes"

Escenario: Cliente asegurado no tomador
  Dado una póliza donde el cliente figura como ASEGURADO
  Entonces la póliza aparece enlazada en su ficha con rol "Asegurado"
```
*Notas:* el NIF se normaliza (mayúsculas, sin guiones ni espacios) y se valida su dígito de control. Si dos registros tienen nombres muy distintos con el mismo NIF, se crea un aviso `NOMBRE_DISCREPANTE` y se conserva el nombre guardado en lugar de sobrescribirlo (`domain.NombreMuyDistinto`: se toleran tildes, orden, erratas y nombres incompletos). *Prioridad:* Must · *Estimación:* 5 SP.

**Historia de Usuario 3: Control de vencimientos y recibos pendientes**

> **Como** gerente de la correduría,
> **quiero** ver en un panel los vencimientos próximos de pólizas y los recibos pendientes o devueltos,
> **para** anticipar renovaciones y evitar anulaciones por impago.

*Criterios de aceptación:*
```gherkin
Escenario: Vencimiento de póliza
  Dado una póliza VIGENTE con fecha de vencimiento 01/03/2027
  Cuando se publica
  Entonces su nota tiene las propiedades estado "VIGENTE" y fecha_vencimiento "2027-03-01"
  Y a partir del 31/12/2026 aparece en el panel "Vencimientos", con enlace a la nota

Escenario: Recibo cobrado
  Dado un recibo PENDIENTE que aparece en el panel "Recibos pendientes"
  Cuando llega un fichero EIAC que lo marca como COBRADO
  Entonces la nota del recibo pasa a estado "COBRADO" y pierde la etiqueta "estado/pendiente_cobro"
  Y deja de aparecer en el panel

Escenario: Póliza anulada
  Cuando una póliza pasa a ANULADA
  Entonces deja de aparecer en el panel "Vencimientos"
```
*Prioridad:* Should · *Estimación:* 5 SP.

**Historia de Usuario 4: Captura automática de ficheros EIAC desde CIMA**

> **Como** administrador de la correduría,
> **quiero** que el sistema recoja solo los ficheros EIAC que las compañías dejan en CIMA,
> **para** no tener que descargarlos a mano del portal y que la cartera se actualice cada día sin intervención.

*Criterios de aceptación:*
```gherkin
Escenario: Fichero pendiente en CIMA
  Dado que CIMA tiene pendiente para nuestra clave DGSFP el fichero "id_fichero" 81234 de MAPFRE (EIAC V06, pólizas)
  Cuando se ejecuta un ciclo del captador (correducloud capture)
  Entonces el fichero aparece en EIAC_INBOX con extensión .xml, completo
  Y después se envía a CIMA el acuse del id_fichero 81234
  Y en el siguiente ciclo CIMA ya no lo ofrece

Escenario: Sin ficheros pendientes
  Dado que CIMA no tiene ficheros pendientes
  Cuando se ejecuta un ciclo del captador
  Entonces no se escribe nada en EIAC_INBOX ni se envía ningún acuse

Escenario: Filtros de la consulta
  Dado el captador configurado con la compañía C0058 y los tipos de movimiento "recibos" y "siniestros"
  Cuando consulta los pendientes
  Entonces solo descarga los ficheros de MAPFRE de recibos y siniestros

Escenario: Lote comprimido con mensajes y adjuntos
  Dado un .zip con un mensaje V07.1 de siniestro y su adjunto "parte_amistoso.pdf"
  Cuando el captador lo descarga
  Entonces deja en EIAC_INBOX primero el adjunto y después el XML
  Y la ingesta enlaza el adjunto en la nota del siniestro (no aparece ADJUNTO_NO_ENCONTRADO)
```
*Notas:* el captador solo escribe en `EIAC_INBOX` y no conoce la base de datos ni el vault. El intervalo es configurable (`capture -intervalo`, por defecto 15 min) y existe `-una-vez` para lanzarlo desde *cron*. *Prioridad:* Must · *Estimación:* 8 SP · *Dependencias:* adhesión a CIMA y contratos del WS de descarga de `homologacioncima.tirea.es`, buzón (`app.Buzon`).

**Historia de Usuario 5: Descarga fiable, sin pérdidas ni duplicados**

> **Como** administrador de la correduría,
> **quiero** que un corte de red, una caída de CIMA o un reinicio del servidor no hagan perder ni duplicar ficheros,
> **para** confiar en que la información del repositorio está completa.

*Criterios de aceptación:*
```gherkin
Escenario: Descarga interrumpida
  Dado una descarga que se corta a mitad
  Entonces en EIAC_INBOX solo queda un temporal oculto ".cima-<id_fichero>-….tmp", que el buzón ignora
  Y no se envía el acuse, de modo que CIMA vuelve a ofrecer el fichero en el siguiente ciclo
  Y el captador borra sus propios temporales de más de 1 hora, nunca los .tmp de otros canales (SFTP)

Escenario: Falla el acuse
  Dado un fichero ya escrito en EIAC_INBOX cuyo acuse devuelve error
  Cuando en el siguiente ciclo CIMA lo vuelve a ofrecer y el captador lo descarga otra vez
  Entonces el captador ve que ese id_fichero ya está registrado con los mismos SHA-256, no lo vuelve a escribir en el buzón y envía el acuse
  Y si aun así llega al buzón, la ingesta lo detecta como duplicado por SHA-256, no modifica ningún dato y lo archiva en "rechazados/" (comportamiento actual del buzón)

Escenario: CIMA no disponible o credenciales rechazadas
  Dado que el WS de CIMA responde con error 5xx, un timeout, un 401 o un certificado caducado
  Cuando se ejecuta un ciclo del captador
  Entonces el ciclo termina sin acuses y se registra el error, sin credenciales ni URLs firmadas en el log
  Y los errores 5xx y los timeouts se reintentan con espera creciente, con tope y variación aleatoria
  Y un 401/403 o un certificado caducado no se reintenta hasta corregir la configuración, y se emite una alerta
  Y la ingesta y el publicador siguen funcionando con los ficheros ya recibidos

Escenario: Adjunto con un nombre que ya está en el buzón
  Dado un lote cuyo adjunto "parte_amistoso.pdf" coincide con un fichero que ya espera en EIAC_INBOX
  Entonces el captador no lo renombra, porque el XML lo busca por su nombre exacto
  Y aplaza ese lote sin acuse hasta que el buzón archive el fichero existente, y avisa si el conflicto persiste
```
*Notas:*
- No se acusa nada que no esté en disco: `fsync` del fichero, renombrado y `fsync` del directorio, para todos los ficheros del lote.
- Los XML con un nombre ya presente se pueden renombrar con ` (1)`, ` (2)`… (la ingesta los identifica por contenido). Los **adjuntos no**: la ingesta los busca por el nombre exacto que cita el XML (`copiarAdjunto`). Un buzón compartido entre lotes con adjuntos del mismo nombre es un riesgo abierto, que se mitiga aplazando el lote.
- Un único captador por buzón (bloqueo de fichero); `-una-vez` desde *cron* no debe solaparse.

*Prioridad:* Must · *Estimación:* 5 SP · *Dependencias:* HU 4.

**Historia de Usuario 6: Integración de la captura con la ingesta, el repositorio y el vault**

> **Como** técnico de cartera,
> **quiero** que lo que llega de CIMA aparezca en Obsidian igual que lo que se deja a mano en el buzón, y saber de qué descarga viene cada dato,
> **para** trabajar siempre con la misma información y poder reclamar a CIMA o a la compañía un fichero concreto.

*Criterios de aceptación:*
```gherkin
Escenario: De CIMA al vault sin pasos manuales
  Dado un fichero de recibos descargado de CIMA en EIAC_INBOX
  Cuando pasan el buzón (ingest -vigilar) y el publicador (worker)
  Entonces el fichero queda en "procesados/AAAA-MM/" y en fichero_eiac con estado PROCESADO o CON_AVISOS
  Y las notas de los recibos y de su póliza se actualizan en el vault
  Y se genera el informe "_EIAC/Informes/<fecha> <fichero> (<sha8>).md"

Escenario: Origen CIMA en el informe de ingesta
  Dado un fichero capturado de CIMA
  Cuando se publica su informe de ingesta
  Entonces el informe muestra el origen "CIMA", el id_fichero y la fecha de puesta a disposición
  Y un fichero dejado a mano en el buzón muestra el origen "buzón"

Escenario: Trazabilidad de un dato
  Dado una póliza actualizada por un fichero capturado de CIMA
  Cuando consulto su histórico de movimientos (movimiento_poliza) y la auditoría
  Entonces puedo llegar al fichero_eiac y de él al id_fichero de CIMA que lo trajo
```
*Notas:* el captador registra cada descarga (`id_fichero`) y el SHA-256 de **cada fichero extraído**, no el del `.zip`. La relación es 1:N: un `id_fichero` puede traer varios XML y adjuntos, y cada XML es un `fichero_eiac`. La ingesta enlaza `fichero_eiac` con su descarga por ese SHA-256 sin cambiar su contrato con el buzón (migración y consulta nuevas). Si un `id_fichero` repite el contenido de otro anterior, se registra la nueva descarga contra el mismo `fichero_eiac`. *Prioridad:* Should · *Estimación:* 5 SP · *Dependencias:* HU 4, publicador (CC-21), informe de ingesta.

**Historia de Usuario 7: Seguimiento de las capturas y de los ficheros no procesados**

> **Como** gerente de la correduría,
> **quiero** ver cuándo fue la última captura de CIMA, qué se descargó y qué ficheros fallaron,
> **para** detectar a tiempo que una compañía no está enviando datos o que un fichero necesita reclamarse.

*Criterios de aceptación:*
```gherkin
Escenario: Estado de las capturas
  Dado que el captador lleva varios ciclos ejecutándose
  Cuando abro el panel "Informes de ingesta" en Obsidian
  Entonces veo los ficheros recibidos por compañía, con su origen, estado e incidencias, los más recientes primero
  Y las métricas /metrics (cuando exista el servidor, PENDIENTES 3.9) exponen la última captura correcta, los ficheros descargados y los errores por tipo

Escenario: Captura detenida
  Dado que no hay una captura correcta en las últimas 24 horas
  Entonces se emite una alerta "captura CIMA detenida"

Escenario: Fichero rechazado en la ingesta
  Dado un fichero descargado de CIMA que la ingesta rechaza (XSD_INVALIDO)
  Entonces su informe lo indica con el id_fichero de CIMA
  Y queda identificado por su id_fichero para consultarlo o notificarlo en el flujo de "ficheros no procesados" de CIMA (operación por confirmar en el contrato de homologación)

Escenario: Homologación y producción
  Dado CIMA_ENTORNO=homologacion
  Cuando se ejecuta el captador
  Entonces usa la URL y el certificado de homologacioncima.tirea.es y nunca los de producción
```
*Prioridad:* Could · *Estimación:* 3 SP · *Dependencias:* HU 4, HU 6, servidor con `/metrics` y alertas (PENDIENTES 3.9), contrato de "ficheros no procesados" de CIMA.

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
       Supports(header EIACHeader) bool
       Read(ctx context.Context, r io.Reader, emit func(EIACRecord) error) error
   }
   ```
2. Implementar la detección de versión y tipo de mensaje leyendo solo la cabecera (`eiac.DetectHeader`).
3. Crear structs Go con etiquetas `xml:"…"` para los nodos de póliza, tomador, asegurado y datos económicos, según el diccionario de datos V06.
4. Recorrer el fichero con `xml.Decoder.Token()`, decodificando cada póliza con `DecodeElement`, para no cargar el fichero entero en memoria.
5. Mapear a dominio: normalizar el NIF (`domain.NormalizeTaxID`), convertir fechas (`xs:dateTime`/`xs:date` → `time.Time` con `eiac.ParseFecha`) e importes (`domain.Importe`, en céntimos), y traducir códigos de ramo, estado y tipo de movimiento con las tablas del diccionario.
6. Acumular los errores por registro con su XPath (`eiac.RecordError`) sin abortar el fichero completo.
7. Envolver los errores con contexto (`fmt.Errorf("mapear póliza %s: %w", num, err)`).

*Criterios de aceptación:*
- Los tests *golden* con 3 ficheros sintéticos (autos, hogar, vida) pasan.
- Un fichero de 50 MB se procesa con menos de 100 MB de RSS.
- Un registro con NIF inválido genera un `RecordError` y el resto se procesa.
- Cobertura ≥ 85 % del paquete. `golangci-lint` sin avisos.

*Fuera de alcance:* recibos y siniestros (tickets CC-13 y CC-14), y V07.1 (CC-15).

---

**Ticket 2 (Front-end / Obsidian): `CC-21` Publicación de la ficha de cliente y su carpeta en el vault de Obsidian**

| Campo | Valor |
|---|---|
| Tipo | Feature · Front-end (capa de presentación Obsidian) |
| Historia | HU2 |
| Estimación | 5 SP |
| Prioridad | Alta |

*Estado:* implementado (PENDIENTES 3.7). Las plantillas están en `internal/render/plantillas/`, el puerto es `ports.VaultNotas` y el caso de uso `app.Publicador`; ver [docs/publicador.md](docs/publicador.md).

*Descripción:* dado que la interfaz es Obsidian, el "front-end" consiste en generar y mantener lo que el usuario ve: la estructura de carpetas del vault, la ficha del cliente con sus propiedades y etiquetas, y los enlaces a sus pólizas ([ADR 0002](docs/adr/0002-vault-obsidian.md), [diseño del vault](docs/obsidian-vault.md)).

*Tareas:*
1. Plantilla `templates/ficha_cliente.md.tmpl` con:
   - Propiedades YAML: `tipo: cliente`, `id`, documento, contacto principal, `polizas` (wikilinks), `generado` y `tags`.
   - Cabecera: nombre y documento, y el aviso "Generado automáticamente, no editar".
   - Tabla de pólizas (compañía, ramo, nº póliza, rol, estado, vencimiento, con `[[wikilink]]` a la nota de la póliza).
   - Recibos pendientes y siniestros abiertos.
2. Adaptador `vault.Store` (puerto `ports.VaultStore`):
   - `WriteNote(path, content)`: escritura atómica (temporal + `rename`) dentro de `VAULT_DIR`; si el SHA-256 coincide con `documento.sha256`, no escribe. Si el fichero en disco no coincide con el último publicado, lo conserva como `… (editado AAAA-MM-DD).md` antes de escribir.
   - `EnsureFolder(path)`: crea las carpetas `Documentos/` y `Documentación/` vacías.
   - `Rename(oldDir, newDir)`: renombra la carpeta y llama a `MoverDocumentosCarpeta`.
3. Saneamiento de nombres: quitar `/ \ : * ? " < > | # ^ [ ]`, rechazar `..`, limitar a 120 caracteres por segmento y comprobar que la ruta final queda dentro de `VAULT_DIR`.
4. Si cambia el nombre del cliente, renombrar su carpeta y su nota y regenerar las notas que la enlazan (pólizas, recibos y siniestros del cliente).
5. Pólizas de ramos con `datos_salud`: en el mismo vault, con la propiedad `datos_salud: true`.
6. Caso de uso `app.PublishCliente` invocado por el *worker* de outbox.

*Criterios de aceptación:*
- Tras ingerir los ficheros de prueba, la carpeta y la ficha existen, con las etiquetas `compania/*` y `ramo/*` en `tags`, y Obsidian las muestra en el panel de etiquetas.
- Todos los wikilinks de la ficha resuelven a notas existentes del vault.
- Al republicar sin cambios no se modifica ningún fichero (misma fecha de modificación).
- Los ficheros de `Documentos/` y `Documentación/` no se modifican nunca.
- El test de integración con un vault en un directorio temporal compara las notas generadas con *golden files* y pasa en CI.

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
   - `UNIQUE (compania_id, numero_poliza, certificado)` (el certificado distingue los adheridos de una colectiva; `''` en las individuales), `UNIQUE (poliza_id, numero_recibo)`, `UNIQUE (poliza_id, numero_siniestro)`, `UNIQUE (sha256)`, `UNIQUE (documento)` en cliente.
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

Todas en [jocirugeda/CorreduCloud](https://github.com/jocirugeda/CorreduCloud/pulls?q=is%3Apr). Cada una se abre con su descripción completa y pasa por la revisión del subagente `adversarial-reviewer` antes de cerrarse ([AGENTS.md](AGENTS.md)). Los prompts que las originaron están en [prompts.md](prompts.md).

| PR | Contenido |
|---|---|
| #1 | Esquema inicial del repositorio unificado: migraciones, semillas, sqlc y tests de integración (CC-05) |
| #2 | Lector EIAC V06 de pólizas con tests *golden* y *fuzzing* (CC-12) |
| #3 | Integración de CC-05 y CC-12 con los catálogos DGS y las claves EIAC |
| #4 | Decisiones de diseño: certificados de colectivas, ficheros mixtos, auditoría y unificación de clientes |
| #5 | Captura de ficheros desde CIMA: diseño e historias de usuario 4 a 7 |
| #6 | Vault de Obsidian: volcado completo de los objetos EIAC en las notas (CC-21) |
| #7 | Réplica del vault en Nextcloud por WebDAV (ADR 0003) |
| #8, #9 | Versión en Markdown puro del vault (`markEiac`, ADR 0004) |
| #10 | Paneles Bases convertidos en tablas en la versión Markdown puro |
| #11 | Paneles DGSFP por ejercicio y datos de prueba 2024-2026 |
| #12 | Agenda CardDAV en Nextcloud y personas relacionadas en la ficha (F6, ADR 0005) |
| #13 | Panel de Compañías y nota de desglose por ramos |
| #14 | Guía de publicación en Nextcloud |
| #15 | Canal IA_LOCAL: wiki de la cartera para una IA local (ADR 0006) |
| #16 | Paneles DGSFP por ejercicio: integración en `main` (continúa la #11) |
| #17, #18, #20 | Integración en `main` de las ramas apiladas de #5, #10 y #11 |
| #19 | Captura desde CIMA e historias de usuario: integración en `main` (continúa la #5) |
| #21 | Ajuste del alcance del MVP tras la revisión de la primera entrega, `CLAUDE.md` y `api/openapi.yaml` |
| #22 | Infraestructura, CI y calidad: Dockerfile, compose único con Nextcloud, GitHub Actions, testcontainers-go, `.golangci.yml`, `fetch-xsd` y *fuzzing* nocturno (ADR 0007) |
| #23 | Integración en `main` del ajuste de alcance y la CI |
| #24 | Documentación: EIAC V07.1 con siniestros y notas de tramitación; Nextcloud 34 como referencia |
| #25, #26 | Canal `ia_local` en Nextcloud (ADR 0008), guía de Markdown puro y propuesta de optimización de escrituras |
| #27 | Notas y paneles partidos para escribir solo lo que cambia (ADR 0009): recibos por ejercicio, movimientos de siniestro, compañía por ramo, paneles sin fecha y por mes, recibos por cobrar por compañía; cartera de ejemplo de 100 clientes y 400 pólizas (2024-2026) como simiente base |
