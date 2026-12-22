package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// --- Guilds ---

// GuildMember represents a row in guild_members enriched with character metadata (online + offline roster).
type GuildMember struct {
	GuildID  int    `json:"guild_id"`
	CharID   int    `json:"char_id"`
	CharName string `json:"char_name,omitempty"`
	ClassID  int    `json:"class_id,omitempty"`
	Level    int    `json:"level,omitempty"`
	Rank     int    `json:"rank"`
	Nickname string `json:"nickname,omitempty"`
	JoinedAt string `json:"joined_at"`
}

// Guild represents a cross-channel guild persisted in guilds + guild_members.
type Guild struct {
	ID           int           `json:"id"`
	Name         string        `json:"name"`
	LeaderCharID int           `json:"leader_char_id"`
	Notice       string        `json:"notice"`
	Emblem       []byte        `json:"emblem,omitempty"`
	CreatedAt    string        `json:"created_at"`
	Members      []GuildMember `json:"members"`
}

// ValidateGuildName validates guild names (trimmed, 2..16 runes).
func ValidateGuildName(name string) bool {
	if name != strings.TrimSpace(name) {
		return false
	}
	n := utf8.RuneCountInString(name)
	return n >= 2 && n <= 16
}

// CreateGuild atomically creates a new guild and inserts leaderCharID with rank=5 (Master)
// in a single ACID transaction (eliminating legacy LeaderID=0 split-brain).
func (s *Store) CreateGuild(name string, leaderCharID int, notice string, emblem []byte) (*Guild, error) {
	if !ValidateGuildName(name) {
		return nil, ErrInvalidGuildName
	}
	if leaderCharID <= 0 {
		return nil, ErrCharNotFound
	}

	ctx := context.Background()
	var guildID int
	err := s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM characters WHERE char_id = ? LIMIT 1`, leaderCharID).Scan(&exists); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrCharNotFound
			}
			return fmt.Errorf("check leader char %d: %w", leaderCharID, err)
		}

		var existingGuildID int
		if err := tx.QueryRowContext(ctx, `SELECT guild_id FROM guild_members WHERE char_id = ? LIMIT 1`, leaderCharID).Scan(&existingGuildID); err == nil {
			return ErrAlreadyInGuild
		} else if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("check existing guild membership: %w", err)
		}

		var dupName int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM guilds WHERE name = ? COLLATE NOCASE LIMIT 1`, name).Scan(&dupName); err == nil {
			return ErrGuildNameTaken
		} else if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("check guild name uniqueness: %w", err)
		}

		res, err := tx.ExecContext(ctx,
			`INSERT INTO guilds (name, leader_char_id, notice, emblem) VALUES (?, ?, ?, ?)`,
			name, leaderCharID, notice, emblem,
		)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed: guilds.name") {
				return ErrGuildNameTaken
			}
			return fmt.Errorf("insert guild %q: %w", name, err)
		}
		gid64, err := res.LastInsertId()
		if err != nil {
			return fmt.Errorf("last insert guild id: %w", err)
		}
		guildID = int(gid64)

		if _, err := tx.ExecContext(ctx,
			`INSERT INTO guild_members (guild_id, char_id, rank) VALUES (?, ?, ?)`,
			guildID, leaderCharID, GuildRankMaster,
		); err != nil {
			return fmt.Errorf("insert guild leader member: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	g, ok, err := s.GetGuildByID(guildID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrGuildNotFound
	}
	return g, nil
}

// GetGuildByChar loads the guild (with full online+offline roster) to which charID belongs.
func (s *Store) GetGuildByChar(charID int) (*Guild, bool, error) {
	if charID <= 0 {
		return nil, false, nil
	}
	var guildID int
	err := s.db.QueryRow(`SELECT guild_id FROM guild_members WHERE char_id = ? LIMIT 1`, charID).Scan(&guildID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("lookup guild by char %d: %w", charID, err)
	}
	return s.GetGuildByID(guildID)
}

