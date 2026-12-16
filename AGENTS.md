# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Qué es este repo

CorreduCloud: repositorio unificado multicompañía para corredurías de seguros, alimentado con ficheros EIAC y publicado como un vault de Obsidian.

Los ficheros EIAC se obtienen desde https://www.cimaseg.es/mundo-eiac/ 


## Reglas de proceso
- Antes de tocar código: crear una rama nueva (`git checkout -b feat/<slug>`). Nunca commitear directo en `main`/`s1/start`.
- Al cerrar la tarea: usar la skill `/commit`, luego `gh pr create` con una descripción completa de los cambios en el cuerpo del PR.
- Después de abrir el PR: usar el subagente `adversarial-reviewer` sobre él, antes de darlo por terminado.
- No repitas ese resumen en el chat: la sesión se va a perder, el PR no. Responde solo con la URL del PR.

- Los prompts que se lancen se deben de recoger en el fichero prompts.md