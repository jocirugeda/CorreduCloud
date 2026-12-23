# CorreduCloud

> [!info] Vault generado por CorreduCloud a partir de la base de datos de la correduría. Las notas de `Clientes/`, `Compañías/` y `_EIAC/` se regeneran solas: no las edites. Los ficheros propios van en las carpetas `Documentación/` de cada cliente y `Documentos/` de cada póliza, que el back-end no toca.

## Paneles

- [[Vencimientos.base|Vencimientos]]: pólizas vigentes que vencen en los próximos 60 días y todas por fecha de vencimiento.
- [[Nueva producción.base|Nueva producción]]: pólizas en su primer año, hasta la primera renovación.
- [[Recibos pendientes.base|Recibos pendientes]]: recibos pendientes de cobro y devueltos, por separado, y por compañía para conciliar con su liquidación.
- [[Siniestros abiertos.base|Siniestros abiertos]]: siniestros abiertos o en trámite.
- [[Clientes.base|Clientes]]: todos los clientes, con email y teléfono.
- [[Compañías.base|Compañías]]: compañías con pólizas en cartera; cada una enlaza a su carpeta de `Compañías/`, con una nota de resumen por ramos y una nota por ramo con sus pólizas.
- [[Informes de ingesta.base|Informes de ingesta]]: ficheros EIAC recibidos y sus incidencias.

## Declaración anual a la DGSFP

Paneles con los datos de cartera que piden los módulos de la declaración anual de mediadores (ejercicio anterior; recibos sin anular). Cada panel tiene vistas para personas físicas (PF) y jurídicas (PJ), agrupadas y con totales de primas y comisiones.

- [[Volumen por entidad.base|Volumen por entidad]] (D_MOD21_VOL_TOTAL_X_ENTIDAD): primas de volumen total y de nueva producción por compañía.
- [[Pólizas por entidad.base|Pólizas por entidad]] (D_MOD21_VOL_TOTAL_X_ENTIDAD): número de pólizas en vigor y de nueva producción por compañía.
- [[Distribución de cartera.base|Distribución de cartera]] (D_MOD21_DISTRIBUCION_CARTERA): Vida y No Vida.
- [[Pólizas colectivas.base|Pólizas colectivas]] (D_MOD21_POLIZAS_COLECTIVAS): colectivas y asegurados por compañía.
- [[Cartera por ramo.base|Cartera por ramo]] (D_MOD22_23_DISTRIBUCION_CARTERA_RAMOS): primas y comisiones por ramo.
- [[Distribución territorial.base|Distribución territorial]] (D_MOD24_DISTRIBUCION_TERRITORIAL_CCAA): por comunidad autónoma del tomador.

Por ejercicio: para cada año con recibos, la carpeta `Paneles/DGSFP/<año>/` tiene los mismos paneles con ese año fijo y una nota índice ("DGSFP 2025", "DGSFP 2024"…).

## Organización de las notas

- Cada póliza tiene sus recibos en `Recibos/<año>/`, con una nota por ejercicio ("Recibos 2026 …") con la tabla y los totales. La nota de la póliza lleva los recibos por cobrar, el último ejercicio y un resumen de los demás.
- Cada siniestro tiene un índice y una nota por objeto EIAC recibido (`Movimientos/`) y por mensaje de tramitación (`Tramitación/`).

## Etiquetas

Las notas llevan etiquetas anidadas: `#compania/…`, `#ramo/…`, `#estado/…`, `#anio/…` y `#tipo_doc/…`. Búscalas en el panel de etiquetas.
