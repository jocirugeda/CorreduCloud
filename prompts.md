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

**Prompt 1** (captura de ficheros EIAC desde CIMA e historias de usuario 4 a 7, Claude Code):

```
Incorpora en la descripcion del proyecto en el README.md  el contenido del fichero xsd/integraci_n_y_polling_de_ficheros_en_cima.md  , revisa los diagramas de arquitectura y los modulos de codigo  relacionados con la ingesta de los ficheros, crea las historias de usuario correspondientes a el pooling y captura de ficheros EIAC , y la integracion con el resto de los modulos ya existentes  ( incorpora el prompt en el fichero de los promts )
```

*Resultado:* solo documentación, porque los contratos del WS de CIMA solo se obtienen en homologación y el captador queda diseñado y pendiente (PENDIENTES 3.12).
- **README 1.1:** captura de ficheros desde CIMA, con el ciclo de *polling* en 3 fases en un diagrama de secuencia, las familias de API y los requisitos de adhesión y homologación.
- **README 1.2:** F1 incluye la captura y el fuera de alcance añade la bidireccionalidad de recibos y la Póliza Digital.
- **README 2.1:** diagrama de arquitectura con el captador y el buzón, sin la arista rota del antiguo vault de salud, y un diagrama de secuencia nuevo del fichero de CIMA al vault con los módulos de código.
- **README 2.2 a 2.5:**
  - componente Captador CIMA;
  - Ingestor corregido: sondeo de `EIAC_INBOX`, no `fsnotify`;
  - estructura de ficheros con los casos de uso y puertos reales;
  - infraestructura con la conexión saliente a CIMA;
  - seguridad del certificado y de la descompresión.
- **Historias de usuario 4 a 7:** captura automática, descarga fiable sin pérdidas ni duplicados, integración con ingesta, repositorio y vault, y seguimiento de capturas y ficheros no procesados.
- **Otros documentos:** `docs/ingesta.md` (origen CIMA y contrato con el buzón) y ADR 0002.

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

**Prompt 4** (implementación pendiente, sección 3 de `docs/PENDIENTES.md`, Claude Code):

```
revisa los puntos de Implementacion pendiente  y implementa los que puedas que no esten pendientes de dudas
```

*Resultado:* implementados 3.1 (adaptador de repositorio), 3.2 (`IngestFile` y buzón `EIAC_INBOX`, con soporte de `MIXTO`), 3.3 (validador XSD con `xmllint --stream`), 3.10 (`EIAC_MAX_MB`) y el subcomando `ingest` de 3.8, con tests unitarios y de integración y `docs/ingesta.md`. Corregidos `UpdateFicheroEIACEstado` (tipos de parámetro), el origen de los contactos en reingestas y el código DGS de ALLIANZ en un fichero de prueba. Sin implementar por dudas, que quedan como puntos 1.8 a 1.10: recibos (claves `LI`/`RE` y clases sin equivalente), siniestros (`RA` y EN_TRAMITE) y V07.1 (falta su XSD); además 3.7 (publicador, bloqueado por los puntos abiertos del vault), 3.9 (emisión de tokens) y 3.11 (alcance legal de la supresión).

**Prompt 5** (lector V07.1, punto 3.6 de `docs/PENDIENTES.md`, Claude Code):

```
revisa el punto 3.6   hay un fichero xsd/v07_1/ProcesosEIAC-V07-1_V06.xsd   en el que se especifica el xsd de la v07
```

*Resultado:* el XSD V07.1 valida los 8 ejemplos oficiales (cierra 1.10). Comparados los tipos de V06 y V07.1: para pólizas solo cambian `CodigoEntidad` (código DGS como texto) y el teléfono (`Numero` sin tilde), así que el lector V06 admite ambos formatos y `v071.NewReader()` lo reutiliza para la versión 7.1; registrado en `ingest`. Ficheros sintéticos `testdata/eiac/v071` (los de V06 convertidos) que dan los mismos registros que los golden V06, y test de extremo a extremo con PostgreSQL. Nuevo pendiente 1.11: el objeto `<Mensaje>` de V07.1.

**Prompt 6** (decisión sobre el punto 1.11 de `docs/PENDIENTES.md`, Claude Code):

```
el punto 1.11  se vincula a siniestros , los adjuntos se incluyen y se enlazan en le Vault
```

*Resultado:* lector `v071.NewLectorMensajes()` (tipo `MENSAJE` en la cabecera y en la división de `MIXTO`); cada `<Mensaje>` se guarda como nota del siniestro (migración `000009`: datos del mensaje en `nota_siniestro`, vínculo nota–documento), buscado por compañía y número. Los adjuntos se buscan junto al XML en el buzón, se copian al vault en `_EIAC/Adjuntos/` con un nombre único (vault de salud si el ramo lo requiere; primer código del adaptador `vault`) y se registran como documentos del siniestro; se encola un evento `SINIESTRO` por siniestro y fichero para que el publicador los enlace. El buzón solo ingiere `.xml`: el resto espera como adjunto y se archiva con su XML, o va a rechazados a los 7 días. Tests unitarios, golden y de extremo a extremo con PostgreSQL. Queda pendiente que existan los siniestros (lector 3.5).

