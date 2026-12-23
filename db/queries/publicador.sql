-- Consultas del publicador del vault de Obsidian (PENDIENTES 3.7).

-- name: GetPolizaVault :one
SELECT sqlc.embed(p),
       c.codigo_dgs AS compania_dgs, c.nombre AS compania_nombre, c.etiqueta AS compania_etiqueta,
       r.codigo AS ramo_codigo, r.nombre AS ramo_nombre, r.etiqueta AS ramo_etiqueta, r.datos_salud
FROM poliza p
JOIN compania c ON c.id = p.compania_id
JOIN ramo     r ON r.id = p.ramo_id
WHERE p.id = $1;

-- name: ListIntervinientesVault :many
SELECT pi.rol, sqlc.embed(c)
FROM poliza_interviniente pi
JOIN cliente c ON c.id = pi.cliente_id
WHERE pi.poliza_id = $1
ORDER BY CASE pi.rol WHEN 'TOMADOR' THEN 1 WHEN 'ASEGURADO' THEN 2
                     WHEN 'CONDUCTOR' THEN 3 ELSE 4 END,
         c.documento;

-- name: ListRolesCliente :many
-- Pólizas en las que participa un cliente, con sus roles.
SELECT pi.poliza_id, array_agg(pi.rol ORDER BY pi.rol)::text[] AS roles
FROM poliza_interviniente pi
WHERE pi.cliente_id = $1
GROUP BY pi.poliza_id;

-- name: ListRecibosPendientesTomador :many
SELECT r.*
FROM recibo r
JOIN poliza_interviniente pi ON pi.poliza_id = r.poliza_id AND pi.rol = 'TOMADOR'
WHERE pi.cliente_id = $1
  AND r.estado IN ('PENDIENTE', 'DEVUELTO')
ORDER BY r.fecha_vencimiento NULLS LAST, r.fecha_efecto, r.numero_recibo;

-- name: ListSiniestrosAbiertosTomador :many
SELECT s.*
FROM siniestro s
JOIN poliza_interviniente pi ON pi.poliza_id = s.poliza_id AND pi.rol = 'TOMADOR'
WHERE pi.cliente_id = $1
  AND s.estado IN ('ABIERTO', 'EN_TRAMITE')
ORDER BY s.fecha_ocurrencia, s.numero_siniestro;

-- name: ListSiniestrosPoliza :many
SELECT * FROM siniestro
WHERE poliza_id = $1
ORDER BY fecha_ocurrencia DESC, numero_siniestro;

-- name: ListAdjuntosSiniestro :many
-- Adjuntos de los mensajes de un siniestro (copiados por la ingesta).
SELECT * FROM documento
WHERE siniestro_id = $1
  AND nota_siniestro_id IS NOT NULL
ORDER BY vault_path;

-- name: GetNotaAgregado :one
-- Nota que el publicador generó para un agregado ('' la principal, o una
-- parte: 'recibos/2026', 'ramo/2101'…).
SELECT * FROM documento
WHERE agregado = $1 AND agregado_id = $2 AND parte = $3;

-- name: ListPartesAgregado :many
-- Notas parciales publicadas de un agregado (sin la principal).
SELECT parte, vault_path, sha256 FROM documento
WHERE agregado = $1 AND agregado_id = $2 AND parte <> ''
ORDER BY parte;

-- name: UpsertNotaAgregado :one
INSERT INTO documento (
    cliente_id, poliza_id, siniestro_id, tipo, vault_path, sha256, generado,
    agregado, agregado_id, parte
) VALUES ($1, $2, $3, $4, $5, $6, true, $7, $8, $9)
ON CONFLICT (agregado, agregado_id, parte) WHERE agregado IS NOT NULL DO UPDATE
    SET cliente_id   = EXCLUDED.cliente_id,
        poliza_id    = EXCLUDED.poliza_id,
        siniestro_id = EXCLUDED.siniestro_id,
        tipo         = EXCLUDED.tipo,
        vault_path   = EXCLUDED.vault_path,
        sha256       = EXCLUDED.sha256
RETURNING id;

