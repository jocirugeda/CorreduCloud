# Temas pendientes

Lista de lo que queda por decidir, confirmar o implementar tras CC-05 (base de datos) y CC-12 (lector EIAC V06).
Al cerrar un tema, bórralo de esta lista o márcalo con ✅ y la PR que lo resuelve.

Prioridad: **Alta** bloquea el uso con datos reales; **Media** es necesaria para el MVP; **Baja** es una mejora.

## 1. Datos por confirmar con fuentes oficiales

| # | Tema | Dónde | Prioridad |
|---|---|---|---|
| 1.1 | ✅ **Códigos DGS de las compañías semilla.** La semilla se genera ahora desde los datos maestros `xsd/aseguradoras_dgsfp.json` (22 entidades, con CIF). Se corrige ALLIANZ: `C0010` → `C0109` (la semilla renombra la fila existente). *Queda abierto:* el propio JSON se marca como `semilla_provisional`; cuando se publique una versión definitiva del registro, regenerar la semilla. | `db/seed/02_companias.sql` | Alta |
| 1.2 | ✅ **Códigos de ramo.** La semilla carga las 24 claves que emite el lector (`claves_ramo` del XSD, iguales en V06 y V07.1) con su denominación de `xsd/catalogo_ramos_dgs_eiac.json`. La correspondencia `<grupo><nº ramo><modalidad>` está confirmada. Las etiquetas salen de la nueva columna `ramo.etiqueta_nc` (migración `000003`): agrupación comercial para los ramos principales (`ramo:auto`, `ramo:salud`, `ramo:multirriesgo`) y la denominación para el resto (`ramo:vida`…). *Mejora futura:* distinguir HOGAR / COMERCIO_PYME / COMUNIDADES dentro de `ramo:multirriesgo` (el código de ramo no basta; habría que usar la modalidad o el producto de cada compañía). | `db/seed/01_ramos.sql`, `db/seed/03_etiquetas.sql` | Baja |
| 1.3 | ✅ **Significado de las claves EIAC.** Confirmados con las tablas maestras del diccionario EIAC (TIREA / CIMA) los de `SituacionPoliza`, `FraccionPago` y `TipoIdentificacion`; coinciden con la interpretación implementada, sin cambios de código. Tablas completas en [eiac-v06.md](eiac-v06.md#tablas-de-códigos-v06codigosgo). | `internal/adapters/eiac/v06/codigos.go` | Alta |
| 1.4 | ✅ **Pólizas con situación `PR`.** Se decide por cuándo la envía la entidad: si `FechaSituacion` es anterior a `FechaEfectoActual` es *Propuesta* y se omite con un aviso; si es igual o posterior es *Prorrogada* y se carga como VIGENTE con el aviso `POLIZA_PR_PRORROGADA`. Sin fechas, se aplica el significado EIAC (propuesta). Ver [eiac-v06.md](eiac-v06.md#tablas-de-códigos-v06codigosgo). | `codigos.go`, `mapper.go` | Media |
| 1.5 | ✅ **Fracción de pago `EX`** (*Extraordinaria*: suplementos, regularizaciones, extornos, fraccionamientos a medida). Se guarda como la nueva forma de pago `IRREGULAR` (dominio y migración `000004`). | `codigos.go`, `poliza.go` | Baja |
| 1.6 | **`ClasePoliza = PC`** (pre-cartera de colectivas) se registra como movimiento `CARTERA`. Confirmar. | `codigos.go` | Baja |
| 1.7 | **Fecha de efecto de la póliza.** Se usa `FechaEfectoActual` (periodo en curso), no `FechaEfectoInicial`. Confirmar cuál debe mostrarse en la ficha. | `mapper.go` | Media |

## 2. Decisiones de diseño pendientes

| # | Tema | Prioridad |
|---|---|---|
| 2.1 | **`actualizado_en` ante reingestas.** El criterio de CC-05 dice que tras insertar la misma póliza dos veces `actualizado_en` queda "actualizado"; la sección 2.6 del README dice que reingerir un fichero produce 0 cambios. Se ha implementado lo segundo. Alinear el texto del ticket. | Media |
| 2.2 | **Pólizas colectivas.** Los certificados (`IdAplicacion`) de una misma póliza colectiva comparten `IdPoliza`, y la clave `UNIQUE (compania_id, numero_poliza)` los fusionaría en una sola póliza. Decidir el modelo (columna `certificado` en la clave, tabla aparte…). | Alta |
| 2.3 | **Severidad de los documentos inválidos.** Un documento inválido en el tomador descarta la póliza; en asegurados, conductores y beneficiarios solo genera un aviso y la persona se omite. Validar con negocio. | Media |
| 2.4 | **Ficheros con varios tipos de proceso.** Si `DatosProcesos` trae detalles de varios tipos, la cabecera toma el primero. Decidir si se rechazan o se admite un tipo "mixto" (ampliando `fichero_eiac.tipo_mensaje`). | Baja |
| 2.5 | **Tabla `auditoria`.** La sección 2.5 del README la menciona (autor y fecha de cada cambio, RGPD), pero no está en el modelo de datos de la sección 3 ni en las migraciones. | Media |
| 2.6 | **Contacto principal.** El lector entrega los contactos sin marcar cuál es el principal (`contacto_cliente.principal`). Definir la regla (p. ej. el más reciente o el del tomador). | Baja |
| 2.7 | **Unificación de nombres.** HU2: si llega el mismo NIF con un nombre muy distinto, hay que crear un aviso en lugar de sobrescribir. `UpsertCliente` sobrescribe; falta la regla en el servicio de unificación. | Media |

## 3. Implementación pendiente

| # | Tema | Ticket | Prioridad |
|---|---|---|---|
| 3.1 | **Adaptador de repositorio**: implementar el puerto `Repository` sobre `pgdb`; convertir dominio → BD (`Importe` → `NUMERIC`, buscar compañía por DGS y ramo por código, guardar contactos y movimiento con `origen_fichero_id`). | — | Alta |
| 3.2 | **Caso de uso `IngestFile`**: registrar `fichero_eiac`, elegir lector con `Supports`, persistir los registros e incidencias, actualizar el estado y encolar en la outbox. | — | Alta |
| 3.3 | **Validador XSD** previo al lector (`xmllint` o `libxml2`). | — | Alta |
| 3.4 | Lector V06 de **recibos**. | CC-13 | Alta |
| 3.5 | Lector V06 de **siniestros**. | CC-14 | Alta |
| 3.6 | Lector **V07.1** (cabecera ya soportada en `DetectHeader`). | CC-15 | Alta |
| 3.7 | **Publicador Nextcloud** (WebDAV, OCS, CardDAV, CalDAV), plantillas de fichas y worker de outbox. | CC-21 | Alta |
| 3.8 | **Subcomandos** de `cmd/correducloud` (`serve`, `worker`, `bootstrap-nextcloud`, `reprocess`): solo existen como stub. | — | Media |
| 3.9 | **API REST** y `api/openapi.yaml` (vacío; el contrato está en la sección 4 del README). | — | Media |
| 3.10 | **Límite de tamaño de fichero** en la ingesta (sección 2.5 del README); el lector no lo aplica. | — | Media |
| 3.11 | **Exportación y supresión de datos de un cliente** (RGPD). | — | Media |

## 4. Infraestructura, CI y calidad

| # | Tema | Prioridad |
|---|---|---|
| 4.1 | **CI en GitHub Actions**: `gofmt`, `make lint`, `go test -race`, `govulncheck`, `gitleaks`, migraciones up/down y `sqlc-vet`. | Alta |
| 4.2 | **Tests de integración con `testcontainers-go`** (como indica el README), en lugar de depender de `TEST_DB_DSN`. | Media |
| 4.3 | **Entorno de desarrollo completo**: `deploy/docker-compose.dev.yml` solo levanta PostgreSQL; faltan Nextcloud, Redis y el back-end. | Media |
| 4.4 | **Dockerfile** del back-end (imagen *distroless* multi-arch). | Media |
| 4.5 | **`.golangci.yml`**: ahora se usan los linters por defecto de golangci-lint v2.15.0. | Baja |
| 4.6 | **`make fetch-xsd`** solo muestra instrucciones; los XSD y ejemplos oficiales se copian a mano en `xsd/` (excluidos de git). | Baja |
| 4.7 | **Corpus de fuzzing**: ejecutar `FuzzEIACDecoder` periódicamente (p. ej. en un job nocturno). | Baja |

## 5. Documentación y entrega

| # | Tema | Prioridad |
|---|---|---|
| 5.1 | **README**: actualizar el ticket CC-12 (las fechas EIAC son `xs:dateTime`, no `AAAAMMDD`; los tipos del puerto están en `ports`, no en `eiac`; los importes usan `domain.Importe` en céntimos) y la sección 2.3, que cita `readme.md` en minúsculas. | Media |
| 5.2 | **README §7 Pull Requests**: sustituir el plan por las PR reales (PR #1 de CC-05 y la de CC-12). | Media |
| 5.3 | **`prompts.md`**: completar las secciones vacías (los prompts de CC-05, CC-12, documentación y PR ya están). | Baja |
| 5.4 | **PR #1 (CC-05)** abierta pendiente de revisión. CC-12 está en la rama `feat/cc-12-eiac-v06`, creada encima de la de CC-05: al fusionar la #1 hay que rebasarla sobre `main`. | Alta |
| 5.5 | **Capturas o vídeo** del MVP en la sección 1.3 del README. | Baja |