**Prompt 7** (decisión sobre el punto 1.8 de `docs/PENDIENTES.md`, Claude Code). Se pegó la explicación de `LI` y `RE`:

```
para el punto 1.8   : la  explicacion es [LI (liquidado): el recibo pasa a CO cuando paga el cliente y a LI cuando
mediador y aseguradora saldan la liquidación; mapear LI -> COBRADO y guardar liquidado_cia / fecha_liquidacion.
RE (retenido / en incidencia): si el recibo es nuevo o estaba PENDIENTE, PENDIENTE con retenido_cia = TRUE; si ya
constaba como DEVUELTO, conservar DEVUELTO para no ocultar el impago.]
```

A la pregunta sobre la otra mitad del punto (las 11 `ClaseRecibo` frente a los 4 tipos de la BD) se respondió: *ampliar con las 11 clases*.

*Resultado:* migración `000010` (11 tipos de recibo, `liquidado_cia`, `fecha_liquidacion`, `retenido_cia`), `domain.Recibo` con la regla de `RE` sobre un DEVUELTO, lector de recibos V06 reutilizado para V07.1, `GuardarRecibo` en el repositorio (póliza ya cargada; la liquidación no se deshace; evento `RECIBO` solo si cambia) y registro en `ingest`. Ficheros sintéticos de recibos V06 y V07.1 con golden, tests unitarios y de extremo a extremo. Cierra 1.8 y 3.4.

**Prompt 8** (decisión sobre el punto 1.9 de `docs/PENDIENTES.md`, Claude Code):

```
el punto 1.,9  mapear tanto AB como RA directamente a ABIERTO
```

*Resultado:* `AP` (abierto; en el prompt, "AB") y `RA` (reabierto) → ABIERTO, `CE` → CERRADO, `RC` → RECHAZADO, según la situación más reciente; EN_TRAMITE no lo produce la ingesta. `domain.Siniestro`, lector de siniestros V06 reutilizado para V07.1 (fechas de apertura y cierre, reserva y pagos con alternativas por pagos y expedientes), `GuardarSiniestro` (póliza ya cargada, evento `SINIESTRO` solo si cambia) y registro en `ingest`. Ficheros sintéticos de siniestros V06 y V07.1 con golden, tests unitarios y de extremo a extremo (incluidos mensajes V07.1 sobre un siniestro cargado por EIAC). Cierra 1.9 y 3.5.

**Prompt 9** (decisiones sobre la sección 6 de `docs/obsidian-vault.md`, Claude Code):

```
6.1  fuera de alcance escribir en 'VAULT_DIR'  , 6.2  Incluir los datos dentro del mismo Vault , 6.3 Fuera del alcance
```

*Resultado:* 6.1 a 6.3 cerrados en `docs/obsidian-vault.md`. Por 6.2 se elimina el vault separado de salud: fuera `VAULT_SALUD_DIR` de la configuración, de `vault.Store`, de `ports.RutaVault` y `ports.SiniestroDestino` y de la consulta `ListSiniestrosByNumero`; los adjuntos van siempre a `VAULT_DIR`. ADR 0002, README (diagramas, despliegue, seguridad, ticket CC-21), `.env.example`, `docs/ingesta.md` y PENDIENTES 3.7 actualizados.

**Prompt 10** (decisiones 6.4 y 6.7 de `docs/obsidian-vault.md` e implementación del publicador, Claude Code):

```
6.4 esta instalado Obsidian 1.15 , 6.7 fuera de alcance , implementa el publicator
```

*Resultado:* 6.4 (Obsidian 1.15) y 6.7 (avisos fuera de Obsidian, fuera de alcance) cerrados. Publicador implementado (PENDIENTES 3.7, CC-21):
- Subcomandos `worker` (`-una-vez`, `-intervalo`) y `bootstrap-vault`.
- Caso de uso `app.Publicador`: reserva de eventos con plazo, backoff y regeneración en cascada.
- Paquete `internal/render` con nombres, rutas, etiquetas, plantillas de cliente, póliza, recibo, siniestro e informe de ingesta, y los paneles Bases con la configuración de Obsidian.
- Adaptador del vault: escritura sin cambios que no toca nada, copias `(editado …)` y movimiento de carpetas.
- Repositorio `PublicacionRepo` y migración `000011`: nota de cada agregado en `documento`, agregado `FICHERO` y `vault_carpeta` fuera de `actualizado_en`.
- Tests unitarios, golden y de integración con la BD: idempotencia, renombrado y wikilinks.
- Nuevo `docs/publicador.md`; actualizados `obsidian-vault.md`, ADR 0002, README, `base-de-datos.md`, `ingesta.md`, `docs/README.md` y PENDIENTES 3.7 y 3.8.

**Prompt 11** (nueva producción y fecha de efecto inicial de la póliza, Claude Code):

