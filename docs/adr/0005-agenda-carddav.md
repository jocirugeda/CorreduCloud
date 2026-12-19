# ADR 0005 · Agenda de contactos por CardDAV en Nextcloud (F6)

- **Estado:** aceptada e implementada (canal `contactos` de `publish-nextcloud` y del worker)
- **Fecha:** 2026-12-18
- **Completa a:** [ADR 0003](0003-publicacion-nextcloud.md) (réplica del vault en Nextcloud)
- **Afecta a:** publicador ([publicador.md](../publicador.md#agenda-de-contactos-carddav)), ficha del cliente ([obsidian-vault.md](../obsidian-vault.md)), configuración (`NEXTCLOUD_CANALES`, `NEXTCLOUD_CONTACTOS_LIBRETA`, `NEXTCLOUD_CONTACTOS_GRUPO`)

## Contexto

F6 («Contactos unificados») une en un solo cliente, por NIF/CIF/NIE, todo lo que llega de las compañías. Una misma persona aparece en varias pólizas y ficheros:

- con teléfonos, emails y domicilios distintos (los de cada compañía o cada póliza);
- con roles distintos: tomadora en una póliza y asegurada, conductora o beneficiaria en otra.

`contacto_cliente` ya guarda todos sus datos de contacto. Marca como principal el que consta cuando la persona es tomadora. Hasta ahora la ficha solo mostraba un email, un teléfono y una dirección, y la «libreta» era el panel Clientes de Obsidian. En Nextcloud la libreta natural es la app Contactos, que habla CardDAV.

## Decisión

1. **Ficha del cliente.** La ficha lista todos los datos de contacto, con el principal marcado, y las **personas relacionadas**: las que comparten alguna póliza, con su relación, las pólizas compartidas y su teléfono y email principales. Los tomadores van primero, porque son el contacto principal del grupo. También aparecen en las propiedades `telefonos`, `emails` y `relacionados`.
2. **Cascada.** Un evento `CLIENTE` regenera también las fichas de las personas relacionadas, porque muestran los contactos de este cliente. Solo se baja un nivel. Si falla una ficha relacionada, falla el evento y se reintenta. Con más de 200 relacionadas (el tomador de una colectiva grande) no se baja en cascada y queda un aviso. Una persona que deja una póliza conserva el vínculo en su ficha hasta que llega su próximo evento.
3. **Agenda CardDAV.** Hay un canal de publicación nuevo, `contactos`. Sincroniza una libreta de Nextcloud (`NEXTCLOUD_CONTACTOS_LIBRETA`, por defecto `correducloud`, que se muestra como «Clientes CorreduCloud»). Lleva una tarjeta vCard 3.0 por persona que interviene en alguna póliza (sin los clientes fusionados):
   - `UID:correducloud-<uuid del cliente>`;
   - `FN` y `N`; las personas jurídicas llevan también `ORG`;
   - `BDAY`;
   - `ROLE` con sus roles;
   - **todos** los `TEL`, `EMAIL` y `ADR`, con `TYPE=pref` en los principales;
   - `CATEGORIES`: `CorreduCloud` y un grupo **«Tomador <documento> - <nombre>»** (nombre en orden natural y sin comas, porque algunos clientes CardDAV parten las categorías por la coma) por cada tomador de sus pólizas. En la app Contactos cada grupo reúne a un tomador, que es el contacto principal, con los asegurados, conductores y beneficiarios de sus pólizas;
   - `RELATED;TYPE=contact` por cada persona relacionada, con su relación;
   - `NOTE` con el documento, las pólizas y los roles en cada una, y las personas relacionadas con su teléfono y email;
   - `X-CORREDUCLOUD-DOCUMENTO`;
   - `X-CORREDUCLOUD-SHA`: huella SHA-256 del resto de la tarjeta.
4. **Sincronización** (`app.SincronizadorContactos`):
   - La agenda se lee de la BD en una sola instantánea (`REPEATABLE READ`, solo lectura).
   - La libreta se lista con un `REPORT addressbook-query` que pide solo `UID` y `X-CORREDUCLOUD-SHA`.
   - Se suben (`PUT`) solo las tarjetas que faltan o cuya huella ha cambiado. Una tarjeta nueva va con `If-None-Match: *`.
   - Se borran las tarjetas propias de personas que ya no están.
   - **Solo se tocan tarjetas con el prefijo `correducloud-`**: las que cree el usuario en la libreta se conservan.
   - Salvaguardas, como en la réplica: una agenda vacía nunca vacía la libreta (`ErrAgendaVacia`). Borrar más de la mitad de las tarjetas propias (y al menos 5) requiere `-forzar`.
   - Un fallo en una tarjeta no detiene las demás.
5. **Libreta.** Si no existe, se crea con `MKCOL` extendido (RFC 5689). Con `NEXTCLOUD_CONTACTOS_GRUPO` se comparte **de solo lectura** con ese grupo (`POST oc:share`, sin `oc:read-write`), y así todo el equipo de la correduría la ve. Los `href` que devuelve el servidor se validan: la sincronización nunca toca nada fuera de la libreta.
6. **Canal.** `contactos` publica datos personales, así que **se activa a sabiendas**. Hay dos formas: incluirlo en `NEXTCLOUD_CANALES`, o definir `NEXTCLOUD_CONTACTOS_LIBRETA`, que lo añade a los canales por defecto si hay `DB_DSN`. `publish-nextcloud` solo abre la BD si el canal está activo. El worker lo sincroniza tras cada pasada con eventos, y `publish-nextcloud -canal contactos` lo hace a demanda. Pedirlo sin `DB_DSN` es un error.

## Consecuencias

- La app Contactos de Nextcloud (y cualquier cliente CardDAV: móviles, Thunderbird) ve la cartera de personas agrupada por tomador, con todos sus datos.
- La libreta es de solo lectura para el equipo. Las ediciones del dueño en tarjetas propias se mantienen hasta que cambian los datos de la persona en CorreduCloud; entonces se sustituyen. Para datos propios, mejor crear tarjetas aparte.
- Cada sincronización relee la agenda entera y la lista de la libreta (sin descargar las tarjetas). Para cientos o pocos miles de personas es barato. Si crece mucho, se puede pasar a `sync-collection` (RFC 6578).
- Las tarjetas no llevan datos de salud: solo identidad (con el documento), contacto y pólizas. Las ve todo el grupo con el que se comparte la libreta, así que hay que elegir ese grupo con criterio.
- Con grupo, la compartición se reafirma en cada pasada: si un administrador la quita, vuelve a aparecer. Para dejar de compartir hay que quitar `NEXTCLOUD_CONTACTOS_GRUPO` y además retirar la compartición en Nextcloud. Quitar la variable no revoca lo ya compartido.