// GetGuildByID loads a guild and its complete member roster by guildID.
func (s *Store) GetGuildByID(guildID int) (*Guild, bool, error) {
	if guildID <= 0 {
		return nil, false, nil
	}
	g := &Guild{
		Members: make([]GuildMember, 0),
	}
	err := s.db.QueryRow(`
		SELECT id, name, leader_char_id, notice, emblem, created_at
		FROM guilds
		WHERE id = ? LIMIT 1`, guildID,
	).Scan(&g.ID, &g.Name, &g.LeaderCharID, &g.Notice, &g.Emblem, &g.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("load guild %d: %w", guildID, err)
	}

	rows, err := s.db.Query(`
		SELECT gm.guild_id, gm.char_id, c.name, c.class_id, c.level, gm.rank, gm.nickname, gm.joined_at
		FROM guild_members gm
		INNER JOIN characters c ON c.char_id = gm.char_id
		WHERE gm.guild_id = ?
		ORDER BY gm.rank DESC, gm.joined_at ASC, gm.char_id ASC`, guildID)
	if err != nil {
		return nil, false, fmt.Errorf("load guild %d members: %w", guildID, err)
	}
	defer rows.Close()

	for rows.Next() {
		var m GuildMember
		if err := rows.Scan(&m.GuildID, &m.CharID, &m.CharName, &m.ClassID, &m.Level, &m.Rank, &m.Nickname, &m.JoinedAt); err != nil {
			return nil, false, fmt.Errorf("scan guild member: %w", err)
		}
		g.Members = append(g.Members, m)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	return g, true, nil
}

// AddGuildMember adds charID to guildID with the given rank (defaulting 0 to GuildRankMember=1).
func (s *Store) AddGuildMember(guildID, charID, rank int) error {
	if rank == 0 {
		rank = GuildRankMember
	}
	if rank < GuildRankMember || rank > GuildRankMaster {
		return ErrInvalidGuildRank
	}

	ctx := context.Background()
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM guilds WHERE id = ? LIMIT 1`, guildID).Scan(&exists); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrGuildNotFound
			}
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM characters WHERE char_id = ? LIMIT 1`, charID).Scan(&exists); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrCharNotFound
			}
			return err
		}
		var currentGuild int
		if err := tx.QueryRowContext(ctx, `SELECT guild_id FROM guild_members WHERE char_id = ? LIMIT 1`, charID).Scan(&currentGuild); err == nil {
			return ErrAlreadyInGuild
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		_, err := tx.ExecContext(ctx,
			`INSERT INTO guild_members (guild_id, char_id, rank) VALUES (?, ?, ?)`,
			guildID, charID, rank,
		)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed: guild_members.char_id") {
				return ErrAlreadyInGuild
			}
			return fmt.Errorf("add guild member: %w", err)
		}
		return nil
	})
}

// RemoveGuildMember removes a non-leader member from guildID atomically.
func (s *Store) RemoveGuildMember(guildID, charID int) error {
	ctx := context.Background()
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var leaderCharID int
		err := tx.QueryRowContext(ctx, `SELECT leader_char_id FROM guilds WHERE id = ? LIMIT 1`, guildID).Scan(&leaderCharID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrGuildNotFound
		}
		if err != nil {
			return err
		}
		if leaderCharID == charID {
			return ErrCannotRemoveLeader
		}

		res, err := tx.ExecContext(ctx, `DELETE FROM guild_members WHERE guild_id = ? AND char_id = ?`, guildID, charID)
		if err != nil {
			return fmt.Errorf("remove guild member: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotInGuild
		}
		return nil
	})
}

// UpdateGuildMemberRank changes a non-master member's rank (1..4).
// Leadership transfer to rank 5 must use TransferGuildLeader.
func (s *Store) UpdateGuildMemberRank(guildID, charID, newRank int) error {
	if newRank < GuildRankMember || newRank >= GuildRankMaster {
		return ErrInvalidGuildRank
	}
	ctx := context.Background()
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var leaderCharID int
		err := tx.QueryRowContext(ctx, `SELECT leader_char_id FROM guilds WHERE id = ? LIMIT 1`, guildID).Scan(&leaderCharID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrGuildNotFound
		}
		if err != nil {
			return err
		}
		if leaderCharID == charID {
			return ErrCannotRemoveLeader
		}
		res, err := tx.ExecContext(ctx,
			`UPDATE guild_members SET rank = ? WHERE guild_id = ? AND char_id = ?`,
			newRank, guildID, charID,
		)
		if err != nil {
			return fmt.Errorf("update guild member rank: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotInGuild
		}
		return nil
	})
}