```
necesito poder determinar si una poliza es de Nueva Produccion , y tener guardado la FechaEfectoInicial  para cada poliza
```

*Resultado:* migración `000012`: `poliza.fecha_efecto_inicial` (obligatoria, rellenada en las existentes desde `movimiento_poliza.datos_origen`), `fecha_primer_vencimiento` y la columna generada `nueva_produccion` (primer año de vida hasta la primera renovación, definición EIAC de `NP`, calculada con las fechas). `domain.Poliza` con `FechaEfectoInicial`, `FechaPrimerVencimiento` y `NuevaProduccion()`; el mapper V06/V07.1 las lee, con avisos `EFECTO_INICIAL_INCOHERENTE` y `PRIMER_VENCIMIENTO_INCOHERENTE`. Consulta `ListNuevaProduccion`. En el vault, propiedades `fecha_efecto_inicial` y `nueva_produccion`, etiqueta `estado/nueva_produccion` y panel *Nueva producción*. Tests de dominio, mapper, goldens e integración con la BD; `eiac-v06.md`, `base-de-datos.md`, `obsidian-vault.md` y README actualizados.

**Prompt 12** (paneles de la declaración anual a la DGSFP, Claude Code):

```
quiero que basandote en el fichero xsd/EsquemaAnualVinculados2025.xsd   generes aquellos panaeles que se puedan obtener en base a los datos obtenidos de los ficheros EIAC
```

*Resultado:* seis paneles Bases en `Paneles/DGSFP/` (volumen y pólizas por entidad, distribución de cartera Vida / No Vida, pólizas colectivas, cartera por ramo y distribución territorial por CCAA), del ejercicio anterior, con vistas PF/PJ, agrupados y con totales de primas y comisiones. Nuevas propiedades: en recibos `ramo`, `grupo_ramo`, `tipo_persona`, `ccaa` y `nueva_produccion` (por recibo); en pólizas `grupo_ramo`, `tipo_persona` y `colectiva`. Funciones `render.TipoPersona`, `GrupoRamo`, `CCAA` y `ReciboNuevaProduccion` con tests; la póliza publicada carga los contactos principales del tomador. `docs/obsidian-vault.md` (§ 4.1, con los módulos que no se pueden obtener de EIAC) e `Inicio.md` actualizados.

**Prompt 13** (vault de ejemplo con los paneles DGSFP, Claude Code):

```
vuelve a ejecutar el vault y genera un vault de ejemplo con los nuevos paneles
```

*Resultado:* juego de ficheros EIAC V06 sintéticos (20 pólizas y 81 recibos de 6 compañías, 7 ramos, 8 comunidades autónomas, personas físicas y jurídicas, una colectiva de accidentes con 5 certificados, altas de 2025 y cartera anterior, una anulación con extorno), ingerido con la CLI junto con los ficheros de prueba de siniestros y mensajes en una BD limpia, y publicado con `bootstrap-vault` y `worker -una-vez` en `/home/javier/LIDR_WORK/PROYECTO_INIT/vault-ejemplo` (fuera del repositorio): 153 eventos publicados sin fallos, sin enlaces rotos y con todas las propiedades de los paneles DGSFP rellenas.

**Prompt 14** (volcado completo de los objetos EIAC en las notas, Claude Code):

```
quiero que en las notas correspondientes a las entidades EIAC , que se vuelquen TODOS los bloques de campos  de forma estructurada segun los bloques que tenga el esquema , de forma que no quede nada pendiente de volcar
```

*Resultado:* las notas de póliza, recibo y siniestro terminan con la sección `## Datos EIAC`, que vuelca el objeto EIAC completo con la estructura del esquema: campos de cada bloque en tablas *Campo | Valor*, bloques hijos como encabezados (numerados si se repiten) y, por debajo del nivel 6, tablas con la ruta de cada campo. La ingesta captura el árbol completo de cada `<Poliza>`, `<Recibo>`, `<Siniestro>` y `<Mensaje>` (`eiac.DecodificarObjeto`) y lo guarda en la nueva tabla `objeto_eiac` (migración `000013`), sin repetir objetos idénticos; póliza y recibo publican el último objeto recibido y el siniestro, todos los suyos y los de sus mensajes. Tests unitarios del árbol (todos los elementos de los ficheros de prueba) y del renderizado, tests de integración ajustados y golden del vault regenerado; documentado en `docs/obsidian-vault.md` § 2.1, `docs/base-de-datos.md`, `docs/ingesta.md` y el modelo de datos del README.

**Prompt 15** (captura del árbol EIAC sin límite de profundidad, Claude Code):

```
No poner  un tope de profundidad en la captura. del arbol  de los datos EIAC
```

*Resultado:* se quita `MaxProfundidadObjeto` de `eiac.DecodificarObjeto`: el árbol de cada objeto se captura entero, sea cual sea su profundidad (el tamaño ya lo limitan `EIAC_MAX_MB` y la validación XSD).

**Prompt 16** (vault de ejemplo con todos los niveles de los datos EIAC, Claude Code):

```
regenera el vault de pruebas con todos los niveles de informacion
```

