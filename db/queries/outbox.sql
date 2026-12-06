-- name: EnqueueOutbox :one
-- Debe ejecutarse en la misma transacción que el cambio de negocio.
INSERT INTO outbox (agregado, agregado_id, evento)
VALUES ($1, $2, $3)
RETURNING *;

-- name: ClaimOutbox :many
-- El worker reclama un lote de eventos pendientes dentro de una transacción.
-- SKIP LOCKED permite varios workers en paralelo sin bloquearse.
SELECT * FROM outbox
WHERE publicado_en IS NULL
  AND siguiente_intento_en <= now()
ORDER BY siguiente_intento_en, id
LIMIT $1
FOR UPDATE SKIP LOCKED;

-- name: MarkOutboxPublicado :exec
UPDATE outbox
SET publicado_en = now(),
    ultimo_error = NULL
WHERE id = $1;

-- name: MarkOutboxFallido :exec
-- Backoff exponencial: 10 s · 2^intentos, con un máximo de 1 hora.
UPDATE outbox
SET intentos             = intentos + 1,
    ultimo_error         = $2,
    siguiente_intento_en = now() + make_interval(secs => least(3600, 10 * power(2, intentos)))
WHERE id = $1;
