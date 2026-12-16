// Package render genera las notas del vault de Obsidian (ADR 0002): sus
// nombres, rutas, etiquetas y contenido Markdown, a partir de las plantillas
// de plantillas/ y de los ficheros fijos de estaticos/ (bootstrap-vault).
//
// Los nombres de nota son únicos en todo el vault y ya van saneados, de modo
// que el wikilink [[nombre]] y el fichero nombre.md coinciden siempre
// (docs/obsidian-vault.md, secciones 1 y 2).
package render