*Resultado:* vault de ejemplo regenerado en `/home/javier/LIDR_WORK/PROYECTO_INIT/vault-ejemplo` (fuera del repositorio) con pólizas de los 24 ramos: 237 eventos sin fallos, 185 notas con `## Datos EIAC`, sin enlaces rotos; los 188 objetos volcados coinciden campo a campo con los XML de origen (profundidad máxima 7).

**Prompt 17** (segundo canal de publicación en Nextcloud, Claude Code):

```
quiero habilitar un segundo canal de publicacion , por medio de API   la idea es publicar  los ficheros del vault  en una instancia de Nextcloud , por los que dentro del repo hay que montar la parte de despliegue del docker de NextCloud , asi como la configuracion para instarle la extension https://github.com/JoaoMSacramento/markdown-wiki dentro del docker  y configurar dicha extension con un dir eiac  donde se descargaran por medio del api los ficheros del Vault
```

*Resultado:* ADR 0003. `app.Replicador` replica el vault por WebDAV (`internal/adapters/nextcloud`) en la carpeta `eiac` de un usuario de servicio: sube solo lo que cambió (SHA-1 de `OC-Checksum`), crea carpetas y borra lo que sobra. Subcomando `correducloud publish-nextcloud` (`-vigilar`) y réplica desde el worker con `NEXTCLOUD_URL`. Despliegue en `deploy/nextcloud/` (Nextcloud 34, PostgreSQL, Redis, cron) con un *hook* que instala y habilita Markdown Wiki 0.1.2, crea el usuario de servicio, el grupo de lectores y la carpeta, y fija `wiki_root = /eiac`; `nc-setup` la comparte en solo lectura con el grupo. Probado de extremo a extremo con un Nextcloud real: 239 ficheros y 194 carpetas replicados, segunda pasada sin subidas, borrados y API de Markdown Wiki (raíz, listado, lectura, búsqueda) para un lector sin permiso de escritura. Tras la revisión adversarial se añaden estas protecciones: no se replica un directorio sin `.obsidian/`, se para ante un borrado masivo (salvo con `-forzar`), se validan `NEXTCLOUD_DIR`, las rutas y la URL, no se siguen redirecciones, los reintentos esperan cada vez más y la app se descarga comprobando su SHA-256.


**Prompt 18** (versión en Markdown puro para Nextcloud, Claude Code):

```
quiero una version alternativa de la publicacion en NextxCloud generando oros ficharos , que use otra ruta dentro de nextcloud markEiac en la que los ficheros sean puro markdown con Internal Markdown links  relativos a su fichero / carpeta   y no usar etiquetas Obsidian
```

*Resultado:* ADR 0004. `app.ExportadorMarkdown` genera en `MARKDOWN_DIR` una copia del vault en Markdown puro (`render.MarkdownPuro`): sin propiedades YAML ni etiquetas, con los wikilinks y embebidos convertidos en enlaces Markdown relativos a la carpeta de cada nota (codificados por segmentos), callouts como citas, sin paneles `.base` y con una portada con índices de clientes e informes. Se replica en la carpeta `markEiac` de Nextcloud (canal `markdown`; `NEXTCLOUD_CANALES`, `publish-nextcloud -canal`, subcomando `export-markdown`, worker con `MARKDOWN_DIR`). El *hook* crea y comparte `markEiac` y la fija como raíz de Markdown Wiki. Probado con el vault de ejemplo: 227 ficheros y 638 enlaces sin ninguno roto. Replicado en un Nextcloud 34 real junto con `eiac`, con la API de Markdown Wiki correcta para un lector. Tras la revisión adversarial se corrigieron:

- la conversión de vallas de código largas o con texto, los *callouts* anidados, las imágenes con tamaño, las anclas de bloque, los comentarios `%%` y los `:` en el primer segmento;
- un tope de borrado masivo en `MARKDOWN_DIR`;
- la detección de enlaces simbólicos;
- las marcas con su tipo;
- la generación de la versión Markdown con independencia de `NEXTCLOUD_CANALES`;
- `compartir.sh`, que ahora valida la carpeta y tolera que aún no exista.

**Prompt 19** (volcado a un Nextcloud local, Claude Code):

```
quiero que generes un volcado contra una instancia de nextcloud   con URL   user: admin  pwd: ***  y ruta para los ficheros markdown /MarkdownEIAC dentro de Nextcloud
```

```
its a local instance la URL htto://localhost:81
```

*Resultado:* `publish-nextcloud -canal markdown` con `NEXTCLOUD_MD_DIR=MarkdownEIAC` contra el Nextcloud 35 local (`http://localhost:81`, usuario `admin`): 227 ficheros en 128 carpetas, sin fallos. Sin cambios de código.

**Prompt 20** (paneles en Markdown puro, Claude Code):

```
quiero que en el volcado a nextcloud adaptes todos los paneles a markdown puro y los publiques tambien
```

