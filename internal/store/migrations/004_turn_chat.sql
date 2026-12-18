-- 004_turn_chat.sql: tiempo por turno y chat de sala (v5).
--
-- turn_timer_seconds: segundos que tiene cada jugador para decidir (0 = sin
-- limite). Igual que 002/003: ALTER TABLE ... ADD COLUMN con tipo, NOT NULL,
-- DEFAULT constante y CHECK. Las salas existentes toman el valor por defecto
-- (30 s, igual que store.DefaultTurnTimer).
ALTER TABLE rooms ADD COLUMN turn_timer_seconds INTEGER NOT NULL DEFAULT 30
    CHECK (turn_timer_seconds IN (0, 15, 30, 60));

-- Mensajes del chat de una sala. name es una copia del nombre del jugador
-- al escribir; text es UTF-8 (admite emojis), de 1 a 200 caracteres.
CREATE TABLE chat_messages (
    id         INTEGER PRIMARY KEY,
    room_id    INTEGER NOT NULL REFERENCES rooms(id) ON DELETE CASCADE,
    player_id  INTEGER NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    seat       INTEGER NOT NULL CHECK (seat >= 0),
    name       TEXT    NOT NULL CHECK (length(name) > 0),
    text       TEXT    NOT NULL CHECK (length(text) BETWEEN 1 AND 200),
    created_at INTEGER NOT NULL
) STRICT;

CREATE INDEX ix_chat_room ON chat_messages (room_id, id);