// UpdateGuildNotice updates the guild announcement text atomically.
func (s *Store) UpdateGuildNotice(guildID int, notice string) error {
	ctx := context.Background()
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE guilds SET notice = ? WHERE id = ?`, notice, guildID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrGuildNotFound
		}
		return nil
	})
}

// TransferGuildLeader atomically transfers Master rank (5) from oldLeaderCharID to newLeaderCharID
// (demoting oldLeaderCharID to ViceMaster=4) inside a single ACID transaction.
func (s *Store) TransferGuildLeader(guildID, oldLeaderCharID, newLeaderCharID int) error {
	if oldLeaderCharID == newLeaderCharID {
		return ErrInvalidGuildRank
	}
	ctx := context.Background()
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var curLeader int
		err := tx.QueryRowContext(ctx, `SELECT leader_char_id FROM guilds WHERE id = ? LIMIT 1`, guildID).Scan(&curLeader)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrGuildNotFound
		}
		if err != nil {
			return err
		}
		if curLeader != oldLeaderCharID {
			return ErrInvalidGuildRank
		}

		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM guild_members WHERE guild_id = ? AND char_id = ? LIMIT 1`, guildID, newLeaderCharID).Scan(&exists); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotInGuild
			}
			return err
		}

		if _, err := tx.ExecContext(ctx, `UPDATE guilds SET leader_char_id = ? WHERE id = ?`, newLeaderCharID, guildID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE guild_members SET rank = ? WHERE guild_id = ? AND char_id = ?`, GuildRankViceMaster, guildID, oldLeaderCharID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE guild_members SET rank = ? WHERE guild_id = ? AND char_id = ?`, GuildRankMaster, guildID, newLeaderCharID); err != nil {
			return err
		}
		return nil
	})
}

// DisbandGuild permanently deletes the guild and all guild_members (via ON DELETE CASCADE) atomically.
func (s *Store) DisbandGuild(guildID int) error {
	ctx := context.Background()
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM guilds WHERE id = ?`, guildID)
		if err != nil {
			return fmt.Errorf("disband guild %d: %w", guildID, err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrGuildNotFound
		}
		return nil
	})
}

// cleanupGuildOnCharDeleteTx keeps guilds consistent when a guild leader character is deleted.
func cleanupGuildOnCharDeleteTx(ctx context.Context, tx *sql.Tx, charID int) error {
	var guildID int
	err := tx.QueryRowContext(ctx, `SELECT id FROM guilds WHERE leader_char_id = ? LIMIT 1`, charID).Scan(&guildID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("check guild leadership on char delete: %w", err)
	}

	var successorID int
	err = tx.QueryRowContext(ctx, `
		SELECT char_id FROM guild_members
		WHERE guild_id = ? AND char_id <> ?
		ORDER BY rank DESC, joined_at ASC, char_id ASC
		LIMIT 1`, guildID, charID,
	).Scan(&successorID)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = tx.ExecContext(ctx, `DELETE FROM guilds WHERE id = ?`, guildID)
		return err
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE guilds SET leader_char_id = ? WHERE id = ?`, successorID, guildID); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE guild_members SET rank = ? WHERE guild_id = ? AND char_id = ?`, GuildRankMaster, guildID, successorID)
	return err
}

// --- Pets ---

// StoredPet represents a row in character_pets.
type StoredPet struct {
	UID       int64  `json:"uid"`
	CharID    int    `json:"char_id"`
	PetItemID int    `json:"pet_item_id"`
	PetID     int    `json:"pet_id"`
	Name      string `json:"name"`
	Level     int    `json:"level"`
	Exp       int    `json:"exp"`
	Satiety   int    `json:"satiety"`
	IsActive  bool   `json:"is_active"`
}

// UpsertPet inserts a new pet (when pet.UID == 0) or updates an existing pet (when pet.UID > 0)
// in an ACID transaction. Ensures at most one active pet per character.
func (s *Store) UpsertPet(pet StoredPet) (int64, error) {
	if pet.CharID <= 0 {
		return 0, ErrCharNotFound
	}
	if pet.PetItemID <= 0 {
		return 0, ErrInvalidAmount
	}
	if pet.Level <= 0 {
		pet.Level = 1
	}
	if pet.Exp < 0 {
		pet.Exp = 0
	}
	if pet.Satiety < 0 {
		pet.Satiety = 0
	} else if pet.Satiety > 100 {
		pet.Satiety = 100
	}
	isActiveInt := 0
	if pet.IsActive {
		isActiveInt = 1
	}

	ctx := context.Background()
	var outUID int64
	err := s.withWriteTx(ctx, func(tx *sql.Tx) error {
		if pet.IsActive {
			if _, err := tx.ExecContext(ctx, `UPDATE character_pets SET is_active = 0 WHERE char_id = ?`, pet.CharID); err != nil {
				return fmt.Errorf("deactivate existing pets: %w", err)
			}
		}

		if pet.UID > 0 {
			res, err := tx.ExecContext(ctx, `
				UPDATE character_pets SET
					pet_item_id = ?,
					pet_id = ?,
					name = ?,
					level = ?,
					exp = ?,
					satiety = ?,
					is_active = ?
				WHERE uid = ? AND char_id = ?`,
				pet.PetItemID, pet.PetID, pet.Name, pet.Level, pet.Exp, pet.Satiety, isActiveInt,
				pet.UID, pet.CharID,
			)
			if err != nil {
				return fmt.Errorf("update pet %d: %w", pet.UID, err)
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return ErrPetNotFound
			}
			outUID = pet.UID
			return nil
		}

		res, err := tx.ExecContext(ctx, `
			INSERT INTO character_pets (char_id, pet_item_id, pet_id, name, level, exp, satiety, is_active)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			pet.CharID, pet.PetItemID, pet.PetID, pet.Name, pet.Level, pet.Exp, pet.Satiety, isActiveInt,
		)
		if err != nil {
			return fmt.Errorf("insert pet: %w", err)
		}
		uid, err := res.LastInsertId()
		if err != nil {
			return err
		}
		outUID = uid
		return nil
	})
	return outUID, err
}