*Resultado:* `render.PanelMarkdown` evalúa cada panel `.base` (filtros, vistas, orden, agrupación, resúmenes y fórmulas, con un evaluador propio de expresiones de Bases) sobre las propiedades de las notas y lo publica en la versión Markdown como `Paneles/<Panel>.md`, con tablas y enlaces relativos. La portada enlaza los paneles. Con el vault de ejemplo salen 12 paneles, 21 vistas y 1439 enlaces, ninguno sin resolver; las cifras de "Vencimientos" y "Volumen por entidad" cuadran con un cálculo independiente sobre las notas.

**Prompt 21** (datos de prueba de varios ejercicios y paneles DGSFP por año, Claude Code):

```
quiero que generes mayor cantidad de ficheros de prueba con polizas que tengan recibos en multiples años 20024.20025 y 2026   , y quiero que por cada año del que se disponga de recibos generes un panel DGSFP por año , en el que se  recoja la informacion desglosada de cada año manteniendo la estructura
```

*Resultado:* generador `scripts/gen_eiac_ejemplo.py` (`make ejemplo-eiac`) y juego `testdata/eiac/ejemplo`, validado con el XSD V06. Contiene 67 pólizas de 6 compañías, 24 clientes y 345 recibos (71 de 2024, 130 de 2025 y 144 de 2026), con nueva producción, anulaciones con extorno, un recibo anulado y devueltos en cada ejercicio, más pendientes y un retenido en 2026. El publicador escribe, para cada año con recibos, los seis paneles DGSFP con el año fijo en `Paneles/DGSFP/<año>/`, con la nota índice `DGSFP <año>.md` (`render.PanelesDGSFPAnio`). La versión Markdown puro los convierte en tablas. Vault de ejemplo regenerado: 497 eventos sin fallos y paneles de 2024, 2025 y 2026. Los totales de primas y comisiones por ejercicio y tipo de persona cuadran con la base de datos.

**Prompt 22** (F6: agenda CardDAV en Nextcloud y contactos relacionados, Claude Code):

```
en las funcionalidad F6 Contactos unificados , quiero que en el caso de la publicacion en Nextcloud , se haga la integracion CardDAV  con Nextcloud , dando de alta y sincronizando los contactos , agrupando en la ficha del cleinte una lista de los contactos relacionados , elegiendo como contacto principal el que sea tomador de las polizas ,  para probar la funcionalidad quiero que se generen datos en que para un mismo NIF/CIF/NIE se generen distintos contactos telefonos , email etc , y contactos relacionados ( asegurados ,, etc )  todos ellos deberan estr realcionados con el cliente
```

*Resultado:*

- **Ficha del cliente.** Lista todos los contactos, con el principal marcado (el que consta como tomador), y las personas relacionadas: tomadores primero, con su relación, las pólizas compartidas y su teléfono y email. Un evento `CLIENTE` regenera también las fichas relacionadas.
- **Canal `contactos`** (ADR 0005). Sincroniza por CardDAV una libreta de Nextcloud con una tarjeta vCard por persona:
  - todos sus teléfonos y emails, con `pref` en los principales;
  - un grupo por tomador;
  - `RELATED` con las personas relacionadas y una nota con sus pólizas.
  
  Sube solo lo que cambia y borra solo tarjetas propias, con salvaguardas de agenda vacía y borrado masivo. La libreta se puede compartir de solo lectura con un grupo.
- **Datos de prueba.** El generador añade personas con varios teléfonos, emails y domicilios según la póliza y la compañía, y asegurados, conductores y beneficiarios con sus datos de contacto.
- **Prueba en vivo.** Contra el Nextcloud local, 44 tarjetas. La segunda pasada no sube nada.


**Prompt 23** (panel y notas de compañías, Claude Code):

```
quiero añadir un pane nuevo de Compañias , con un listado de todas aquellas que tengan polizas en el sistema , y luego por cada compañia un fichero markdown , en el que este el desglose por ramos de las polizas de esa compañia , en el resto de las paginas el nombre de la compañia sera un enlace al documento de desglose de polizas para esa compañia , que enlazaran a los datos de esa poliza
```

*Resultado:*

- **Nota por compañía.** `Compañías/<Nombre> (<DGS>).md`, solo para las compañías con pólizas, con el desglose por ramos: un resumen y una sección por ramo con enlaces a cada póliza y a su tomador. Se registra como agregado `COMPANIA` (migración 000014) y se regenera con cada evento de póliza.
- **Panel "Compañías".** Lista las compañías con su número de pólizas, las vigentes, la prima vigente y los ramos.
- **Enlaces.** El nombre de la compañía enlaza a su nota en la tabla de la póliza y en la tabla de pólizas de la ficha. Pólizas, recibos y siniestros llevan además la propiedad `compania_nota`, que es la columna de compañía de los paneles.
- **Comprobación.** En el vault de ejemplo salen 6 compañías, con totales que cuadran con la BD. La versión Markdown se publicó en `/MarkdownEIAC`: 520 notas y 9100 enlaces, ninguno sin resolver.


**Prompt 24** (documentación de la publicación en Nextcloud, Claude Code):

