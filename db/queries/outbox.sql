-- name: EnqueueOutbox :one
-- Debe ejecutarse en la misma transacción que el cambio de negocio.
INSERT INTO outbox (agregado, agregado_id, evento)
VALUES ($1, $2, $3)
RETURNING *;

-- name: ReservarOutbox :many
-- El worker reserva hasta `limite` eventos pendientes durante `plazo_segundos`
-- (arrendamiento): si se cae sin marcarlos, vuelven a estar disponibles al
-- vencer el plazo. SKIP LOCKED permite varios workers en paralelo.
UPDATE outbox
SET siguiente_intento_en = now() + make_interval(secs => sqlc.arg(plazo_segundos)::float8)
WHERE id IN (
    SELECT o.id FROM outbox o
    WHERE o.publicado_en IS NULL
      AND o.siguiente_intento_en <= now()
    ORDER BY o.siguiente_intento_en, o.id
    LIMIT sqlc.arg(limite)
    FOR UPDATE SKIP LOCKED)
RETURNING *;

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
