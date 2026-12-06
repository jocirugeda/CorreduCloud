# Integración con Nextcloud: necesidades de información

Información que hace falta reunir antes de implementar el **publicador** (PENDIENTES 3.7, ticket CC-21), el **ingestor** desde `/_EIAC/Entrada` y el subcomando `bootstrap-nextcloud`.

**Modelo de integración** ([ADR 0001](adr/0001-almacenamiento-gcs-externo.md)): el back-end escribe los ficheros en **buckets de Google Cloud Storage**, que Nextcloud monta como **almacenamiento externo**. El back-end no envía ficheros a Nextcloud: tras escribir, pide un **refresco de la caché por cada directorio tocado**. Contactos, calendarios y etiquetas siguen yendo por las APIs de Nextcloud.

Cada necesidad indica para qué se usa, quién debería aportarla y la propuesta por defecto que se aplicará si nadie dice lo contrario. Marca cada fila con ✅ al cerrarla y anota el valor acordado.

**Quién la aporta:**
- **Sistemas:** quien administra el servidor Nextcloud.
- **Negocio:** dirección o responsables de la correduría.
- **Desarrollo:** el equipo de CorreduCloud, con una prueba sobre una instancia real.
- **DPD:** el delegado de protección de datos.

---

## 0. Conflictos y bloqueos detectados

Hay que resolverlos primero, porque condicionan el resto.