```
actualiza la documentaciona para incluir la publicacion en Nextcloud
```

*Resultado:*

- Nueva guía de operación `docs/nextcloud.md`. Recoge:
  - los canales `obsidian`, `markdown` y `contactos`, y qué ve cada usuario en Nextcloud;
  - las variables de configuración y los comandos (worker y `publish-nextcloud`);
  - el primer volcado contra un Nextcloud local;
  - las salvaguardas, la comprobación del resultado, los problemas frecuentes (401, redirecciones, antivirus 415, app Contactos) y la seguridad.
- Actualizados:
  - `docs/README.md`: índice, ADR 0003-0005, estado de la implementación, estructura y comandos;
  - el README principal: tecnología, diagrama de despliegue y seguridad;
  - `deploy/nextcloud/README.md`: agenda CardDAV, app Contactos y paneles en `markEiac`.

**Prompt 25** (canal IA_LOCAL: wiki de la cartera para una IA local, Claude Code):

```
quiero generar un nuevo canal de publicacion  IA_LOCAL , sera en una carpeta local  , en esta carpeta quiero generar una wiki para que una IA local pueda responder preguntas sobre todo lo acumulado en CorreduCloud , de forma que se respete la LOPD , se debera incluir un AGENTS.md  para guiar sobre el contenido de la informacion , la idea es optimizar la distribucion de la informacion para la IA local
```

*Resultado:*

- Canal local `ia_local` (ADR 0006). Con `IA_LOCAL_DIR`, el subcomando `export-ia` y el worker generan desde la BD (una instantánea `REPEATABLE READ`) una wiki en Markdown:
  - `AGENTS.md`: contenido, cómo responder y reglas de protección de datos;
  - `INDICE.md` y `glosario.md`;
  - `resumen/` con las cifras ya calculadas: cartera, recibos por año, vencimientos, recibos pendientes y siniestros;
  - una ficha por compañía, ramo, cliente (`CLI-…`) y póliza (`POL-…`), cada una con cabecera YAML y un resumen en lenguaje natural.
- Minimización LOPD/RGPD (`IA_LOCAL_PRIVACIDAD`):
  - `minimizada`: DNI/NIE, teléfonos y emails enmascarados, solo población y provincia, solo el año de nacimiento;
  - `seudonimizada`: personas físicas solo por código;
  - siempre: sin IBAN, adjuntos, mensajes, descripciones de siniestros ni descripción del riesgo, y sin producto ni datos de siniestros por póliza en los ramos de salud; textos de las compañías escapados para Markdown.
- Escritura con las salvaguardas de la versión Markdown: marca `.correducloud-ia`, solo lo que cambia, ficheros `0600`, poda, `-forzar` y comprobación de que no se solapa con el vault.
- **Comprobación.** Con la cartera de ejemplo salen 156 ficheros (44 clientes y 70 pólizas). Los totales por compañía cuadran con la BD, no hay ningún enlace roto y no aparece ningún documento ni contacto completo de persona física.

**Prompt 26** (regenerar y publicar por todos los canales, Claude Code):

```
regenera la documentacion y  vuelve a publicar  por todos los canales incluyendo Ia_local
```

*Resultado:*

- Cartera de ejemplo reconstruida desde cero, con BD nueva: 16 ficheros EIAC ingeridos y 507 eventos publicados en el vault, sin fallos.
- Publicada en el Nextcloud local por los cuatro canales:
  - `obsidian`: 521 ficheros en `eiac`;
  - `markdown`: 521 ficheros en `/MarkdownEIAC`, con 9100 enlaces y ninguno sin resolver;
  - `contactos`: 44 tarjetas en la libreta `correducloud`, compartida con `correduria`;
  - `ia_local`: 156 ficheros en `ia-local-ejemplo`.
- La BD nueva cambia todos los UUID. Por eso las salvaguardas de `contactos` e `ia_local` detuvieron la sustitución completa, y hubo que repetirla con `-forzar`.
- Una pasada final del worker deja todo igual, sin fallos.

**Prompt 27** (desplegar el Nextcloud del repo con Docker, Claude Code):

```
donde estan los parametros de configuracion de nextcloud usuarios url etc
```

```
despliega y ejecuta los procesos para ver el nextcloud desplegado por el docker
```

*Resultado:*

- `deploy/nextcloud/.env` local, ignorado por git y con contraseñas aleatorias. Usa el puerto 18080, porque el 8080 lo ocupa el Nextcloud AIO.
- `make nc-up` levanta Nextcloud 34 con PostgreSQL, Redis, cron y Markdown Wiki. El arranque crea el usuario `correducloud` y el grupo `correduria`, y comparte en solo lectura las carpetas `eiac` y `markEiac`.
- El worker publica la cartera de ejemplo:
  - 521 ficheros en `eiac` y 521 en `markEiac`, sin enlaces sin resolver;
  - 44 tarjetas CardDAV;
  - la wiki IA local, ya al día.

**Prompt 28** (ajuste del alcance tras la revisión de la primera entrega, Claude Code):

