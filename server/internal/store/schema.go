package store

import (
	"context"
	"database/sql"
	"fmt"
)

const initPragmasSQL = `
PRAGMA journal_mode=WAL;
PRAGMA foreign_keys=ON;
PRAGMA synchronous=NORMAL;
PRAGMA busy_timeout=5000;
`

// Normalized SQLite WAL schema aligned with docs/25-regras-social-mundo-infra.md §7.1
// and anti-P2W/anti-idle invariants (AGENTS.md §1).
const schemaSQL = `
CREATE TABLE IF NOT EXISTS accounts (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	username      TEXT NOT NULL UNIQUE COLLATE NOCASE,
	password_hash TEXT NOT NULL CHECK(LENGTH(password_hash) > 0),
	salt          TEXT NOT NULL CHECK(LENGTH(salt) > 0),
	is_gm         INTEGER NOT NULL DEFAULT 0 CHECK(is_gm IN (0, 1)),
	banned_until  TEXT,
	created_at    TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
	last_login_at TEXT
);

CREATE TABLE IF NOT EXISTS characters (
	char_id        INTEGER PRIMARY KEY AUTOINCREMENT,
	account_id     INTEGER NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
	slot           INTEGER NOT NULL CHECK(slot BETWEEN 0 AND 2),
	name           TEXT NOT NULL UNIQUE COLLATE NOCASE,
	class_id       INTEGER NOT NULL CHECK(class_id BETWEEN 1 AND 4),
	class_name     TEXT NOT NULL DEFAULT '',
	gender         INTEGER NOT NULL CHECK(gender IN (0, 1, 2)),
	job_tier       INTEGER NOT NULL DEFAULT 1 CHECK(job_tier BETWEEN 1 AND 3),
	job2_id        INTEGER NOT NULL DEFAULT 0 CHECK(job2_id >= 0),
	job3_id        INTEGER NOT NULL DEFAULT 0 CHECK(job3_id >= 0),
	level          INTEGER NOT NULL DEFAULT 1 CHECK(level BETWEEN 1 AND 141),
	exp            INTEGER NOT NULL DEFAULT 0 CHECK(exp >= 0),
	max_exp        INTEGER NOT NULL DEFAULT 100 CHECK(max_exp > 0),
	hp             INTEGER NOT NULL CHECK(hp >= 0),
	max_hp         INTEGER NOT NULL CHECK(max_hp > 0),
	mp             INTEGER NOT NULL CHECK(mp >= 0),
	max_mp         INTEGER NOT NULL CHECK(max_mp > 0),
	zed            INTEGER NOT NULL DEFAULT 0 CHECK(zed >= 0),
	map_id         INTEGER NOT NULL DEFAULT 300,
	pos_x          REAL NOT NULL DEFAULT 151.0,
	pos_y          REAL NOT NULL DEFAULT 606.0,
	stat_str       INTEGER NOT NULL DEFAULT 5 CHECK(stat_str >= 0),
	stat_dex       INTEGER NOT NULL DEFAULT 5 CHECK(stat_dex >= 0),
	stat_int       INTEGER NOT NULL DEFAULT 5 CHECK(stat_int >= 0),
	stat_vit       INTEGER NOT NULL DEFAULT 5 CHECK(stat_vit >= 0),
	stat_luck      INTEGER NOT NULL DEFAULT 5 CHECK(stat_luck >= 0),
	stat_wis       INTEGER NOT NULL DEFAULT 5 CHECK(stat_wis >= 0),
	bonus_stats    INTEGER NOT NULL DEFAULT 0 CHECK(bonus_stats >= 0),
	skill_points   INTEGER NOT NULL DEFAULT 0 CHECK(skill_points >= 0),
	hair_id        INTEGER NOT NULL DEFAULT 0,
	face_id        INTEGER NOT NULL DEFAULT 0,
	shirt_id       INTEGER NOT NULL DEFAULT 0,
	bottom_id      INTEGER NOT NULL DEFAULT 0,
	tutorial_step  INTEGER NOT NULL DEFAULT 1 CHECK(tutorial_step >= 0),
	created_at     TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at     TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
	UNIQUE(account_id, slot)
);

CREATE INDEX IF NOT EXISTS idx_characters_account_id ON characters(account_id);

CREATE TABLE IF NOT EXISTS character_items (
	uid           INTEGER PRIMARY KEY AUTOINCREMENT,
	char_id       INTEGER NOT NULL REFERENCES characters(char_id) ON DELETE CASCADE,
	item_id       INTEGER NOT NULL CHECK(item_id > 0),
	container     INTEGER NOT NULL CHECK(container IN (0, 1, 2, 3)),
	slot          INTEGER NOT NULL CHECK(slot >= 0),
	count         INTEGER NOT NULL CHECK(count > 0),
	enchant_level INTEGER NOT NULL DEFAULT 0 CHECK(enchant_level BETWEEN 0 AND 10),
	rare_type     INTEGER NOT NULL DEFAULT 0 CHECK(rare_type BETWEEN 0 AND 3),
	options_json  TEXT NOT NULL DEFAULT '[]',
	UNIQUE(char_id, container, slot)
);

CREATE INDEX IF NOT EXISTS idx_character_items_char_id ON character_items(char_id);

CREATE TABLE IF NOT EXISTS character_quests (
	char_id         INTEGER NOT NULL REFERENCES characters(char_id) ON DELETE CASCADE,
	quest_id        INTEGER NOT NULL,
	status          TEXT NOT NULL CHECK(status IN ('active', 'ready', 'completed')),
	progress        INTEGER NOT NULL DEFAULT 0 CHECK(progress >= 0),
	objectives_json TEXT NOT NULL DEFAULT '{}',
	expires_at_ms   INTEGER NOT NULL DEFAULT 0,
	updated_at      TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
	PRIMARY KEY (char_id, quest_id)
);

CREATE TABLE IF NOT EXISTS character_skills (
	char_id   INTEGER NOT NULL REFERENCES characters(char_id) ON DELETE CASCADE,
	skill_id  INTEGER NOT NULL,
	level     INTEGER NOT NULL DEFAULT 1 CHECK(level BETWEEN 1 AND 50),
	PRIMARY KEY (char_id, skill_id)
);

CREATE TABLE IF NOT EXISTS character_friends (
	char_id        INTEGER NOT NULL REFERENCES characters(char_id) ON DELETE CASCADE,
	friend_char_id INTEGER NOT NULL REFERENCES characters(char_id) ON DELETE CASCADE,
	relation_type  INTEGER NOT NULL DEFAULT 1 CHECK(relation_type IN (1, 2)),
	created_at     TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
	PRIMARY KEY (char_id, friend_char_id),
	CHECK (char_id <> friend_char_id)
);

CREATE TABLE IF NOT EXISTS account_warehouse_meta (
	account_id    INTEGER PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
	warehouse_zed INTEGER NOT NULL DEFAULT 0 CHECK(warehouse_zed >= 0),
	bags          INTEGER NOT NULL DEFAULT 1 CHECK(bags BETWEEN 1 AND 5),
	updated_at    TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS account_warehouse (
	uid           INTEGER PRIMARY KEY AUTOINCREMENT,
	account_id    INTEGER NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
	slot          INTEGER NOT NULL CHECK(slot >= 0),
	item_id       INTEGER NOT NULL CHECK(item_id > 0),
	count         INTEGER NOT NULL CHECK(count > 0),
	enchant_level INTEGER NOT NULL DEFAULT 0 CHECK(enchant_level BETWEEN 0 AND 10),
	rare_type     INTEGER NOT NULL DEFAULT 0 CHECK(rare_type BETWEEN 0 AND 3),
	options_json  TEXT NOT NULL DEFAULT '[]',
	updated_at    TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
	UNIQUE(account_id, slot)
);

CREATE INDEX IF NOT EXISTS idx_account_warehouse_account_id ON account_warehouse(account_id);

CREATE TABLE IF NOT EXISTS guilds (
	id             INTEGER PRIMARY KEY AUTOINCREMENT,
	name           TEXT NOT NULL UNIQUE COLLATE NOCASE CHECK(LENGTH(TRIM(name)) BETWEEN 2 AND 16),
	leader_char_id INTEGER NOT NULL,
	notice         TEXT NOT NULL DEFAULT '',
	emblem         BLOB,
	created_at     TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS guild_members (
	guild_id  INTEGER NOT NULL REFERENCES guilds(id) ON DELETE CASCADE,
	char_id   INTEGER NOT NULL UNIQUE REFERENCES characters(char_id) ON DELETE CASCADE,
	rank      INTEGER NOT NULL DEFAULT 1 CHECK(rank BETWEEN 1 AND 5),
	nickname  TEXT NOT NULL DEFAULT '',
	joined_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
	PRIMARY KEY (guild_id, char_id)
);

CREATE INDEX IF NOT EXISTS idx_guild_members_guild_id ON guild_members(guild_id);

CREATE TABLE IF NOT EXISTS character_pets (
	uid         INTEGER PRIMARY KEY AUTOINCREMENT,
	char_id     INTEGER NOT NULL REFERENCES characters(char_id) ON DELETE CASCADE,
	pet_item_id INTEGER NOT NULL CHECK(pet_item_id > 0),
	pet_id      INTEGER NOT NULL DEFAULT 0 CHECK(pet_id BETWEEN 0 AND 33),
	name        TEXT NOT NULL DEFAULT '',
	level       INTEGER NOT NULL DEFAULT 1 CHECK(level >= 1),
	exp         INTEGER NOT NULL DEFAULT 0 CHECK(exp >= 0),
	satiety     INTEGER NOT NULL DEFAULT 100 CHECK(satiety BETWEEN 0 AND 100),
	is_active   INTEGER NOT NULL DEFAULT 0 CHECK(is_active IN (0, 1)),
	created_at  TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_character_pets_char_id ON character_pets(char_id);

CREATE TABLE IF NOT EXISTS character_pt_missions (
	char_id      INTEGER NOT NULL REFERENCES characters(char_id) ON DELETE CASCADE,
	mission_id   INTEGER NOT NULL CHECK(mission_id > 0),
	status       TEXT NOT NULL DEFAULT 'active' CHECK(status IN ('active', 'ready', 'completed')),
	progress     INTEGER NOT NULL DEFAULT 0 CHECK(progress >= 0),
	completed_at TEXT,
	updated_at   TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
	PRIMARY KEY (char_id, mission_id)
);

CREATE TABLE IF NOT EXISTS auction_listings (
	id             INTEGER PRIMARY KEY AUTOINCREMENT,
	seller_char_id INTEGER NOT NULL REFERENCES characters(char_id) ON DELETE CASCADE,
	seller_name    TEXT NOT NULL DEFAULT '',
	item_id        INTEGER NOT NULL CHECK(item_id > 0),
	count          INTEGER NOT NULL CHECK(count > 0),
	enchant_level  INTEGER NOT NULL DEFAULT 0 CHECK(enchant_level BETWEEN 0 AND 10),
	rare_type      INTEGER NOT NULL DEFAULT 0 CHECK(rare_type BETWEEN 0 AND 3),
	options_json   TEXT NOT NULL DEFAULT '[]',
	container      INTEGER NOT NULL DEFAULT 3 CHECK(container IN (0, 1, 2, 3)),
	price_zed      INTEGER NOT NULL CHECK(price_zed > 0 AND price_zed <= 2147483647),
	fee_paid       INTEGER NOT NULL DEFAULT 0 CHECK(fee_paid >= 0),
	status         TEXT NOT NULL DEFAULT 'active' CHECK(status IN ('active', 'sold', 'cancelled', 'expired')),
	created_at     TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
	expires_at     TEXT NOT NULL,
	buyer_char_id  INTEGER REFERENCES characters(char_id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_auction_listings_status_expires ON auction_listings(status, expires_at);
CREATE INDEX IF NOT EXISTS idx_auction_listings_status_created_id ON auction_listings(status, created_at DESC, id DESC, expires_at);
CREATE INDEX IF NOT EXISTS idx_auction_listings_seller ON auction_listings(seller_char_id, status);
CREATE INDEX IF NOT EXISTS idx_auction_listings_item ON auction_listings(item_id, status);
CREATE INDEX IF NOT EXISTS idx_auction_listings_item_status_created ON auction_listings(item_id, status, created_at DESC, id DESC, expires_at);

CREATE TABLE IF NOT EXISTS mail_messages (
	id                INTEGER PRIMARY KEY AUTOINCREMENT,
	sender_char_id    INTEGER NOT NULL DEFAULT 0,
	sender_name       TEXT NOT NULL DEFAULT '',
	recipient_char_id INTEGER NOT NULL REFERENCES characters(char_id) ON DELETE CASCADE,
	subject           TEXT NOT NULL DEFAULT '',
	body              TEXT NOT NULL DEFAULT '',
	zed_amount        INTEGER NOT NULL DEFAULT 0 CHECK(zed_amount >= 0 AND zed_amount <= 2147483647),
	item_json         TEXT NOT NULL DEFAULT '',
	is_read           INTEGER NOT NULL DEFAULT 0 CHECK(is_read IN (0, 1)),
	is_claimed        INTEGER NOT NULL DEFAULT 0 CHECK(is_claimed IN (0, 1)),
	created_at        TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_mail_messages_recipient ON mail_messages(recipient_char_id, created_at DESC);

CREATE TABLE IF NOT EXISTS player_stores (
	store_id      INTEGER PRIMARY KEY AUTOINCREMENT,
	owner_char_id INTEGER NOT NULL UNIQUE REFERENCES characters(char_id) ON DELETE CASCADE,
	owner_name    TEXT NOT NULL DEFAULT '',
	title         TEXT NOT NULL CHECK(LENGTH(TRIM(title)) BETWEEN 1 AND 64),
	map_id        INTEGER NOT NULL CHECK(map_id = 994),
	x             REAL NOT NULL DEFAULT 0,
	y             REAL NOT NULL DEFAULT 0,
	status        TEXT NOT NULL DEFAULT 'open' CHECK(status IN ('open', 'closed')),
	created_at    TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at    TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_player_stores_map_status ON player_stores(map_id, status);

CREATE TABLE IF NOT EXISTS player_store_items (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	store_id      INTEGER NOT NULL REFERENCES player_stores(store_id) ON DELETE CASCADE,
	slot          INTEGER NOT NULL CHECK(slot >= 0),
	item_uid      INTEGER NOT NULL UNIQUE,
	item_id       INTEGER NOT NULL CHECK(item_id > 0),
	container     INTEGER NOT NULL DEFAULT 3 CHECK(container IN (0, 1, 2, 3)),
	count         INTEGER NOT NULL CHECK(count > 0),
	enchant_level INTEGER NOT NULL DEFAULT 0 CHECK(enchant_level BETWEEN 0 AND 10),
	rare_type     INTEGER NOT NULL DEFAULT 0 CHECK(rare_type BETWEEN 0 AND 3),
	options_json  TEXT NOT NULL DEFAULT '[]',
	price_zed     INTEGER NOT NULL CHECK(price_zed > 0 AND price_zed <= 2147483647),
	UNIQUE(store_id, slot)
);

CREATE INDEX IF NOT EXISTS idx_player_store_items_store ON player_store_items(store_id);

CREATE TABLE IF NOT EXISTS pvp_rankings (
	char_id    INTEGER PRIMARY KEY REFERENCES characters(char_id) ON DELETE CASCADE,
	points     INTEGER NOT NULL DEFAULT 0 CHECK(points >= 0),
	wins       INTEGER NOT NULL DEFAULT 0 CHECK(wins >= 0),
	losses     INTEGER NOT NULL DEFAULT 0 CHECK(losses >= 0),
	draws      INTEGER NOT NULL DEFAULT 0 CHECK(draws >= 0),
	rank_level INTEGER NOT NULL DEFAULT 1 CHECK(rank_level BETWEEN 1 AND 24),
	updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_pvp_rankings_points ON pvp_rankings(points DESC, wins DESC, char_id ASC);

CREATE TABLE IF NOT EXISTS gvg_records (
	id              INTEGER PRIMARY KEY AUTOINCREMENT,
	guild_a_id      INTEGER NOT NULL REFERENCES guilds(id) ON DELETE CASCADE,
	guild_b_id      INTEGER NOT NULL REFERENCES guilds(id) ON DELETE CASCADE,
	score_a         INTEGER NOT NULL DEFAULT 0 CHECK(score_a >= 0),
	score_b         INTEGER NOT NULL DEFAULT 0 CHECK(score_b >= 0),
	winner_guild_id INTEGER NOT NULL DEFAULT 0,
	finished_at     TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
	CHECK(guild_a_id <> guild_b_id)
);

CREATE INDEX IF NOT EXISTS idx_gvg_records_finished ON gvg_records(finished_at DESC);

CREATE TABLE IF NOT EXISTS character_monsterbook (
	char_id     INTEGER NOT NULL REFERENCES characters(char_id) ON DELETE CASCADE,
	mob_id      INTEGER NOT NULL CHECK(mob_id > 0),
	kills       INTEGER NOT NULL DEFAULT 0 CHECK(kills >= 0),
	unlocked_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
	PRIMARY KEY (char_id, mob_id)
);

CREATE TABLE IF NOT EXISTS character_monsterbook_cards (
	char_id       INTEGER NOT NULL REFERENCES characters(char_id) ON DELETE CASCADE,
	mob_id        INTEGER NOT NULL CHECK(mob_id > 0),
	card_item_id  INTEGER NOT NULL CHECK(card_item_id > 0),
	count         INTEGER NOT NULL DEFAULT 1 CHECK(count >= 1),
	registered_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
	PRIMARY KEY (char_id, card_item_id)
);

CREATE INDEX IF NOT EXISTS idx_character_monsterbook_cards_char_mob
	ON character_monsterbook_cards(char_id, mob_id, card_item_id);

CREATE TABLE IF NOT EXISTS character_quickslots (
	char_id    INTEGER NOT NULL REFERENCES characters(char_id) ON DELETE CASCADE,
	slot       INTEGER NOT NULL CHECK(slot BETWEEN 0 AND 3),
	kind       TEXT NOT NULL CHECK(kind IN ('item', 'skill')),
	target_id  INTEGER NOT NULL CHECK(target_id > 0),
	updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
	PRIMARY KEY (char_id, slot)
);

CREATE TABLE IF NOT EXISTS character_memory_stones (
	char_id    INTEGER NOT NULL REFERENCES characters(char_id) ON DELETE CASCADE,
	slot       INTEGER NOT NULL CHECK(slot BETWEEN 0 AND 9),
	map_id     INTEGER NOT NULL CHECK(map_id > 0 AND map_id <> 999),
	x          REAL NOT NULL DEFAULT 0,
	y          REAL NOT NULL DEFAULT 0,
	label      TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
	PRIMARY KEY (char_id, slot)
);
`

