-- Canal IA_LOCAL (ADR 0006): lectura en bloque de la cartera para la wiki de
-- la IA local. Se leen en una misma instantánea (REPEATABLE READ).

-- name: ListPolizasIA :many
-- Todas las pólizas con su compañía y su ramo.
SELECT sqlc.embed(p), c.codigo_dgs AS compania_dgs, c.nombre AS compania_nombre,
       r.codigo AS ramo_codigo, r.nombre AS ramo_nombre, r.datos_salud
FROM poliza p
JOIN compania c ON c.id = p.compania_id
JOIN ramo     r ON r.id = p.ramo_id
ORDER BY c.codigo_dgs, p.numero_poliza, p.certificado, p.id;

-- name: ListIntervinientesIA :many
SELECT pi.poliza_id, pi.cliente_id, pi.rol
FROM poliza_interviniente pi
ORDER BY pi.poliza_id, pi.rol, pi.cliente_id;

-- name: ListRecibosIA :many
SELECT *
FROM recibo
ORDER BY poliza_id, fecha_efecto NULLS LAST, numero_recibo, id;

-- name: ListSiniestrosIA :many
SELECT *
FROM siniestro
ORDER BY poliza_id, fecha_ocurrencia NULLS LAST, numero_siniestro, id;