| # | Tema | Detalle | Propuesta |
|---|---|---|---|
| 0.1 | **Versión de Nextcloud** | La app [Markdown Wiki](https://github.com/JoaoMSacramento/markdown-wiki) declara compatibilidad solo con **Nextcloud 31 a 34**; el README pedía "30+" y los tests usaban `nextcloud:30`. | **Nextcloud 31 o superior** (ya aplicado en el README); confirmar con Sistemas la versión del servidor. |
| 0.2 | **Acceso restringido a datos de salud** | Los ramos con `datos_salud = true` (vida, enfermedad, accidentes) deben limitar el acceso a sus documentos (RGPD art. 9). Con almacenamiento externo **no hay ACL por subcarpeta**: un montaje se asigna entero a usuarios o grupos. La única forma de restringir es un **bucket y montaje propios** para esas pólizas (p. ej. `/Clientes_Salud/{cliente}/…`). Así la ficha del cliente enlaza a una rama que no todos ven, y esa rama queda fuera del *Wiki Root*. | Bucket y montaje de salud asignados solo al grupo autorizado; la ficha enlaza por ruta relativa (`../../Clientes_Salud/…`), y quien no tiene acceso ve un enlace roto. Confirmar con el DPD (ver 4.3). |
| 0.3 | **Widgets del Dashboard** | El README describe los widgets "Vencimientos próximos", "Recibos pendientes" y "Siniestros abiertos". Nextcloud no los ofrece: requieren desarrollar una app de Nextcloud (PHP + JS) o recurrir a una alternativa. | Para el MVP, sustituirlos por páginas Markdown índice (`_Vencimientos.md`, `_Recibos_pendientes.md`…) en la wiki y por los calendarios compartidos. Valorar la app propia más adelante. |
| 0.4 | **Comportamiento no documentado de Markdown Wiki** | Su README no documenta páginas índice de carpeta (`README.md`, `index.md`), orden de páginas, *front matter*, enlaces a imágenes o adjuntos, ni el tratamiento de espacios y tildes en los enlaces. | Prueba de concepto sobre una instancia 31+ (ver sección 3) antes de escribir las plantillas. |
| 0.5 | **Refresco de la caché de Nextcloud** | Nextcloud no tiene API REST para reescanear una ruta: se hace con `occ files:scan --path … --shallow`, que se ejecuta en el servidor de Nextcloud. | **Agente de refresco** mínimo en el VPS 1 (token + lista blanca de IP; solo admite `files:scan --shallow` sobre los montajes de CorreduCloud), o una app de Nextcloud propia con endpoint OCS. Decidir con Sistemas (ver sección 10). |
| 0.6 | **Renombrados y `fileid`** | Si el back-end renombra objetos directamente en GCS, Nextcloud ve un borrado y un alta: cambia el `fileid` y se pierden etiquetas, comentarios y comparticiones. | Renombrar siempre por WebDAV `MOVE` a través de Nextcloud. En GCS el back-end solo crea y sobrescribe en la misma ruta. |

---

## 1. Servidor y acceso

| # | Necesidad | Para qué | Quién | Propuesta por defecto |
|---|---|---|---|---|
| 1.1 | URL pública de Nextcloud (`NC_URL`) y certificado TLS | Configuración del back-end y enlaces absolutos en vCards y eventos | Sistemas | Dominio propio con TLS de Nextcloud AIO |
| 1.2 | Versión exacta de Nextcloud e imagen (AIO, Docker oficial, hosting gestionado) | Compatibilidad de apps y de las APIs WebDAV, OCS, CardDAV y CalDAV; imagen de CI equivalente | Sistemas | Nextcloud AIO, versión 31+ (ver 0.1) |
| 1.3 | Usuario técnico `svc-correducloud` y su **app password** (`NC_APP_PASSWORD`) | Autenticación del back-end | Sistemas | Usuario sin 2FA interactiva, con app password revocable y sin acceso a la interfaz web |
| 1.4 | Permisos del usuario técnico | Mínimo privilegio: ver los montajes (para `MOVE` y etiquetas), gestionar etiquetas y la libreta y los calendarios compartidos. Ya no sube ficheros | Sistemas | Sin rol de administrador. Crear los montajes y las etiquetas restringidas una vez en `bootstrap-nextcloud` con un administrador |
| 1.5 | Conectividad del VPS 2 (back-end) al VPS 1 (Nextcloud) | Reglas de cortafuegos e IP de origen | Sistemas | HTTPS 443 desde la IP fija del VPS 2 |
| 1.6 | Límites del servidor: tamaño máximo de subida, *rate limiting*, protección *brute-force*, tiempo de espera de PHP | Dimensionar lotes y reintentos del worker de outbox | Sistemas | Lista blanca de la IP del back-end en *brute-force protection* |
| 1.7 | Cuotas de almacenamiento | Con GCS la capacidad no depende del VPS; ¿se aplica alguna cuota a los montajes? | Sistemas | Sin cuota en los montajes de CorreduCloud; control de coste en GCP (ver 10.6) |
| 1.8 | Versiones y papelera | Nextcloud puede no versionar ni enviar a la papelera los ficheros de un almacenamiento externo | Sistemas / Negocio | Versionado de objetos y retención en el bucket; verificar el comportamiento de Nextcloud en la prueba de concepto. El back-end solo escribe si cambia el hash |
| 1.9 | Acceso de `occ` para el agente de refresco: usuario del sistema, contenedor AIO, ruta de `occ` | Ejecutar `files:scan` desde el agente | Sistemas | Agente en el mismo host, con `docker exec` al contenedor de Nextcloud |

## 2. Apps de Nextcloud

| # | App | Para qué | Pregunta | Propuesta por defecto |
|---|---|---|---|---|
| 2.1 | **Markdown Wiki** | Navegar el árbol de fichas como una wiki (README 0.3) | ¿Instalable desde la App Store en la versión elegida? ¿Quién elige el *Wiki Root*: cada usuario o se fija para todos? | Instalar desde la App Store; *Wiki Root* = `/Clientes` (ver 3.1) |
| 2.2 | **External storage support** | Montar los buckets de GCS (tipo Amazon S3 contra la API compatible de GCS, con claves HMAC) | ¿Está habilitada? ¿Se permite a los administradores crear montajes para grupos? | Habilitada; montajes creados por `bootstrap-nextcloud` con `occ files_external:create`, opción "Comprobar cambios: Nunca" |
| 2.2b | Group folders / Team folders | Solo para carpetas que no estén en GCS (si las hay); sus ACL no aplican dentro de un montaje externo | ¿Hace falta? | No necesaria para el árbol de clientes |
| 2.3 | Collaborative tags (*system tags*) | Etiquetas `compañia:*`, `ramo:*`, `estado:*`, `tipo_doc:*` | Viene con Nextcloud; ¿alguna política de etiquetas existente? | Etiquetas visibles y asignables solo por el usuario técnico (ver 5.2) |
| 2.4 | Contacts (CardDAV) | Libreta compartida "Clientes" (F6) | ¿Está instalada? | Sí |
| 2.5 | Calendar (CalDAV) | Calendarios "Vencimientos" y "Recibos pendientes" (F7) | ¿Está instalada? | Sí |
| 2.6 | Full text search | Búsqueda por contenido de las fichas y documentos (F9) | ¿Se usa? Requiere Elasticsearch u OpenSearch | Fuera del MVP; la búsqueda unificada encuentra carpetas y nombres |
| 2.7 | Mail y Talk | Enlazar comunicaciones desde la ficha (F10) | ¿Se usan en la correduría? ¿Qué identificador estable dan para enlazar un hilo? | Fuera del MVP |
| 2.8 | Nextcloud Office | Ver y editar documentos ofimáticos | ¿Instalado? | No requerido por la integración |

## 3. Árbol de ficheros y wiki Markdown

| # | Necesidad | Para qué | Quién | Propuesta por defecto |
|---|---|---|---|---|
| 3.1 | Punto de montaje del bucket general y del de salud, y *Wiki Root* | Rutas del refresco y raíz de los enlaces relativos | Sistemas / Desarrollo | Bucket general montado en `/Clientes` (*Wiki Root*); bucket de salud en `/Clientes_Salud` |
| 3.2 | Página de inicio de la wiki y de cada carpeta: ¿reconoce Markdown Wiki `README.md` o `index.md` como índice? | Saber si la ficha debe llamarse `00_Ficha_cliente.md` o `README.md` | Desarrollo (prueba) | Mantener `00_Ficha_cliente.md` si no hay convención de índice |
| 3.3 | Formato de los enlaces relativos admitidos: espacios y tildes en las rutas (`%20` o literales), enlaces a carpetas o solo a `.md`, anclas `#` | Plantillas de fichas y saneamiento de nombres | Desarrollo (prueba) | Enlaces a ficheros `.md` con la ruta codificada (`%20`) |
| 3.4 | Orden de las páginas en el árbol de navegación | Que la ficha aparezca la primera y los recibos en orden cronológico | Desarrollo (prueba) | Prefijos numéricos y fechas ISO (`00_`, `2026-01_`) |
| 3.5 | Enlaces a imágenes y adjuntos (PDF de condicionados, DNI) desde las fichas | Enlazar `Documentos/` desde la ficha de la póliza | Desarrollo (prueba) | Enlace relativo al fichero; si la app no lo abre, enlace a la vista de Files |
| 3.6 | Soporte de *front matter* YAML | Guardar metadatos (id interno, fecha de generación) en la ficha | Desarrollo (prueba) | No usarlo; metadatos en un comentario HTML al final |
| 3.7 | Patrón de nombres de carpeta definitivo | Ruta de cliente, póliza (con certificado de colectiva, PENDIENTES 2.2), recibo y siniestro | Negocio | `/Clientes/{NIF} - {APELLIDOS, NOMBRE}/Pólizas/{COMPAÑÍA}-{Nº póliza}[-{certificado}] ({ramo})/` |
| 3.8 | Qué hacer al renombrar un cliente | El `MOVE` se hace por WebDAV a través de Nextcloud (0.6), no en GCS. Los enlaces relativos dentro del cliente siguen valiendo; los índices globales (0.3) y los enlaces a `/Clientes_Salud` hay que regenerarlos | Desarrollo | `MOVE` por WebDAV y regenerar índices y enlaces cruzados |
| 3.9 | Carpetas que el back-end no debe tocar nunca | Documentos subidos por usuarios (criterio de CC-21) | Negocio | `Documentación/` y `Documentos/` dentro de cada cliente o póliza |
| 3.10 | Clientes fusionados (`fusionado_en`) | Qué ve el usuario de la carpeta del cliente absorbido | Negocio | Mover los documentos a la carpeta del cliente destino y dejar una ficha de redirección |

## 4. Usuarios, grupos y permisos

| # | Necesidad | Para qué | Quién | Propuesta por defecto |
|---|---|---|---|---|
| 4.1 | Grupos reales de la correduría y quién pertenece a cada uno | Compartir carpetas, libreta y calendarios | Negocio | `cartera`, `siniestros` y `gerencia` (README 2.5) |
| 4.2 | Matriz de permisos por grupo: lectura o escritura sobre `Clientes`, `/_EIAC/Entrada`, `/_EIAC/Informes`, libreta y calendarios | Configurar `bootstrap-nextcloud` | Negocio | Todos leen `Clientes`; `cartera` escribe en `Documentación/`; solo `gerencia` y administradores ven `/_EIAC` |
| 4.3 | Modelo de acceso a los **datos de salud** (0.2): bucket y montaje separados o ninguna restricción adicional | RGPD art. 9; condiciona el árbol y los buckets | DPD / Negocio | Bucket y montaje propios para los ramos `datos_salud`, asignados solo al grupo autorizado |
| 4.6 | Usuarios: ¿pueden escribir en los montajes (subir a `Documentación/`)? La opción de solo lectura de un montaje es para todo el montaje | Proteger las fichas generadas sin impedir subir documentos | Negocio | Montajes de lectura y escritura; las fichas llevan el aviso "no editar" y se regeneran desde la BD |
| 4.4 | Política de compartición externa (enlaces públicos a clientes) | Evitar fugas de datos personales | DPD | Prohibidos en `Clientes` |
| 4.5 | Autenticación de los usuarios finales: SSO u OIDC, 2FA obligatoria | Documentar el acceso; no afecta al back-end | Sistemas | 2FA obligatoria (README 2.5) |

## 5. Etiquetas colaborativas

| # | Necesidad | Para qué | Quién | Propuesta por defecto |
|---|---|---|---|---|
| 5.1 | Lista definitiva de etiquetas: compañía, ramo (agrupaciones comerciales), estado, año y tipo de documento | `bootstrap-nextcloud` las crea y guarda `nc_tag_id` | Negocio | La de `db/seed/03_etiquetas.sql`, más `anio:AAAA` |
| 5.2 | Visibilidad de las etiquetas: visibles, restringidas (solo administradores asignan) o invisibles | Impedir que los usuarios alteren las etiquetas que mantiene el back-end | Negocio / Sistemas | Restringidas para `compañia:*`, `ramo:*` y `estado:*`; visibles y asignables para `tipo_doc:*` |
| 5.3 | ¿Admite el nombre de etiqueta tildes, `ñ` y `:`? | Las etiquetas actuales son `compañia:MAPFRE`, `ramo:auto`… | Desarrollo (prueba) | Mantener el formato actual si funciona |
| 5.4 | ¿Se etiquetan las carpetas o solo los ficheros? | Filtrar por etiqueta en *Files → Etiquetas* | Negocio | Etiquetar la ficha (`.md`) y los documentos, no las carpetas |

## 6. Contactos (CardDAV)

| # | Necesidad | Para qué | Quién | Propuesta por defecto |
|---|---|---|---|---|
| 6.1 | Propietario y nombre de la libreta "Clientes", y con qué grupos se comparte (lectura o escritura) | Crear y compartir la libreta | Negocio | Propiedad del usuario técnico, compartida solo en lectura con todos los grupos |
| 6.2 | Campos de la vCard: nombre, documento, contactos (todos o solo el principal), dirección, enlace a la carpeta | Plantilla de vCard | Negocio | Todos los contactos con `PREF` en el principal; `URL` a la carpeta; documento en `NOTE` |
| 6.3 | ¿Se publican también asegurados, conductores y beneficiarios, o solo tomadores? | Volumen de la libreta y RGPD | Negocio / DPD | Solo clientes con alguna póliza como tomador |
| 6.4 | Ediciones manuales de los usuarios en la libreta | Evitar que el back-end las pise o que se pierdan | Negocio | Libreta de solo lectura; los cambios se hacen en origen |

## 7. Calendarios (CalDAV)

| # | Necesidad | Para qué | Quién | Propuesta por defecto |
|---|---|---|---|---|
| 7.1 | Calendarios, propietario y compartición | Crear "Vencimientos" y "Recibos pendientes" | Negocio | Propiedad del usuario técnico, compartidos en lectura con `cartera` y `gerencia` |
| 7.2 | Avisos previos de los vencimientos | `VALARM` de cada evento | Negocio | 60, 30 y 15 días antes (README F7) |
| 7.3 | Qué estados de recibo generan evento | Volumen del calendario | Negocio | `PENDIENTE` y `DEVUELTO` |
| 7.4 | Contenido del evento: título, descripción, enlace a la ficha | Plantilla del `VEVENT` | Negocio | `Vence {COMPAÑÍA} {nº póliza} – {cliente}`, con enlace a la ficha de la póliza |
| 7.5 | Zona horaria y tipo de evento | Fechas correctas en el cliente | Desarrollo | Eventos de día completo; `Europe/Madrid` |

## 8. Ingesta desde Nextcloud

| # | Necesidad | Para qué | Quién | Propuesta por defecto |
|---|---|---|---|---|
| 8.1 | Ruta de entrada y de procesados | El ingestor lee la entrada y mueve los ficheros tratados | Negocio | `/_EIAC/Entrada`, `/_EIAC/Procesados/{AAAA-MM}`, `/_EIAC/Rechazados`, en un bucket `eiac` montado en Nextcloud |
| 8.2 | Cómo detecta el back-end ficheros nuevos | Latencia frente a carga | Sistemas / Desarrollo | Si la entrada es un bucket, notificaciones de GCS por Pub/Sub; si no, sondeo `PROPFIND` cada 5 minutos |
| 8.3 | Origen de los ficheros: subida manual, sincronización de escritorio o SFTP de las compañías | Detectar ficheros a medio subir (ignorar `.part` y esperar a que el tamaño sea estable) | Negocio / Sistemas | Subida manual a la carpeta |
| 8.4 | Destino y formato de los informes de ingesta | `/_EIAC/Informes/{fecha}_{fichero}.md` (HU1) | Negocio | Igual que en HU1, también navegable en la wiki |
| 8.5 | Retención de los ficheros EIAC originales | RGPD y espacio | DPD | 5 años en `Procesados` y después borrado |

## 9. Entorno de pruebas

| # | Necesidad | Para qué | Quién | Propuesta por defecto |
|---|---|---|---|---|
| 9.1 | Instancia de *staging* o acceso a un Nextcloud de pruebas con las mismas apps y versión | Prueba de concepto de la sección 3, del ADR 0001 y test E2E | Sistemas | Contenedor `nextcloud:31` local (`deploy/docker-compose.dev.yml`) más un *staging* en el VPS 1 |
| 9.4 | Bucket de pruebas para CI y desarrollo: emulador compatible con la API S3 de Nextcloud y con el SDK de GCS, o bucket real de desarrollo | Tests de integración sin tocar producción | Desarrollo | Bucket real `correducloud-dev` con datos sintéticos, salvo que la prueba de concepto encuentre un emulador que sirva a ambos |
| 9.2 | Cómo instalar y configurar las apps de forma automatizada en CI (`occ app:install`, `occ config:app:set`) | Tests de integración reproducibles | Desarrollo | Script de arranque del contenedor con `occ` |
| 9.3 | Datos de prueba anonimizados de una cartera real (opcional) | Validar el volumen del árbol y los calendarios | Negocio / DPD | Usar solo los ficheros sintéticos de `testdata/` |

## 10. Google Cloud Storage

| # | Necesidad | Para qué | Quién | Propuesta por defecto |
|---|---|---|---|---|
| 10.1 | Proyecto de GCP, cuenta de facturación y responsable | Crear los buckets y cuentas de servicio | Negocio / Sistemas | Proyecto `correducloud-prod` (y `-dev`) |
| 10.2 | Región de los buckets | Latencia con el VPS de Nextcloud y RGPD (datos en la UE) | DPD / Sistemas | `europe-southwest1` (Madrid) |
| 10.3 | Buckets y su contenido | Separar zonas de acceso (0.2) y entrada EIAC (8.1) | Desarrollo / DPD | `…-clientes`, `…-clientes-salud`, `…-eiac` |
| 10.4 | Cuenta de servicio del back-end y su clave o *Workload Identity* | Escritura desde el VPS 2 | Sistemas | Rol `roles/storage.objectAdmin` limitado a esos buckets; clave JSON como *Docker secret* |
| 10.5 | Cuenta de servicio y **claves HMAC** para el montaje S3 de Nextcloud | Acceso de Nextcloud a los buckets | Sistemas | Cuenta distinta de la del back-end, con lectura y escritura solo en esos buckets |
| 10.6 | Presupuesto y alertas de coste, sobre todo de **salida de datos** (Nextcloud lee desde fuera de GCP) | Controlar el coste por uso | Negocio | Alerta de presupuesto mensual al 50 / 90 / 100 % |
| 10.7 | Versionado de objetos, retención y ciclo de vida | Sustituir versiones y papelera de Nextcloud (1.8); conservar versiones antiguas un tiempo | Negocio / DPD | Versionado activo; versiones no actuales borradas a los 30 días |
| 10.8 | Cifrado: por defecto de Google o claves propias (CMEK) | Requisitos del DPD para datos de salud | DPD | Por defecto; CMEK para el bucket de salud si el DPD lo exige |
| 10.9 | Contrato de encargado del tratamiento (DPA) con Google y registro de actividades | RGPD | DPD | Aceptar los *Cloud Data Processing Addendum* y actualizar el registro |
| 10.10 | Acceso público y uniformidad de permisos | Impedir que un objeto quede público | Sistemas | *Public access prevention* y *uniform bucket-level access* activados |

---

## Siguiente paso

1. Cerrar la sección 0 (versión, modelo de datos de salud, widgets, agente de refresco y renombrados).
2. Hacer la prueba de concepto en un Nextcloud 31+ con un bucket montado: los puntos abiertos del [ADR 0001](adr/0001-almacenamiento-gcs-externo.md) y los de Markdown Wiki (3.2 a 3.6 y 5.3). Anotar aquí los resultados.
3. Con las secciones 1 a 10 cerradas, detallar el ticket CC-21 y el subcomando `bootstrap-nextcloud`.
