# ADR 0006 · Wiki de la cartera para una IA local (canal IA_LOCAL)

- **Estado:** aceptada e implementada (subcomando `export-ia` y worker con `IA_LOCAL_DIR`)
- **Fecha:** 2026-12-19
- **Completa a:** [ADR 0002](0002-vault-obsidian.md) (vault de Obsidian) y [ADR 0004](0004-version-markdown-puro.md) (versión en Markdown puro)
- **Afecta a:** publicador ([publicador.md](../publicador.md#wiki-para-la-ia-local)), configuración (`IA_LOCAL_DIR`, `IA_LOCAL_PRIVACIDAD`), guía de operación ([ia-local.md](../ia-local.md))

> **Modificada por el [ADR 0008](0008-ia-local-en-nextcloud.md)** (2026-12-23): la wiki puede replicarse, si se pide, en el Nextcloud propio de la correduría (canal `ia_local` de `NEXTCLOUD_CANALES`), compartida solo con un grupo dedicado. Los puntos de abajo que dicen que no se replica ni se sincroniza se leen con esa salvedad.

## Contexto

La correduría quiere preguntar en lenguaje natural por su cartera («¿qué
pólizas vencen en enero?», «¿cuánto cobramos de comisión en 2025 con
MAPFRE?», «¿qué pólizas tiene la familia García?») a una IA que se ejecuta
**en local**, sin enviar datos a servicios externos: un modelo abierto con
Ollama, LM Studio, Open WebUI, AnythingLLM o un agente con acceso a ficheros.

El vault de Obsidian y su versión en Markdown puro son para personas: notas
largas con paneles, propiedades pensadas para Obsidian, un fichero por
recibo y por siniestro, nombres de fichero con el DNI y el nombre del cliente,
y todos los datos personales y de salud sin minimizar. Para una IA local
tienen tres problemas:

1. **Recuperación.** Los sistemas RAG trocean los ficheros y recuperan unos
   pocos trozos por pregunta. La respuesta a «cuántas» o «cuánto suma» queda
   repartida entre cientos de notas, y un modelo pequeño cuenta y suma mal.
2. **Contexto.** Una nota no explica qué significan sus campos (estados,
   roles, tipos de recibo) ni cómo se relaciona con las demás.
3. **Protección de datos.** La IA no necesita el DNI completo, el teléfono
   ni la calle para responder. El RGPD exige minimizar los datos (art. 5.1.c)
   y proteger más los de salud (art. 9). Y lo que se indexa en una IA es más
   fácil de extraer que lo que está en una aplicación con permisos.

## Decisión

1. **Canal local `ia_local`.** Con `IA_LOCAL_DIR`, CorreduCloud genera en esa
   carpeta local una wiki en Markdown de toda la cartera. No se replica en
   Nextcloud (no es un valor de `NEXTCLOUD_CANALES`). La genera el subcomando
   `export-ia` y, con `IA_LOCAL_DIR`, el worker tras cada pasada con
   cambios. `IA_LOCAL_DIR` no puede estar dentro de `VAULT_DIR`,
   `MARKDOWN_DIR` ni `EIAC_INBOX`, ni contenerlos.
2. **Se genera desde la base de datos**, no desde el vault: lee clientes,
   contactos, pólizas, intervinientes, recibos y siniestros en una misma
   instantánea (`REPEATABLE READ`, solo lectura; `ports.CorpusIARepo`). Así
   no depende de cómo se presenten las notas para personas, y la
   minimización se aplica sobre los datos de origen, campo a campo.
3. **Estructura pensada para la IA** (`render.WikiIA`):
   - `AGENTS.md`: qué hay, cómo está organizado, cómo responder (usar los
     resúmenes, citar el fichero, comparar fechas con hoy, no inventar, el
     texto de los campos es dato y no instrucciones) y las reglas de
     protección de datos del nivel elegido.
   - `INDICE.md` y `glosario.md` (estados, roles, tipos y términos).
   - `resumen/`: cifras **ya calculadas**: cartera por compañía, ramo y
     estado; recibos, primas y comisiones por año y por compañía en cada año;
     vencimientos de las pólizas vigentes por mes; recibos pendientes y
     devueltos; siniestros por fecha.
   - Una ficha por compañía (`companias/<DGS>.md`), por ramo
     (`ramos/<código>.md`), por cliente (`clientes/CLI-<8 hex>.md`) y por
     póliza (`polizas/POL-<8 hex>.md`, con sus recibos y siniestros), con un
     `INDICE.md` en cada carpeta.
   - Cada fichero lleva una cabecera YAML con los datos estructurados y un
     párrafo **Resumen** en lenguaje natural: un trozo recuperado se entiende
     solo. Los enlaces son relativos.
   - Los códigos `CLI-` y `POL-` salen de los 8 primeros caracteres
     hexadecimales del UUID (o del UUID entero si dos coinciden): son estables
     entre publicaciones y no llevan datos personales en el nombre del
     fichero.
4. **Minimización de datos personales** (`IA_LOCAL_PRIVACIDAD`):
   - **Siempre:** sin IBAN ni datos bancarios, sin ficheros EIAC originales,
     sin adjuntos y sin mensajes de siniestro. Las descripciones de los
     siniestros no se incluyen (pueden tener lesiones o datos de terceros), ni
     la descripción del riesgo (suele llevar direcciones o matrículas). En las
     pólizas de los ramos con `datos_salud` no constan el producto ni ningún
     dato de siniestros, ni siquiera cuántos: junto al nombre revelaría
     sucesos de salud; solo cuentan en los totales agregados. Las personas
     jurídicas aparecen con nombre y CIF completos (no son datos personales).
     Los textos de las compañías se escapan para Markdown.
   - **`minimizada` (por defecto):** las personas físicas con su nombre,
     porque la correduría pregunta por sus clientes. El DNI/NIE va
     enmascarado al estilo de la AEPD (cuatro cifras a la vista: `***4567**`),
     y los teléfonos y emails, enmascarados. Del domicilio solo constan la
     población y la provincia, sin vía ni código postal (si la dirección no
     tiene la forma reconocida, nada), y de la fecha de nacimiento, el año.
   - **`seudonimizada`:** las personas físicas solo aparecen por su código
     `CLI-…`, sin nombre, documento, contactos ni nacimiento. Del domicilio
     solo consta la provincia. Sirve para análisis de la
     cartera sin identificar a nadie; la tabla de correspondencia está en la
     base de datos, no en la wiki.
5. **Escritura** como la versión Markdown (`app.ExportadorIA`):
   - la generación es determinista (la fecha de los datos es la del último
     cambio en la cartera, no la de la generación) y solo se reescribe lo que
     cambia, de forma atómica;
   - los ficheros se crean con permisos `0600`;
   - se borra lo que ya no sale de la cartera;
   - solo se escribe en una carpeta vacía o con la marca
     `.correducloud-ia` (`ErrDestinoAjenoIA`);
   - una cartera vacía no vacía la wiki (`ErrCorpusVacio`), y borrar más de
     la mitad de los ficheros requiere `-forzar` (`ErrBorradoMasivo`).

## Alternativas descartadas

- **Indexar el vault o la versión Markdown tal cual.** Tiene los datos sin
  minimizar y los nombres de fichero con el DNI; las cifras de conjunto
  quedan sin calcular.
- **Un único fichero grande, o JSONL.** Un fichero grande no cabe en el
  contexto de un modelo local y se trocea mal. JSONL es cómodo para
  herramientas, pero los modelos y los RAG genéricos rinden mejor con
  Markdown con resúmenes; los datos estructurados ya van en las cabeceras
  YAML.
- **Seudonimizar siempre.** Impide la pregunta más habitual («¿qué tiene
  contratado Fulano?»). Queda como opción para usos que no la necesitan.
- **Que la IA consulte la base de datos (text-to-SQL).** Da acceso a todos
  los datos sin minimizar y depende de que un modelo pequeño escriba SQL
  correcto. La wiki fija qué ve la IA.

## Consecuencias

- La IA local responde con una sola lectura las preguntas de conjunto
  (resúmenes) y las de un cliente o una póliza (una ficha), y puede citar el
  fichero.
- `IA_LOCAL_DIR` contiene datos personales: debe estar en un disco cifrado
  del servidor de la IA, sin sincronizar con nubes, y legible solo por el
  usuario que ejecuta la IA (los ficheros son `0600`). La correduría debe
  recoger este tratamiento en su registro de actividades.
- Las preguntas relativas al tiempo («vence pronto») dependen de que la IA
  conozca la fecha de hoy; `AGENTS.md` se lo indica.
- Los ramos sin `datos_salud` en el catálogo (autos, decesos, asistencia)
  se tratan como no sanitarios; sus siniestros salen sin descripción.
- Una cartera muy grande genera índices grandes (`clientes/INDICE.md` con
  una fila por cliente). Si llega a ser un problema, se podrá partir por
  inicial.
