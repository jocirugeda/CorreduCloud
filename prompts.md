> Detalla en esta sección los prompts principales utilizados durante la creación del proyecto, que justifiquen el uso de asistentes de código en todas las fases del ciclo de vida del desarrollo. Esperamos un máximo de 3 por sección, principalmente los de creación inicial o los de corrección o adición de funcionalidades que consideres más relevantes.

## Índice

1. [Descripción general del producto](#1-descripción-general-del-producto)
2. [Arquitectura del sistema](#2-arquitectura-del-sistema)
3. [Modelo de datos](#3-modelo-de-datos)
4. [Especificación de la API](#4-especificación-de-la-api)
5. [Historias de usuario](#5-historias-de-usuario)
6. [Tickets de trabajo](#6-tickets-de-trabajo)
7. [Pull requests](#7-pull-requests)

---

## 1. Descripción general del producto

**Prompt 1** (generación inicial de toda la documentación, Claude Code):

```
Tengo que presentar Documentación técnica: Ficha del proyecto, descripción, arquitectura, modelo de datos, historias de usuario, tickets de trabajo

La idea del proyecto es gestionar una correduria de seguros multi compañia :
- clientes
- polizas
- recibos
- siniestros
- otros documentos
- unificar un repositorio de documentacion
- unificar contactos y comunicaciones

Como interfaz principal , y gestion de almacenamiento se usaria la suite nextcloud , a la que se le inyectarian los ficheros EIAC procedentes de CIMA para alimentar y actualizar la informacion .

En base a la informacion de los ficheros EIAC , generar un repositorio unificado para tener una vision unificada de los clientes con independencia de las compañias de seguros en que tengan las polizas , poder gestionar recibos , vencimientos y siniestros.

Se creara aparte un back-end que se ocupara de alimentar Nextcloud actualizando la informacion transformando los ficheros EIAC en ficheros visualizables desde NextCloud , que estaran debidamente etiquetados para optimizar su busqueda y explotación

Referencias para generar la documentacion:
-- repo con la estructura de la documentacion que hay que generar https://github.com/LIDR-academy-temp/AI4Devs-finalproject

Recursos de documentacion :
-- La idea es montar una instancia de nextcloud en un servidor virtual por ejemplo (https://www.hostinger.com/es/vps/hosting-nextcloud)
-- dentro de otro servidor vps montar el back-end de captura de ficheros EIAC
-- Documentacion sobre EIAC y el proveedor de ficheros EIAC https://www.cimaseg.es/mundo-eiac/
-- Documentacion sobre el servidor Nextcloud https://nextcloud.com/
-- Documentacion de un software de Correduria y los servicios que se pueden desarrollar https://softqs.com/ ejemplo de Software de Correduria
```

**Prompt 2** (publicación en Nextcloud como wiki Markdown navegable, Claude Code):

```
quiero añadir en el punto 0.3 del Readme  lo siguiente , la informacion aque se va a publicar en Nextcloud sera un arbol de directorios , que usando la aplicacion de nextcloud https://github.com/JoaoMSacramento/markdown-wiki   genere un arbol de ficheros navegable Markdown compatible con esta aplicacion de nextclud , esta funcionalidad  hace que los generadores de ficheros tengan en cuanta las referencias de las rutas relativas  dentro del arbol general de ficheros
```

*Resultado:* párrafo en la sección 0.3 del README: árbol de ficheros Markdown navegable con Markdown Wiki y enlaces siempre por rutas relativas.

**Prompt 3:**

---

## 2. Arquitectura del Sistema

### **2.1. Diagrama de arquitectura:**

**Prompt 1:** _(incluido en el prompt 1 de la sección 1)_

**Prompt 2** (necesidades de información para la integración con Nextcloud, Claude Code):

```
crea un fichero con las necesidades de informacion para poder hacer la integracion con nextcloud  , incluye el prompt en el ficjero de prompts
```

*Resultado:* `docs/nextcloud-necesidades.md`, con las necesidades por área (servidor, apps, árbol y wiki Markdown, permisos, etiquetas, contactos, calendarios, ingesta y pruebas), quién debe aportarlas y una propuesta por defecto. Detecta cuatro bloqueos: Markdown Wiki requiere Nextcloud 31 a 34 (el README pedía 30+), el acceso restringido a datos de salud condiciona el árbol, los widgets del Dashboard exigen una app propia y hay comportamiento de Markdown Wiki sin documentar.

**Prompt 3** (cambio de la integración back-end / Nextcloud a buckets de GCP, Claude Code):

```
modificacion  integracion nexcloud / backend   , el backend  escribira en buckets de GCP  , y se mapearan como almacenamiento externo , de esa forma no hay limites de capacidad y el back end en lugar de enviar los ficheros , solo envia una peticion de refresco por directorio tocado a Nextcloud ,para actualozar el cache de los sistemas de ficheros
```

*Resultado:* ADR `docs/adr/0001-almacenamiento-gcs-externo.md`; diagramas, componentes, infraestructura, seguridad y ticket CC-21 del README adaptados (escritura en GCS con `ifGenerationMatch`, agente de refresco con `occ files:scan --shallow`, renombrados por WebDAV `MOVE` para conservar el `fileid`, bucket aparte para datos de salud); nueva sección de Google Cloud Storage en `docs/nextcloud-necesidades.md`.

**Prompt 4** (sustitución de Nextcloud por un vault de Obsidian, Claude Code):

```
eliminar nextcloud y  cambiar el destino de los ficheros para que generen un Vault de Obsidian
```

Respuesta a la pregunta sobre cómo llega el vault a los equipos: *solo directorio local* (la distribución queda fuera de alcance).

*Resultado:* ADR `docs/adr/0002-vault-obsidian.md`, que sustituye al 0001; `docs/obsidian-vault.md` (estructura del vault, nombres únicos con wikilinks, propiedades YAML, etiquetas anidadas, paneles Bases, `bootstrap-vault` y puntos abiertos) en lugar de `docs/nextcloud-necesidades.md`; README reescrito (Obsidian como interfaz, un solo servidor, vault separado para datos de salud, ticket CC-21); migración `000008_obsidian_vault` (`vault_carpeta`, `vault_path`, etiquetas `compania/MAPFRE`, sin identificadores de Nextcloud), consultas y semillas actualizadas, nueva consulta `MoverDocumentosCarpeta` con su test; adaptador `internal/adapters/nextcloud` renombrado a `vault` y subcomando `bootstrap-vault`.

### **2.2. Descripción de componentes principales:**

**Prompt 1:**

**Prompt 2:**

**Prompt 3:**

### **2.3. Descripción de alto nivel del proyecto y estructura de ficheros**

**Prompt 1:** _(implementación de la estructura de ficheros: incluido en el prompt 1 de la sección 3)_

**Prompt 2:**

**Prompt 3:**

### **2.4. Infraestructura y despliegue**

**Prompt 1:**

**Prompt 2:**

**Prompt 3:**

### **2.5. Seguridad**

**Prompt 1:**

**Prompt 2:**

**Prompt 3:**

### **2.6. Tests**

**Prompt 1:**

**Prompt 2:**

**Prompt 3:**

---

### 3. Modelo de Datos

**Prompt 1** (implementación del esquema PostgreSQL y de la estructura de ficheros, ticket CC-05, Claude Code):

```
revisa el repositorio y que implementes la estructra de ficheros y la parte del modelo de datos en postgres carpeta db
```

*Resultado:* migración `db/migrations/000001_init` con las 17 tablas del modelo, semillas en `db/seed`, consultas sqlc en `db/queries` con su código Go generado, tests de integración y PR #1.

**Prompt 2** (catálogos de compañías y ramos a partir de los datos maestros DGS/EIAC, Claude Code):

```
en el fichero xsd/aseguradoras_dgsfp.json   estan los datos maestros de las compañias aseguradoras , utilizalos para resolver el  tema pendiente 1.1
```

```
utiliza el fichero xsd/catalogo_ramos_dgs_eiac.json  para resolver el punto 1.2  de pendientes
```

```
confirmo los guessed code y usa los commercial groupings  como tagas
```

*Resultado:* semilla de 22 compañías con CIF (corrige ALLIANZ `C0010` → `C0109`), semilla de las 24 `claves_ramo` del XSD con su denominación, columna `ramo.etiqueta_nc` (migración `000003`) con las agrupaciones comerciales como etiquetas (`ramo:auto`, `ramo:salud`, `ramo:multirriesgo`) y limpieza de los códigos provisionales.

**Prompt 3** (decisiones de diseño pendientes, sección 2 de `docs/PENDIENTES.md`, Claude Code):

```
2. Decisiones de diseño pendientes

para el punto 2.1  alinear el texto del ticket

2.2  Polizas colectivas
Incluir el campo certificado en la clave para generar una clave unica

2.3  **Severidad de los documentos inválidos.**
Confirmado el comportamiento propuesto

2.4  se admite el tipo mixto , desglosando los contenidos en distintos ficheros por cada tipo

2.5  incluir la tabala de auditorias

2.6  el contacto principal se considera el del tomador

2.7 en caso de nombres muy distintos crear un aviso
```

*Resultado:* `poliza.certificado` en la clave natural (`000005`), tipo `MIXTO` (`000006`) y `eiac.SplitPorTipo` para desglosar ficheros mixtos por tipo, tabla y trigger de `auditoria` con consultas RGPD (`000007`), contacto principal del tomador (`domain.MarcarPrincipales`, `ClearContactoPrincipal`) y regla `domain.NombreMuyDistinto` con aviso `NOMBRE_DISCREPANTE`. Tests de integración de las tres migraciones.

---

### 4. Especificación de la API

**Prompt 1:**

**Prompt 2:**

**Prompt 3:**

---

### 5. Historias de Usuario

**Prompt 1:**

**Prompt 2:**

**Prompt 3:**

---

### 6. Tickets de Trabajo

**Prompt 1** (implementación del ticket CC-12, Claude Code):

```
implementa el ticket CC-12 del parser EIAC V06
```

Aclaración posterior, tras indicar el asistente que no encontraba los XSD:

```
en la carpeta xsd estal los ejemplos y xsd de los ficjeros EIAC
```

*Resultado:* puerto `EIACReader`, detección de cabecera, lector V06 de pólizas en streaming con incidencias por XPath, dominio (NIF/NIE/CIF, importes), migración `000002`, ficheros sintéticos validados contra el XSD oficial, tests golden, de memoria (50 MB) y fuzzing.

**Prompt 2** (documentación de lo implementado y lista de pendientes, Claude Code):

```
haz la documentacion de todo lo implementado y crea un fichero con todos los temas pendientes
```

*Resultado:* `docs/README.md`, `docs/base-de-datos.md`, `docs/eiac-v06.md` y `docs/PENDIENTES.md`.

**Prompt 3** (significado de las claves EIAC, puntos 1.3 a 1.7 de `docs/PENDIENTES.md`, Claude Code):

```
Resolucion del pto pendiente 1.3   ( documentalo  ) :
```

Seguido de un texto con las tablas maestras del diccionario EIAC (TIREA / CIMA) para `SituacionPoliza`, `FraccionPago` y `TipoIdentificacion`, y dos recomendaciones: revisar si `PR` significa *Propuesta* o *Prorrogada* según se envíe antes o después de la fecha de efecto, y no fiarse de `NI` frente a `CI` sino de la letra inicial del documento.

```
soluciona los puntos 1.4  y 1.5  con la informacion aportada
```

```
confirmar el punto 1.6 y 1.7  de Temas pendientes
```

*Resultado:* tablas de códigos documentadas en `docs/eiac-v06.md`; regla para `PR` (propuesta si `FechaSituacion` es anterior al efecto, prorrogada y VIGENTE con aviso si no); `FraccionPago = EX` como nueva forma de pago `IRREGULAR` (migración `000004`); confirmados `ClasePoliza = PC` → CARTERA y la fecha de efecto actual.

---

### 7. Pull Requests

**Prompt 1** (PR #1, CC-05):

```
haz commit de los cambios en una rama nueva
```

```
sí, sube la rama y abre la PR
```

**Prompt 2** (PR de CC-12):

```
haz commit de CC-12 junto con la documentacion y abre la PR , añade los prompts
```

**Prompt 3** (commits y PR de la resolución de pendientes):

```
hacer comit de todos los cambios pendientes
```

```
hacer un PR  con todos loa cambios pendiente  a la rama main
```

```
logea los prompt al fichero de promts , haz commit de todo  y haz PR de todo lo pendiente
```

*Resultado:* PR #3 (catálogos DGS/EIAC y claves EIAC, puntos 1.1 a 1.5) y la PR de los puntos 1.6, 1.7 y de las decisiones de diseño 2.1 a 2.7.