```
revisa el contenido del fichero y haz un fichero que se llame ajuste_alcance_Pendientes.md en el que se refleje el estado del proyecto actualmente , y que se acota el alcance a montar un docker compose que incluya el motor de procesameinto de ficheros y el nextcloud . Revisa los puntos que indica el documento y actualiza la documentacion
```

(Adjunto: el PDF de la revisión de la primera entrega de AI4DEVS · LIDR.)

*Resultado:*

- `docs/ajuste_alcance_Pendientes.md`:
  - el MVP queda en un único Docker Compose con el motor y Nextcloud, con lo que pasa a V2;
  - el estado actual del proyecto;
  - los puntos R1 a R11 de la revisión, cada uno con su estado;
  - las tareas D1 a D6 para cerrar el MVP: Dockerfile, compose único, CI, test con Nextcloud, entrada por la carpeta de Nextcloud y demo.
- `CLAUDE.md`: regla de dependencias, sqlc, incidencias con XPath, goldens y documentación viva; importa `AGENTS.md`.
- `api/openapi.yaml`: el contrato sale del README e incluye `MIXTO` y `MENSAJE`.
- README:
  - columna MVP en las funcionalidades y liquidaciones fuera de alcance;
  - tickets CC-05 (clave con `certificado`) y CC-12 (fechas `xs:dateTime`, `domain.Importe`) corregidos;
  - estructura y lista real de PR.
- `docs/PENDIENTES.md` y `docs/README.md` al día.

**Prompt 29** (infraestructura, CI y calidad: PENDIENTES 4.1 a 4.7, Claude Code):

```
quiero que se desarrollen los temas pendientes relacionados con el punto 4 Infreestructura y, CI y calidad 4.1 - 4.7
```

*Resultado:* PR #22 (apilada sobre la #21), [ADR 0007](docs/adr/0007-contenedores-y-ci.md):

- 4.4 / D1: `Dockerfile` multi-etapa (`debian:bookworm-slim` + `xmllint`, usuario sin privilegios) y `.dockerignore`.
- 4.3 / D2: `deploy/docker-compose.yml`, que incluye el de Nextcloud y añade `corredu-db`, `corredu-migrate`, `corredu-seed`, `corredu-vault`, `corredu-ingest` y `corredu-worker`; `deploy/.env.example` único; `make stack-up`, `stack-demo`, `stack-logs` y `stack-down`. Probado en local: 12 ficheros de la cartera de ejemplo y 504 notas replicadas en `eiac` y `markEiac`.
- 4.1 / D3: `.github/workflows/ci.yml` (formato, lint, tests con PostgreSQL, migraciones arriba y abajo, sqlc, `govulncheck`, `gitleaks` e imagen).
- 4.2: tests de integración con `testcontainers-go` cuando no hay `TEST_DB_DSN`.
- 4.5: `.golangci.yml`, con los avisos nuevos corregidos.
- 4.6: `make fetch-xsd` con `scripts/fetch_xsd.py` (comprobación, instalación desde URL https o fichero, SHA-256 obligatorio).
- 4.7: `make fuzz` y `.github/workflows/fuzz.yml` nocturno.
- Guías `docs/despliegue.md` y `docs/ci.md`; README, `CLAUDE.md`, `docs/PENDIENTES.md` y `docs/ajuste_alcance_Pendientes.md` al día.

**Prompt 30** (documentación: V07.1 con siniestros y notas, Nextcloud 34, Claude Code):

```
en la documentacion  refleja que se procesan los ficheros eiac v07_01  incluyendo los siniestros y sus notas , tambien elimina las referencias a nextcloud :30 y  usa nextcloud:34  como referencia de uso para nextcloud
```

*Resultado:* tabla de objetos EIAC por versión (pólizas, recibos y siniestros en V06 y V07.1; mensajes de siniestro V07.1 como notas de tramitación con adjuntos; liquidaciones sin lector) en el README (enlazada desde `docs/ingesta.md`); F1, `docs/README.md` y `docs/ajuste_alcance_Pendientes.md` al día. La única referencia a `nextcloud:30` (R10) pasa a `nextcloud:34`, la imagen del compose.


**Prompt 31** (canal `ia_local` en Nextcloud, estructura de Markdown puro y propuesta de optimización de escrituras, Claude Code):

```
Incorpora la publicacion de la carpeta ia-local como otro canal dentro de Nextcloud , para poder usar nexcloud como metodo de distribucion , al poder desde un cliente de escritorio sincronizar la carpeta

crear un fichero markdown-puro.md en el que se detalle la estructura de la informacion que se publica en carpeta de markdown puro y relacionala con el resto de la documentacion

En la distribucion de los ficheros que se escriben intentar optimizar que una reescritura de la informacion , de forma que no se generen ficheros muy grandes y que se modifican siempre , estudiar la posibilidad por ejemplo de separar los recibos de cada poliza por años , estudiar en que otros casos se puede aplicar esta optimizacion ( siniestros abiertos , recibos devueltos , vencimientos , etc )

hazme una propuesta de optimizacion
```

