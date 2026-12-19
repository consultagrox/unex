-- Las reservas no son asientos hasta que se reparte la siguiente mano.
CREATE TABLE round_reservations (
    id INTEGER PRIMARY KEY,
    game_id INTEGER NOT NULL REFERENCES games(id) ON DELETE CASCADE,
    session_id INTEGER NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    name TEXT NOT NULL COLLATE NOCASE,
    avatar_icon TEXT NOT NULL,
    avatar_color TEXT NOT NULL,
    UNIQUE(game_id, session_id),
    UNIQUE(game_id, name)
) STRICT;

CREATE TABLE rematch_votes (
    game_id INTEGER NOT NULL REFERENCES games(id) ON DELETE CASCADE,
    player_id INTEGER NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    PRIMARY KEY(game_id, player_id)
) STRICT;