-- name: DeleteNotaAgregado :exec
DELETE FROM documento
WHERE agregado = $1 AND agregado_id = $2 AND parte = $3;

-- name: DeleteEtiquetasDocumento :exec
DELETE FROM documento_etiqueta
WHERE documento_id = $1;

-- name: InsertEtiquetaSiFalta :exec
INSERT INTO etiqueta (nombre, categoria)
VALUES ($1, $2)
ON CONFLICT (nombre) DO NOTHING;

-- name: SetEtiquetasDocumento :exec
-- Sustituye las etiquetas de un documento por las de la lista (deben existir).
INSERT INTO documento_etiqueta (documento_id, etiqueta_id)
SELECT sqlc.arg(documento_id)::uuid, e.id
FROM etiqueta e
WHERE e.nombre = ANY (sqlc.arg(nombres)::text[])
ON CONFLICT DO NOTHING;

-- name: MoverCarpetasPoliza :exec
-- Carpetas de póliza bajo una carpeta que se ha movido en el vault.
UPDATE poliza
SET vault_carpeta = sqlc.arg(carpeta_nueva)::text || substr(vault_carpeta, length(sqlc.arg(carpeta_antigua)::text) + 1)
WHERE starts_with(vault_carpeta, sqlc.arg(carpeta_antigua)::text || '/');

-- name: MoverCarpetasSiniestro :exec
UPDATE siniestro
SET vault_carpeta = sqlc.arg(carpeta_nueva)::text || substr(vault_carpeta, length(sqlc.arg(carpeta_antigua)::text) + 1)
WHERE starts_with(vault_carpeta, sqlc.arg(carpeta_antigua)::text || '/');

-- name: EncolarDependientesCliente :exec
-- Al renombrar la carpeta de un cliente, regenera las notas que lo enlazan:
-- sus pólizas y los recibos y siniestros de las que es tomador.
INSERT INTO outbox (agregado, agregado_id, evento)
SELECT 'POLIZA', d.poliza_id, 'UPSERT'
FROM (SELECT DISTINCT pi.poliza_id FROM poliza_interviniente pi WHERE pi.cliente_id = $1) d
UNION ALL
SELECT 'RECIBO', r.id, 'UPSERT'
FROM recibo r
JOIN poliza_interviniente pi ON pi.poliza_id = r.poliza_id AND pi.rol = 'TOMADOR'
WHERE pi.cliente_id = $1
UNION ALL
SELECT 'SINIESTRO', s.id, 'UPSERT'
FROM siniestro s
JOIN poliza_interviniente pi ON pi.poliza_id = s.poliza_id AND pi.rol = 'TOMADOR'
WHERE pi.cliente_id = $1;

-- name: EncolarDependientesPoliza :exec
-- Al renombrar o mover la carpeta de una póliza, regenera sus recibos y
-- siniestros (las fichas de los intervinientes las regenera la propia póliza).
INSERT INTO outbox (agregado, agregado_id, evento)
SELECT 'RECIBO', r.id, 'UPSERT' FROM recibo r WHERE r.poliza_id = $1
UNION ALL
SELECT 'SINIESTRO', s.id, 'UPSERT' FROM siniestro s WHERE s.poliza_id = $1;

-- name: GetCompaniaVault :one
SELECT * FROM compania WHERE id = $1;

-- name: ListPolizasCompania :many
-- Pólizas de una compañía con su ramo y su tomador (el primero por
-- documento, si hubiera varios), en una sola consulta, para su nota de
-- desglose por ramos.
SELECT DISTINCT ON (p.numero_poliza, p.certificado, p.id)
       sqlc.embed(p), r.codigo AS ramo_codigo, r.nombre AS ramo_nombre, r.etiqueta AS ramo_etiqueta,
       r.datos_salud, sqlc.embed(t)
FROM poliza p
JOIN ramo r ON r.id = p.ramo_id
JOIN poliza_interviniente pi ON pi.poliza_id = p.id AND pi.rol = 'TOMADOR'
JOIN cliente t ON t.id = pi.cliente_id
WHERE p.compania_id = $1
ORDER BY p.numero_poliza, p.certificado NULLS FIRST, p.id, t.documento;
