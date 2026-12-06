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

**Prompt 2:**

**Prompt 3:**

---

## 2. Arquitectura del Sistema

### **2.1. Diagrama de arquitectura:**

**Prompt 1:** _(incluido en el prompt 1 de la sección 1)_

**Prompt 2:**

**Prompt 3:**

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

**Prompt 2:**

**Prompt 3:**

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

**Prompt 3:**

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

**Prompt 3:**