*Resultado:* [ADR 0008](docs/adr/0008-ia-local-en-nextcloud.md):

- Canal `ia_local` en `NEXTCLOUD_CANALES` (el motor nunca lo activa por defecto; el compose del MVP lo pide) y `publish-nextcloud -canal ia_local`.
  - La wiki se genera y después se replica en `NEXTCLOUD_IA_DIR` (`ia-local`) con el mismo `Replicador`.
  - Las tres carpetas de Nextcloud no pueden solaparse.
  - Tras la revisión adversarial:
    - con la carpeta desactivada (`CORREDU_NC_IA_DIR=`), pedir el canal es un error;
    - el grupo de la IA no puede ser el de lectores;
    - la documentación recoge que `-forzar` afecta a la generación, y que `nc-setup` no retira comparticiones hechas a mano.
- En Nextcloud, el *hook* crea la carpeta y el grupo vacío `correduria-ia`. `nc-setup` comparte la carpeta en solo lectura solo con ese grupo, para el cliente de escritorio del equipo de la IA.
- El compose del MVP genera la wiki en el volumen `corredu-ia` y la replica.
- Probado en el stack local: 148 ficheros subidos, segunda pasada sin subidas.
- Guía nueva [docs/markdown-puro.md](docs/markdown-puro.md): árbol, contenido por tipo de nota, conversión, navegación y qué cambia en cada pasada.
- [Propuesta de optimización de escrituras](docs/propuesta-optimizacion-escrituras.md), pendiente de decidir:
  - medición: 1,4 MB de paneles reescritos cada día por la fecha del aviso;
  - paneles sin fecha;
  - vencimientos y pendientes por mes;
  - recibos de cada póliza por años;
  - siniestros con movimientos y mensajes en su propio fichero;
  - compañía por ramo;
  - informes por mes.


**Prompt 32** (notas y paneles partidos, cartera de ejemplo como simiente base, Claude Code):

```
En la Propuesta de optimizacion :
- se aceptan 3.1 , 3.2 , 3.3 , 3.5 ,3.6 ,3.7 , 3.8, 3.9
- en la opcion 3.4 además ,implementar una vista por compañía, útil para la conciliación con la liquidación.
- la 3.10 se descarta

Hacer una regeneracion completa de todos los canales, aumentando el volumen global de informacion al menos tres años (2024-2026 ) 100 clientes , 400 polizas , recibos y siniestros , y dejarlo como simiente base
```

*Resultado:* [ADR 0009](docs/adr/0009-notas-partidas.md):

- Migración `000015`: `documento.parte`, para que un agregado tenga notas parciales. El publicador escribe y retira las partes.
- Vault:
  - recibos en `Recibos/<año>/`, con una nota por ejercicio; la póliza lleva los recibos por cobrar, el último ejercicio y un resumen;
  - siniestro con una nota por movimiento (`Movimientos/`) y por mensaje (`Tramitación/`);
  - compañía en su carpeta, con una nota por ramo;
  - vistas nuevas en Vencimientos y Recibos pendientes, esta con la vista «Por compañía» para la conciliación;
  - `bootstrap-vault` pone al día los paneles fijos sin editar.
- Markdown puro:
  - sin fecha en los paneles (`Paneles/Actualización.md`);
  - vencimientos, pendientes, devueltos e informes por mes, siniestros abiertos por año y pendientes por compañía;
  - índices DGSFP de ejercicios;
  - la portada lista los 20 últimos informes.
- Wiki IA: los mismos cortes (recibos por ejercicio, compañía por ramo, resúmenes por mes o año y por compañía) y `AGENTS.md` al día.
- Métrica `bytes_escritos` y `bytes_subidos` en los registros.
- Cartera de ejemplo determinista como simiente base: 100 tomadores, 400 pólizas, 1.982 recibos 2024-2026, 102 siniestros y 61 mensajes en 27 ficheros validados con los XSD.
- Revisión adversarial: nombres de movimiento y mensaje únicos entre compañías, `actualizado` de póliza con todos sus recibos y orden de mensajes determinista.

Seguimiento, para regenerar el stack desde cero:

```
fuerza el stop de los contenedores , recrealos de nuevo y lanza la recarga de los ficheros
```

```
sí, borra los volúmenes y recarga desde cero
```

```
fuerza la parada de todos los procesos , quiero que borres los volumenes y que regeneres de cero el Nextcloud de forma que tambien este vacio
```

*Resultado:*

- Stack recreado con todos los volúmenes borrados, Nextcloud incluido, y los 27 ficheros procesados: 115 clientes, 400 pólizas, 1.982 recibos y 102 siniestros.
- Primera réplica en el Nextcloud vacío, sin fallos: `obsidian` 4.024 ficheros (9,5 MB), `markdown` 4.098 (13,8 MB) e `ia_local` 1.680 (2,2 MB).
- Una segunda exportación sin cambios escribe 0 bytes. Las cifras están en [markdown-puro.md](docs/markdown-puro.md#5-qué-ficheros-cambian-en-cada-pasada).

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
