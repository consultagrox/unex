package store

import (
	"context"
	"database/sql"
)

// El motor determina el umbral sobre la ronda ya terminada e inmutable.
// GameID cero identifica el primer reparto de una sala.
type RoundVote struct {
	GameID, PlayerID int64
	Needed           int
	Withdraw         bool
}

type RoundStatus struct {
	Votes, Waiting  int
	Voted, Reserved bool
}

type DealFunc func(RoomConfig, []Player) ([]byte, []NewEvent, ClockState, error)

func (s *SQLiteStore) RoundStatus(ctx context.Context, gameID, sessionID, playerID int64) (RoundStatus, error) {
	var r RoundStatus
	err := s.db.QueryRowContext(ctx, `SELECT
 (SELECT COUNT(*) FROM rematch_votes WHERE game_id=?1),
 (SELECT COUNT(*) FROM round_reservations WHERE game_id=?1),
 EXISTS(SELECT 1 FROM rematch_votes WHERE game_id=?1 AND player_id=?2),
 EXISTS(SELECT 1 FROM round_reservations WHERE game_id=?1 AND session_id=?3)`,
		gameID, playerID, sessionID).Scan(&r.Votes, &r.Waiting, &r.Voted, &r.Reserved)
	return r, err
}

// ReserveSeat no modifica players ni la mano en curso. La misma sesión
// puede repetir la petición sin ocupar dos lugares ni cambiar de orden.
func (s *SQLiteStore) ReserveSeat(ctx context.Context, gameID int64, p Player, cancel bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var current int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(id),0) FROM games WHERE room_id=?`, p.RoomID).Scan(&current); err != nil {
		return err
	}
	if gameID <= 0 || current != gameID || p.SessionID <= 0 {
		return ErrConflict
	}
	if cancel {
		if _, err := tx.ExecContext(ctx, `DELETE FROM round_reservations WHERE game_id=? AND session_id=?`, gameID, p.SessionID); err != nil {
			return err
		}
		return tx.Commit()
	}
	var member, taken, reserved bool
	var total int
	err = tx.QueryRowContext(ctx, `SELECT
 EXISTS(SELECT 1 FROM players WHERE room_id=?1 AND session_id=?2),
 EXISTS(SELECT 1 FROM players WHERE room_id=?1 AND name=?3),
 EXISTS(SELECT 1 FROM round_reservations WHERE game_id=?4 AND session_id=?2),
 (SELECT COUNT(*) FROM players WHERE room_id=?1)+(SELECT COUNT(*) FROM round_reservations WHERE game_id=?4)`,
		p.RoomID, p.SessionID, p.Name, gameID).Scan(&member, &taken, &reserved, &total)
	if err != nil {
		return err
	}
	if member || p.Name == "" {
		return ErrConflict
	}
	if reserved {
		return nil
	}
	if total >= MaxRoomPlayers {
		return ErrRoomFull
	}
	if taken {
		return ErrNameTaken
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO round_reservations(game_id,session_id,name,avatar_icon,avatar_color)
 VALUES(?,?,?,?,?)`, gameID, p.SessionID, p.Name, p.AvatarIcon, p.AvatarColor)
	if err != nil && isUniqueViolation(err) {
		return ErrNameTaken
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// DecideRound serializa votos, reservas y reparto en la misma transacción.
// Si falla el reparto, tampoco se consolidan el último voto ni los asientos.
func (s *SQLiteStore) DecideRound(ctx context.Context, roomID int64, vote RoundVote, deal DealFunc) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	room, err := scanRoom(tx.QueryRowContext(ctx, `SELECT `+roomCols+` FROM rooms WHERE id=?`, roomID))
	if err != nil {
		return false, notFound(err)
	}
	if vote.GameID == 0 {
		if room.Status != RoomLobby {
			return false, ErrConflict
		}
	} else {
		if room.Status != RoomFinished {
			return false, ErrConflict
		}
		ready, err := recordVote(ctx, tx, roomID, vote)
		if err != nil {
			return false, err
		}
		if !ready {
			return false, tx.Commit()
		}
		if err := seatWaiting(ctx, tx, roomID, vote.GameID); err != nil {
			return false, err
		}
	}
	players, err := listPlayers(ctx, tx, roomID)
	if err != nil {
		return false, err
	}
	if len(players) > MaxRoomPlayers {
		return false, ErrRoomFull
	}
	if len(players) > room.Config.MaxPlayers {
		room.Config.MaxPlayers = len(players)
		if _, err := tx.ExecContext(ctx, `UPDATE rooms SET max_players=? WHERE id=?`, len(players), roomID); err != nil {
			return false, err
		}
	}
	state, events, clock, err := deal(room.Config, players)
	if err != nil {
		return false, err
	}
	if _, err := insertGame(ctx, tx, roomID, state, events, room.Config.GameMode, clock); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func recordVote(ctx context.Context, tx *sql.Tx, roomID int64, v RoundVote) (bool, error) {
	var eligible bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM players WHERE room_id=?1 AND id=?2 AND is_bot=0)
 AND ?3=(SELECT id FROM games WHERE room_id=?1 ORDER BY id DESC LIMIT 1)`, roomID, v.PlayerID, v.GameID).Scan(&eligible)
	if err != nil {
		return false, err
	}
	if !eligible || v.Needed <= 0 {
		return false, ErrConflict
	}
	if v.Withdraw {
		_, err = tx.ExecContext(ctx, `DELETE FROM rematch_votes WHERE game_id=? AND player_id=?`, v.GameID, v.PlayerID)
		return false, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO rematch_votes(game_id,player_id) VALUES(?,?) ON CONFLICT DO NOTHING`, v.GameID, v.PlayerID); err != nil {
		return false, err
	}
	var votes int
	err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM rematch_votes WHERE game_id=?`, v.GameID).Scan(&votes)
	return votes >= v.Needed, err
}

func seatWaiting(ctx context.Context, tx *sql.Tx, roomID, gameID int64) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO players(room_id,session_id,name,is_bot,seat,created_at,avatar_icon,avatar_color)
 SELECT ?1,session_id,name,0,
 (SELECT COUNT(*) FROM players WHERE room_id=?1)+ROW_NUMBER() OVER (ORDER BY id)-1,
 ?2,avatar_icon,avatar_color FROM round_reservations WHERE game_id=?3 ORDER BY id`, roomID, nowMs(), gameID)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM round_reservations WHERE game_id=?`, gameID); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM rematch_votes WHERE game_id=?`, gameID)
	return err
}
