-- 001_init.sql: esquema inicial de Avalancha.
-- Fechas: INTEGER con milisegundos unix UTC (created_at, updated_at, applied_at).
-- Todas las tablas son STRICT para que SQLite valide los tipos.

CREATE TABLE IF NOT EXISTS schema_migrations (
    version    INTEGER PRIMARY KEY,
    applied_at INTEGER NOT NULL
) STRICT;

-- Sesiones de navegador. Solo se guarda el hash SHA-256 (hex) del token.
CREATE TABLE sessions (
    id         INTEGER PRIMARY KEY,
    token_hash TEXT    NOT NULL UNIQUE CHECK (length(token_hash) > 0),
    created_at INTEGER NOT NULL
) STRICT;

-- Salas con codigo corto unico.
-- host_player_id no lleva FK para evitar la referencia circular con players;
-- se asigna dentro de la misma transaccion que crea al host.
CREATE TABLE rooms (
    id             INTEGER PRIMARY KEY,
    code           TEXT    NOT NULL UNIQUE CHECK (length(code) BETWEEN 4 AND 6),
    status         TEXT    NOT NULL DEFAULT 'lobby'
                           CHECK (status IN ('lobby', 'playing', 'finished')),
    host_player_id INTEGER,
    created_at     INTEGER NOT NULL,
    updated_at     INTEGER NOT NULL
) STRICT;

-- Asientos de una sala. Bots: session_id NULL e is_bot = 1.
CREATE TABLE players (
    id         INTEGER PRIMARY KEY,
    room_id    INTEGER NOT NULL REFERENCES rooms(id) ON DELETE CASCADE,
    session_id INTEGER REFERENCES sessions(id) ON DELETE CASCADE,
    name       TEXT    NOT NULL COLLATE NOCASE CHECK (length(name) > 0),
    is_bot     INTEGER NOT NULL DEFAULT 0 CHECK (is_bot IN (0, 1)),
    seat       INTEGER NOT NULL CHECK (seat >= 0),
    created_at INTEGER NOT NULL,
    CHECK ((is_bot = 1 AND session_id IS NULL) OR (is_bot = 0 AND session_id IS NOT NULL)),
    UNIQUE (room_id, seat),
    UNIQUE (room_id, name)
) STRICT;

-- Una sesion tiene a lo sumo un asiento por sala (los bots no cuentan).
CREATE UNIQUE INDEX ux_players_room_session
    ON players (room_id, session_id) WHERE session_id IS NOT NULL;

CREATE INDEX ix_players_session ON players (session_id);

-- Partidas. state_json es el estado opaco del engine.
CREATE TABLE games (
    id         INTEGER PRIMARY KEY,
    room_id    INTEGER NOT NULL REFERENCES rooms(id) ON DELETE CASCADE,
    state_json BLOB    NOT NULL,
    version    INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
    status     TEXT    NOT NULL DEFAULT 'playing'
                       CHECK (status IN ('playing', 'finished')),
    winner     INTEGER NOT NULL DEFAULT -1 CHECK (winner >= -1),
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
) STRICT;

CREATE INDEX ix_games_room ON games (room_id, id);

-- A lo sumo una partida en curso por sala.
CREATE UNIQUE INDEX ux_games_room_playing
    ON games (room_id) WHERE status = 'playing';

-- Historial de eventos, seq 1..N por partida sin huecos.
CREATE TABLE game_events (
    id         INTEGER PRIMARY KEY,
    game_id    INTEGER NOT NULL REFERENCES games(id) ON DELETE CASCADE,
    seq        INTEGER NOT NULL CHECK (seq >= 1),
    type       TEXT    NOT NULL,
    seat       INTEGER NOT NULL DEFAULT -1 CHECK (seat >= -1),
    text       TEXT    NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    UNIQUE (game_id, seq)
) STRICT;
