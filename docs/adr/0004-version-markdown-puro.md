# ADR 0004 · Versión en Markdown puro del vault para Nextcloud

- **Estado:** aceptada e implementada (`correducloud export-markdown`, canal `markdown` de `publish-nextcloud` y del worker)
- **Fecha:** 2026-12-16
- **Completa a:** [ADR 0003](0003-publicacion-nextcloud.md) (réplica del vault en Nextcloud)
- **Afecta a:** publicador ([publicador.md](../publicador.md#versión-en-markdown-puro)), configuración (`MARKDOWN_DIR`, `NEXTCLOUD_MD_DIR`, `NEXTCLOUD_CANALES`), despliegue ([deploy/nextcloud/](../../deploy/nextcloud/README.md))

## Contexto

El ADR 0003 replica el vault tal cual en la carpeta `eiac` de Nextcloud. La app Markdown Wiki solo entiende Markdown estándar con enlaces relativos (`[texto](../otra/nota.md)`). La sintaxis propia de Obsidian se ve como texto y los enlaces no navegan. Esa sintaxis incluye:

- propiedades YAML;
- etiquetas;
- `[[wikilinks]]` por nombre;
- `![[embebidos]]`;
- *callouts* `> [!warning]`;
- paneles Bases.

## Decisión

1. Se genera una **segunda copia del vault en Markdown puro**, en un directorio local propio (`MARKDOWN_DIR`, fuera de `VAULT_DIR`), y se replica en otra carpeta de Nextcloud (`NEXTCLOUD_MD_DIR`, por defecto `markEiac`). El vault de Obsidian no cambia y la réplica de `eiac` sigue igual.
2. La versión Markdown se **deriva del vault**, no de la base de datos: es una transformación de ficheros, sin plantillas ni consultas nuevas, y siempre coincide con lo publicado en Obsidian.
3. Reglas de conversión (`render.MarkdownPuro`):
   - sin propiedades YAML ni etiquetas (los datos de cada nota ya están en su cuerpo);
   - `[[Nota]]`, `[[Nota|alias]]`, `[[Nota#Encabezado]]` y `![[adjunto]]` pasan a enlaces Markdown con la **ruta relativa a la carpeta de la nota**, codificada por segmentos (espacios, paréntesis y tildes). Las imágenes embebidas pasan a `![…](…)`;
   - los enlaces sin destino publicado (notas retiradas) quedan como texto; `[[Panel.base]]` lleva a la nota del panel;
   - los *callouts* pasan a citas con el tipo en negrita (`> **Aviso.** …`);
   - el código (bloques y en línea) no se toca.
4. **Paneles:** cada `.base` se **evalúa** sobre las propiedades de las notas del vault y se publica como una nota `.md` con el mismo nombre (`render.PanelMarkdown`). Cada vista pasa a una tabla Markdown, con estas reglas:
   - **Filtros:** los del panel y los de la vista; se muestran en la nota.
   - **Orden y columnas:** `sort` y `order`.
   - **Agrupación:** con `groupBy`, una tabla de resumen por grupo y una tabla por grupo.
   - **Resúmenes:** `summaries` (`Sum`, `Average`, `Filled`, `Unique`…) en una fila de resumen.
   - **Enlaces:** relativos a cada nota.

   Es una foto a la fecha de la exportación: `today()` es ese día. Una expresión que el evaluador no entiende deja un aviso en la nota y en el log en lugar de datos. `Inicio.md` se sustituye por una portada con índices de paneles, clientes e informes de ingesta (`render.InicioMarkdownPuro`).
5. **Adjuntos** y documentación de usuarios se copian tal cual.
6. En Nextcloud, **la raíz del wiki pasa a ser `markEiac` por defecto** (`CORREDU_NC_WIKI_DIR`), porque es la versión que Markdown Wiki muestra bien. Las dos carpetas se comparten en solo lectura con el grupo de lectores.

```
VAULT_DIR ──(Obsidian)──────────────────► Nextcloud /eiac      (canal obsidian)
    └─ ExportadorMarkdown ──► MARKDOWN_DIR ──► Nextcloud /markEiac  (canal markdown, raíz del wiki)
```

## Cómo funciona

- `app.ExportadorMarkdown` deja `MARKDOWN_DIR` igual que el vault convertido:
  - solo escribe lo que cambia (escritura atómica);
  - borra lo que ya no sale del vault y las carpetas que quedan vacías;
  - resuelve los wikilinks como Obsidian: por nombre, la de la misma carpeta si hay varias.
- **Protecciones:**
  - exige `.obsidian/` en el vault;
  - solo escribe en un directorio vacío o marcado por él mismo (`.correducloud-markdown`), para no vaciar un directorio ajeno;
  - rechaza que `MARKDOWN_DIR` y `VAULT_DIR` estén uno dentro del otro;
  - se detiene ante un borrado masivo en `MARKDOWN_DIR` (salvo con `-forzar`) y compara las rutas también con los enlaces simbólicos resueltos;
  - el replicador exige esa marca para el canal `markdown`;
  - no se aceptan `NEXTCLOUD_DIR` y `NEXTCLOUD_MD_DIR` solapadas, porque cada réplica borraría lo de la otra.
- **Cuándo se genera:**
  - `correducloud export-markdown`;
  - `publish-nextcloud`, canal `markdown`, que primero genera y después replica;
  - el worker con `MARKDOWN_DIR`, tras publicar; con `NEXTCLOUD_URL` también replica.
- **Canales:** con `MARKDOWN_DIR` la versión Markdown se genera siempre; `NEXTCLOUD_CANALES` elige cuáles se replican (`obsidian`, `markdown` o ambos; por defecto `obsidian` y, con `MARKDOWN_DIR`, también `markdown`). `publish-nextcloud -canal` replica solo uno.

## Consecuencias

**Positivas**

- Navegación completa en Markdown Wiki (y en cualquier visor Markdown): enlaces entre cliente, pólizas, recibos y siniestros, y una portada con índices.
- Sin cambios en el vault de Obsidian ni en el publicador; la conversión está aislada y probada con tests unitarios.

**Negativas y riesgos**

| Riesgo | Mitigación |
|---|---|
| Los paneles son tablas estáticas: no se filtran ni reordenan en el wiki, y sus datos son los de la última exportación | Se regeneran en cada publicación (y cada día cambian las fechas relativas). Los paneles interactivos siguen en Obsidian y en la réplica `eiac`. |
| El evaluador de Bases (`render/bases_expr.go`) cubre el subconjunto que usan los paneles y algo más: propiedades, `file.*`, fórmulas, comparaciones, aritmética, fechas (`today()`, `now()`, `date()`, `.year`, ± `"60d"`) y métodos de texto y listas | Lo que no reconoce no se adivina: el panel muestra un aviso y la exportación lo registra. |
| Markdown Wiki 0.1.2 solo navega a enlaces `.md`: los enlaces a adjuntos (PDF) no se abren desde el wiki | El adjunto está en la misma carpeta de Nextcloud y se abre desde la app Archivos. |
| Doble espacio en disco y en Nextcloud | Las notas son pequeñas; los adjuntos se duplican. Se puede replicar solo un canal (`NEXTCLOUD_CANALES`). |
| La raíz del wiki cambia a `markEiac` en las instalaciones nuevas; los lectores que ya tenían `/eiac` la conservan | `CORREDU_NC_WIKI_DIR` la fija; cada usuario puede cambiarla en la app. |
