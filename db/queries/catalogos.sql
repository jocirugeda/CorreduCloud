-- name: GetCompaniaByCodigoDGS :one
SELECT * FROM compania
WHERE codigo_dgs = $1;

-- name: ListCompaniasActivas :many
SELECT * FROM compania
WHERE activa
ORDER BY nombre;

-- name: GetRamoByCodigo :one
SELECT * FROM ramo
WHERE codigo = $1;

-- name: ListRamos :many
SELECT * FROM ramo
ORDER BY codigo;

-- name: ListEtiquetas :many
SELECT * FROM etiqueta
ORDER BY categoria, nombre;

-- name: GetEtiquetaByNombre :one
SELECT * FROM etiqueta
WHERE nombre = $1;

-- name: UpsertEtiqueta :one
INSERT INTO etiqueta (nombre, categoria)
VALUES ($1, $2)
ON CONFLICT (nombre) DO UPDATE
    SET categoria = EXCLUDED.categoria
RETURNING *;

-- name: SetEtiquetaNCTagID :exec
UPDATE etiqueta
SET nc_tag_id = $2
WHERE id = $1;