// ListPets returns all pets owned by charID ordered by uid ASC.
func (s *Store) ListPets(charID int) ([]StoredPet, error) {
	rows, err := s.db.Query(`
		SELECT uid, char_id, pet_item_id, pet_id, name, level, exp, satiety, is_active
		FROM character_pets
		WHERE char_id = ?
		ORDER BY uid ASC`, charID)
	if err != nil {
		return nil, fmt.Errorf("list pets char %d: %w", charID, err)
	}
	defer rows.Close()

	pets := make([]StoredPet, 0)
	for rows.Next() {
		var (
			p         StoredPet
			activeInt int
		)
		if err := rows.Scan(&p.UID, &p.CharID, &p.PetItemID, &p.PetID, &p.Name, &p.Level, &p.Exp, &p.Satiety, &activeInt); err != nil {
			return nil, err
		}
		p.IsActive = activeInt == 1
		pets = append(pets, p)
	}
	return pets, rows.Err()
}

// SetActivePet atomically activates petUID for charID (deactivating all other pets of charID).
// Passing petUID <= 0 dismisses any active pet.
func (s *Store) SetActivePet(charID int, petUID int64) error {
	ctx := context.Background()
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		if petUID > 0 {
			var exists int
			if err := tx.QueryRowContext(ctx, `SELECT 1 FROM character_pets WHERE uid = ? AND char_id = ? LIMIT 1`, petUID, charID).Scan(&exists); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return ErrPetNotFound
				}
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE character_pets SET is_active = 0 WHERE char_id = ?`, charID); err != nil {
			return err
		}
		if petUID > 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE character_pets SET is_active = 1 WHERE uid = ? AND char_id = ?`, petUID, charID); err != nil {
				return err
			}
		}
		return nil
	})
}

// --- Part-Time Missions ---

// StoredPTMission represents a row in character_pt_missions.
type StoredPTMission struct {
	CharID      int    `json:"char_id"`
	MissionID   int    `json:"mission_id"`
	Status      string `json:"status"` // "active" | "ready" | "completed"
	Progress    int    `json:"progress"`
	CompletedAt string `json:"completed_at,omitempty"`
}

