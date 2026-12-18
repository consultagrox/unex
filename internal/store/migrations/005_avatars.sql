-- 005_avatars.sql: avatar personalizable por jugador (v6).
--
-- avatar_icon y avatar_color son claves cortas ASCII elegidas de una lista
-- fija de la web ("fox", "teal"); vacio = por defecto (inicial del nombre y
-- color del asiento). El store no conoce la lista: solo acota el largo.
ALTER TABLE players ADD COLUMN avatar_icon TEXT NOT NULL DEFAULT ''
    CHECK (length(avatar_icon) <= 16);
ALTER TABLE players ADD COLUMN avatar_color TEXT NOT NULL DEFAULT ''
    CHECK (length(avatar_color) <= 16);
