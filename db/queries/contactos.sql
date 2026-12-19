-- Contactos unificados (F6): ficha del cliente y agenda CardDAV de Nextcloud.

-- name: ListRelacionadosCliente :many
-- Personas que comparten alguna póliza con un cliente, con sus roles en cada
-- una.
SELECT o.cliente_id, o.poliza_id, array_agg(o.rol ORDER BY o.rol)::text[] AS roles
FROM poliza_interviniente o
WHERE o.poliza_id IN (SELECT pi.poliza_id FROM poliza_interviniente pi WHERE pi.cliente_id = $1)
  AND o.cliente_id <> $1
GROUP BY o.cliente_id, o.poliza_id;

-- name: ListClientesAgenda :many
-- Clientes de la agenda: los que intervienen en alguna póliza, sin los
-- fusionados en otro.
SELECT c.*
FROM cliente c
WHERE c.fusionado_en IS NULL
  AND EXISTS (SELECT 1 FROM poliza_interviniente pi WHERE pi.cliente_id = c.id)
ORDER BY c.documento;

-- name: ListContactosAgenda :many
SELECT *
FROM contacto_cliente
ORDER BY cliente_id, tipo, principal DESC, valor;

-- name: ListIntervencionesAgenda :many
-- Intervenciones de todas las pólizas, con lo que la agenda muestra de ellas.
SELECT pi.cliente_id, pi.poliza_id, pi.rol, p.numero_poliza, p.certificado, p.estado,
       c.nombre AS compania_nombre, r.nombre AS ramo_nombre
FROM poliza_interviniente pi
JOIN poliza   p ON p.id = pi.poliza_id
JOIN compania c ON c.id = p.compania_id
JOIN ramo     r ON r.id = p.ramo_id
ORDER BY c.nombre, p.numero_poliza, p.certificado NULLS FIRST, pi.rol, pi.cliente_id;