// UpsertPTMission inserts or updates a Part-Time Mission record atomically.
func (s *Store) UpsertPTMission(m StoredPTMission) error {
	if m.CharID <= 0 {
		return ErrCharNotFound
	}
	if m.MissionID <= 0 || m.Progress < 0 {
		return ErrInvalidAmount
	}
	status := m.Status
	if status == "" {
		status = "active"
	}

	ctx := context.Background()
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var completedAt any
		if status == "completed" {
			if m.CompletedAt != "" {
				completedAt = m.CompletedAt
			} else {
				_, err := tx.ExecContext(ctx, `
					INSERT INTO character_pt_missions (char_id, mission_id, status, progress, completed_at, updated_at)
					VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
					ON CONFLICT(char_id, mission_id) DO UPDATE SET
						status = excluded.status,
						progress = excluded.progress,
						completed_at = COALESCE(character_pt_missions.completed_at, CURRENT_TIMESTAMP),
						updated_at = CURRENT_TIMESTAMP`,
					m.CharID, m.MissionID, status, m.Progress,
				)
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO character_pt_missions (char_id, mission_id, status, progress, completed_at, updated_at)
			VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
			ON CONFLICT(char_id, mission_id) DO UPDATE SET
				status = excluded.status,
				progress = excluded.progress,
				completed_at = excluded.completed_at,
				updated_at = CURRENT_TIMESTAMP`,
			m.CharID, m.MissionID, status, m.Progress, completedAt,
		)
		return err
	})
}

// ListPTMissions returns all Part-Time Missions for charID ordered by mission_id ASC.
func (s *Store) ListPTMissions(charID int) ([]StoredPTMission, error) {
	rows, err := s.db.Query(`
		SELECT char_id, mission_id, status, progress, completed_at
		FROM character_pt_missions
		WHERE char_id = ?
		ORDER BY mission_id ASC`, charID)
	if err != nil {
		return nil, fmt.Errorf("list pt missions char %d: %w", charID, err)
	}
	defer rows.Close()

	out := make([]StoredPTMission, 0)
	for rows.Next() {
		var (
			m           StoredPTMission
			completedAt sql.NullString
		)
		if err := rows.Scan(&m.CharID, &m.MissionID, &m.Status, &m.Progress, &completedAt); err != nil {
			return nil, err
		}
		if completedAt.Valid {
			m.CompletedAt = completedAt.String
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// --- Friends & Blocklist (Atomic Bidirectional) ---

// AddFriendMutual creates a bidirectional friendship (relation_type=1) between charA and charB
// in a single ACID transaction with deterministic lock/insert order.
func (s *Store) AddFriendMutual(charA, charB int) error {
	return s.AddFriend(charA, charB)
}

// RemoveFriendMutual removes a bidirectional friendship (relation_type=1) between charA and charB
// in a single ACID transaction without disturbing blocklist rows.
func (s *Store) RemoveFriendMutual(charA, charB int) error {
	ctx := context.Background()
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `
			DELETE FROM character_friends
			WHERE relation_type = ?
			  AND ((char_id = ? AND friend_char_id = ?) OR (char_id = ? AND friend_char_id = ?))`,
			RelationFriend, charA, charB, charB, charA,
		)
		return err
	})
}

// SetBlocked sets or clears a blocklist entry (relation_type=2) from charID toward targetCharID.
// When blocked == true, any existing mutual friendship between the two is removed atomically.
func (s *Store) SetBlocked(charID, targetCharID int, blocked bool) error {
	ctx := context.Background()
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		if blocked {
			if _, err := tx.ExecContext(ctx, `
				DELETE FROM character_friends
				WHERE relation_type = ?
				  AND ((char_id = ? AND friend_char_id = ?) OR (char_id = ? AND friend_char_id = ?))`,
				RelationFriend, charID, targetCharID, targetCharID, charID,
			); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `
				INSERT INTO character_friends (char_id, friend_char_id, relation_type)
				VALUES (?, ?, ?)
				ON CONFLICT(char_id, friend_char_id) DO UPDATE SET relation_type = excluded.relation_type`,
				charID, targetCharID, RelationBlocked,
			)
			return err
		}

		_, err := tx.ExecContext(ctx,
			`DELETE FROM character_friends WHERE char_id = ? AND friend_char_id = ? AND relation_type = ?`,
			charID, targetCharID, RelationBlocked,
		)
		return err
	})
}

// ListBlocked returns all character IDs blocked by charID sorted ascending.
func (s *Store) ListBlocked(charID int) ([]int, error) {
	rows, err := s.db.Query(
		`SELECT friend_char_id FROM character_friends WHERE char_id = ? AND relation_type = ? ORDER BY friend_char_id ASC`,
		charID, RelationBlocked,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	blocked := make([]int, 0)
	for rows.Next() {
		var tid int
		if err := rows.Scan(&tid); err != nil {
			return nil, err
		}
		blocked = append(blocked, tid)
	}
	return blocked, rows.Err()
}

// IsBlocked reports whether charID currently blocks targetCharID.
func (s *Store) IsBlocked(charID, targetCharID int) (bool, error) {
	var exists int
	err := s.db.QueryRow(
		`SELECT 1 FROM character_friends WHERE char_id = ? AND friend_char_id = ? AND relation_type = ? LIMIT 1`,
		charID, targetCharID, RelationBlocked,
	).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}