func initSchema(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, initPragmasSQL); err != nil {
		return fmt.Errorf("apply sqlite pragmas: %w", err)
	}
	if _, err := db.ExecContext(ctx, schemaSQL); err != nil {
		return fmt.Errorf("init sqlite schema: %w", err)
	}
	if err := ensureQuestObjectivesColumn(ctx, db); err != nil {
		return err
	}
	if err := ensureMonsterBookCardCountColumn(ctx, db); err != nil {
		return err
	}
	return nil
}

// ensureQuestObjectivesColumn applies an idempotent migration adding objectives_json
// to pre-existing Wave 1 character_quests tables without touching existing rows.
func ensureQuestObjectivesColumn(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, `PRAGMA table_info(character_quests)`)
	if err != nil {
		return fmt.Errorf("inspect character_quests columns: %w", err)
	}
	hasObjCol := false
	hasExpCol := false
	for rows.Next() {
		var (
			cid        int
			name       string
			colType    string
			notNull    int
			dfltValue  sql.NullString
			primaryKey int
		)
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dfltValue, &primaryKey); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan character_quests column info: %w", err)
		}
		if name == "objectives_json" {
			hasObjCol = true
		}
		if name == "expires_at_ms" {
			hasExpCol = true
		}
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close pragma table_info: %w", err)
	}
	if !hasObjCol {
		if _, err := db.ExecContext(ctx, `ALTER TABLE character_quests ADD COLUMN objectives_json TEXT NOT NULL DEFAULT '{}'`); err != nil {
			return fmt.Errorf("migrate character_quests.objectives_json: %w", err)
		}
	}
	if !hasExpCol {
		if _, err := db.ExecContext(ctx, `ALTER TABLE character_quests ADD COLUMN expires_at_ms INTEGER NOT NULL DEFAULT 0`); err != nil {
			return fmt.Errorf("migrate character_quests.expires_at_ms: %w", err)
		}
	}
	return nil
}

// ensureMonsterBookCardCountColumn applies an idempotent migration adding count
// to pre-existing character_monsterbook_cards tables without touching existing rows.
func ensureMonsterBookCardCountColumn(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, `PRAGMA table_info(character_monsterbook_cards)`)
	if err != nil {
		return fmt.Errorf("inspect character_monsterbook_cards columns: %w", err)
	}
	hasCount := false
	for rows.Next() {
		var (
			cid        int
			name       string
			colType    string
			notNull    int
			dfltValue  sql.NullString
			primaryKey int
		)
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dfltValue, &primaryKey); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan character_monsterbook_cards column info: %w", err)
		}
		if name == "count" {
			hasCount = true
		}
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close pragma table_info(character_monsterbook_cards): %w", err)
	}
	if !hasCount {
		if _, err := db.ExecContext(ctx, `ALTER TABLE character_monsterbook_cards ADD COLUMN count INTEGER NOT NULL DEFAULT 1`); err != nil {
			return fmt.Errorf("migrate character_monsterbook_cards.count: %w", err)
		}
	}
	return nil
}
