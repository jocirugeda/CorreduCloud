-- name: UpsertDocumento :one
-- vault_path es la ruta del fichero relativa a la raíz del vault de Obsidian.
-- sha256 es el del último contenido escrito: si el fichero en disco no coincide,
-- lo ha editado un usuario.
INSERT INTO documento (
    cliente_id, poliza_id, siniestro_id, tipo, vault_path, sha256, generado
) VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (vault_path) DO UPDATE
    SET sha256 = EXCLUDED.sha256
RETURNING *;

-- name: GetDocumentoByVaultPath :one
SELECT * FROM documento
WHERE vault_path = $1;

-- name: MoverDocumentosCarpeta :execrows
-- Actualiza las rutas de los documentos de una carpeta que se ha renombrado o
-- movido en el vault (p. ej. al cambiar el nombre del cliente).
UPDATE documento
SET vault_path = sqlc.arg(carpeta_nueva)::text || substr(vault_path, length(sqlc.arg(carpeta_antigua)::text) + 1)
WHERE starts_with(vault_path, sqlc.arg(carpeta_antigua)::text || '/');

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

-- name: UpsertDocumentoAdjunto :one
-- Adjunto de un mensaje de siniestro (EIAC V07.1), copiado al vault por la
-- ingesta. Solo devuelve fila si se inserta o cambia algún dato
-- (pgx.ErrNoRows si llega igual que estaba).
INSERT INTO documento (
    siniestro_id, nota_siniestro_id, tipo, vault_path, sha256, generado,
    descripcion, clase_eiac
) VALUES ($1, $2, $3, $4, $5, true, $6, $7)
ON CONFLICT (vault_path) DO UPDATE
    SET siniestro_id      = EXCLUDED.siniestro_id,
        nota_siniestro_id = EXCLUDED.nota_siniestro_id,
        tipo              = EXCLUDED.tipo,
        sha256            = EXCLUDED.sha256,
        descripcion       = EXCLUDED.descripcion,
        clase_eiac        = EXCLUDED.clase_eiac
    WHERE (documento.siniestro_id, documento.nota_siniestro_id, documento.tipo,
           documento.sha256, documento.descripcion, documento.clase_eiac)
          IS DISTINCT FROM
          (EXCLUDED.siniestro_id, EXCLUDED.nota_siniestro_id, EXCLUDED.tipo,
           EXCLUDED.sha256, EXCLUDED.descripcion, EXCLUDED.clase_eiac)
RETURNING id;

-- name: ListDocumentosNotaSiniestro :many
SELECT * FROM documento
WHERE nota_siniestro_id = $1
ORDER BY vault_path;
