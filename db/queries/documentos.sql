-- name: UpsertDocumento :one
-- nc_file_id es estable en Nextcloud aunque el fichero se mueva.
INSERT INTO documento (
    cliente_id, poliza_id, siniestro_id, tipo, nc_file_id, nc_path, sha256, generado
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (nc_file_id) DO UPDATE
    SET nc_path = EXCLUDED.nc_path,
        sha256  = EXCLUDED.sha256
RETURNING *;

-- name: GetDocumentoByNCFileID :one
SELECT * FROM documento
WHERE nc_file_id = $1;

-- name: ListDocumentosCliente :many
SELECT * FROM documento
WHERE cliente_id = $1
ORDER BY creado_en DESC;

-- name: AddDocumentoEtiqueta :exec
INSERT INTO documento_etiqueta (documento_id, etiqueta_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: RemoveDocumentoEtiqueta :exec
DELETE FROM documento_etiqueta
WHERE documento_id = $1 AND etiqueta_id = $2;

-- name: ListEtiquetasDocumento :many
SELECT e.*
FROM etiqueta e
JOIN documento_etiqueta de ON de.etiqueta_id = e.id
WHERE de.documento_id = $1
ORDER BY e.categoria, e.nombre;
