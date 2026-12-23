package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	_ "modernc.org/sqlite"

	"wonder-world/server/internal/auth"
	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
)

const (
	MaxSlotsPerAccount = 3
	MaxZed             = 2147483647
	WarehouseSlotsBag  = 20
	WarehouseMaxBags   = 5

	// Item containers (docs/25 §7.1):
	// Container 4 (Cash bag) is strictly banned by SQL CHECK constraint (anti-P2W).
	ContainerEquipped         = 0
	ContainerCosmeticWardrobe = 1 // 0 combat stats, cosmetic-only
	ContainerEquip            = 2
	ContainerEtc              = 3

	// Friend relation types.
	RelationFriend  = 1
	RelationBlocked = 2

	// Guild ranks (docs/25 §5.2).
	GuildRankMember     = 1
	GuildRankSenior     = 2
	GuildRankElder      = 3
	GuildRankViceMaster = 4
	GuildRankMaster     = 5
)

var (
	ErrInvalidName           = errors.New("nome de personagem inválido (use 2 a 16 letras, números, '_' ou '-')")
	ErrNameTaken             = errors.New("nome já está em uso")
	ErrInvalidSlot           = errors.New("slot de personagem inválido (use 0 a 2)")
	ErrSlotOccupied          = errors.New("slot já ocupado")
	ErrMaxSlotsReached       = errors.New("limite máximo de 3 personagens atingido")
	ErrCharNotFound          = errors.New("personagem não encontrado")
	ErrInsufficientZed       = errors.New("zed insuficiente")
	ErrItemNotFound          = errors.New("item não encontrado")
	ErrInvalidAmount         = errors.New("quantidade inválida")
	ErrForbiddenContainer    = errors.New("container proibido pela política anti-P2W")
	ErrWarehouseSlotOccupied = errors.New("slot do armazém já ocupado")
	ErrWarehouseFull         = errors.New("armazém cheio")
	ErrGuildNotFound         = errors.New("guilda não encontrada")
	ErrGuildNameTaken        = errors.New("nome de guilda já está em uso")
	ErrInvalidGuildName      = errors.New("nome de guilda inválido (use 2 a 16 caracteres)")
	ErrAlreadyInGuild        = errors.New("personagem já pertence a uma guilda")
	ErrNotInGuild            = errors.New("personagem não pertence a esta guilda")
	ErrInvalidGuildRank      = errors.New("cargo de guilda inválido")
	ErrCannotRemoveLeader    = errors.New("líder da guilda não pode sair sem transferir liderança ou dissolver")
	ErrPetNotFound           = errors.New("pet não encontrado")
)

type Account struct {
	ID           int    `json:"id"`
	Username     string `json:"username"`
	PasswordHash string `json:"password_hash"`
	Salt         string `json:"salt"`
	IsGM         bool   `json:"is_gm"`
}

type StoredQuest struct {
	QuestID     int            `json:"quest_id"`
	Status      string         `json:"status"` // "active" | "ready" | "completed"
	Progress    int            `json:"progress"`
	Objectives  map[string]int `json:"objectives,omitempty"`
	ExpiresAtMs int64          `json:"expires_at_ms,omitempty"`
}

// ItemOption represents a single bonus option on a rare/crafted item instance.
type ItemOption struct {
	Type  int `json:"type"`
	Value int `json:"value"`
}

// ItemInstance represents a normalized row in character_items.
type ItemInstance struct {
	UID          int64        `json:"uid"`
	ItemID       int          `json:"item_id"`
	Container    int          `json:"container"` // 0=Equipped, 1=CosmeticWardrobe, 2=Equip, 3=Etc
	Slot         int          `json:"slot"`
	Count        int          `json:"count"`
	EnchantLevel int          `json:"enchant_level"`
	RareType     int          `json:"rare_type"`
	Options      []ItemOption `json:"options,omitempty"`
}

type Character struct {
	CharID       int                  `json:"char_id"`
	AccountID    int                  `json:"account_id"`
	Slot         int                  `json:"slot"`
	Name         string               `json:"name"`
	ClassID      int                  `json:"class_id"`
	ClassName    string               `json:"class_name"`
	Gender       int                  `json:"gender"`
	JobTier      int                  `json:"job_tier"`
	Job2ID       int                  `json:"job2_id"`
	Job3ID       int                  `json:"job3_id"`
	Level        int                  `json:"level"`
	Exp          int                  `json:"exp"`
	MaxExp       int                  `json:"max_exp"`
	HP           int                  `json:"hp"`
	MaxHP        int                  `json:"max_hp"`
	MP           int                  `json:"mp"`
	MaxMP        int                  `json:"max_mp"`
	Zed          int                  `json:"zed"`
	MapID        int                  `json:"map_id"`
	X            float64              `json:"x"`
	Y            float64              `json:"y"`
	Stats        protocol.Stats       `json:"stats"`
	BonusStats   int                  `json:"bonus_stats"`
	SkillPoints  int                  `json:"skill_points"`
	Equipped     []int                `json:"equipped"`
	Appearance   protocol.Appearance  `json:"appearance"`
	Inventory    []protocol.ItemStack `json:"inventory"`
	Items        []ItemInstance       `json:"items,omitempty"`
	TutorialStep int                  `json:"tutorial_step"`
	Quests       map[int]*StoredQuest `json:"quests"`
	Skills       map[int]int          `json:"skills,omitempty"`

	// Unexported baseline snapshots recorded on load/create to keep legacy
	// Equipped/Inventory mutations and normalized Items mutations 100% synchronized.
	hasSyncBaseline bool
	syncedEquipped  []int
	syncedInventory []protocol.ItemStack
	syncedItems     []ItemInstance
}

// Clone returns a deep copy of Character safe for concurrent mutation outside Store.
func (c *Character) Clone() *Character {
	if c == nil {
		return nil
	}
	cp := *c
	cp.Equipped = append([]int(nil), c.Equipped...)
	cp.Inventory = append([]protocol.ItemStack(nil), c.Inventory...)
	cp.Items = cloneItemInstances(c.Items)
	cp.Quests = make(map[int]*StoredQuest, len(c.Quests))
	for k, v := range c.Quests {
		if v != nil {
			qcp := *v
			if v.Objectives != nil {
				qcp.Objectives = make(map[string]int, len(v.Objectives))
				for ok, ov := range v.Objectives {
					qcp.Objectives[ok] = ov
				}
			}
			cp.Quests[k] = &qcp
		}
	}
	if c.Skills != nil {
		cp.Skills = make(map[int]int, len(c.Skills))
		for k, v := range c.Skills {
			cp.Skills[k] = v
		}
	}
	cp.syncedEquipped = append([]int(nil), c.syncedEquipped...)
	cp.syncedInventory = append([]protocol.ItemStack(nil), c.syncedInventory...)
	cp.syncedItems = cloneItemInstances(c.syncedItems)
	return &cp
}

func (c *Character) Summary() protocol.CharacterSummary {
	equipped := append([]int(nil), c.Equipped...)
	if equipped == nil {
		equipped = []int{}
	}
	return protocol.CharacterSummary{
		CharID:     c.CharID,
		Slot:       c.Slot,
		Name:       c.Name,
		ClassID:    c.ClassID,
		ClassName:  c.ClassName,
		Gender:     c.Gender,
		Level:      c.Level,
		Exp:        c.Exp,
		MaxExp:     c.MaxExp,
		HP:         c.HP,
		MaxHP:      c.MaxHP,
		MP:         c.MP,
		MaxMP:      c.MaxMP,
		Zed:        c.Zed,
		MapID:      c.MapID,
		X:          c.X,
		Y:          c.Y,
		Stats:      c.Stats,
		Equipped:   equipped,
		Appearance: c.Appearance,
	}
}

// SyncLegacyViews updates Equipped and Inventory slices from normalized Items.
func (c *Character) SyncLegacyViews() {
	if c == nil {
		return
	}
	c.Equipped, c.Inventory = deriveLegacyFromItems(c.Items)
}

func (c *Character) recordSyncBaseline() {
	c.hasSyncBaseline = true
	c.syncedEquipped = append([]int(nil), c.Equipped...)
	c.syncedInventory = append([]protocol.ItemStack(nil), c.Inventory...)
	c.syncedItems = cloneItemInstances(c.Items)
}

// legacyJSONState matches the pre-SQLite wonderworld_db.json layout for transparent migration.
type legacyJSONState struct {
	NextAccountID int                 `json:"next_account_id"`
	NextCharID    int                 `json:"next_char_id"`
	Accounts      map[string]*Account `json:"accounts"`
	Characters    map[int]*Character  `json:"characters"`
}

// storeStmts caches prepared SQL statements to eliminate repeated sqlite3_prepare_v3
// parsing overhead on hot read and write paths.
type storeStmts struct {
	// Read statements (prepared on readDB)
	getCharByID             *sql.Stmt
	getCharByAcctName       *sql.Stmt
	getCharByGlobalName     *sql.Stmt
	getCharItems            *sql.Stmt
	getCharQuests           *sql.Stmt
	getCharSkills           *sql.Stmt
	auctionCountActive      *sql.Stmt
	auctionListActive       *sql.Stmt
	auctionCountActiveItem  *sql.Stmt
	auctionListActiveItem   *sql.Stmt
	mailListCount           *sql.Stmt
	mailListPage            *sql.Stmt
	playerStoreListOpen     *sql.Stmt
	playerStoreGetByID      *sql.Stmt
	playerStoreItemsByStore *sql.Stmt
	pvpGetRanking           *sql.Stmt
	pvpLeaderboard          *sql.Stmt
	monsterBookList         *sql.Stmt
	monsterBookCardsList    *sql.Stmt
	quickslotList           *sql.Stmt
	memoryStoneList         *sql.Stmt

	// Write/Tx statements (prepared on primary write db with MaxOpenConns=1)
	updateChar                *sql.Stmt
	txSelectItemsFull         *sql.Stmt
	txDeleteItemSlot          *sql.Stmt
	txUpsertItem              *sql.Stmt
	txSelectQuestsFull        *sql.Stmt
	txDeleteQuest             *sql.Stmt
	txUpsertQuest             *sql.Stmt
	txSelectSkillsFull        *sql.Stmt
	txDeleteSkill             *sql.Stmt
	txUpsertSkill             *sql.Stmt
	txSelectCharZed           *sql.Stmt
	txUpdateCharZed           *sql.Stmt
	txDeleteItemByUID         *sql.Stmt
	txSelectUsedSlots         *sql.Stmt
	txInsertItem              *sql.Stmt
	txSelectCharIDByName      *sql.Stmt
	txSelectCharNameZed       *sql.Stmt
	txSelectCharItemByUID     *sql.Stmt
	txDecrementCharItemCount  *sql.Stmt
	txAuctionSelectByID       *sql.Stmt
	txAuctionMarkSold         *sql.Stmt
	txAuctionInsert           *sql.Stmt
	txMailCountInbox          *sql.Stmt
	txMailInsert              *sql.Stmt
	txMailSelectForClaim      *sql.Stmt
	txMailMarkClaimed         *sql.Stmt
	txPlayerStoreSelectStatus *sql.Stmt
	txPlayerStoreItemByID     *sql.Stmt
	txPlayerStoreItemByUID    *sql.Stmt
	txPlayerStoreDeleteItem   *sql.Stmt
	txPlayerStoreDecItem      *sql.Stmt
	txPlayerStoreHasItems     *sql.Stmt
	txPlayerStoreClose        *sql.Stmt
	txPvPSelectCharAndRank    *sql.Stmt
	txPvPUpsertRanking        *sql.Stmt
	txMonsterBookUpsert       *sql.Stmt
	txMonsterBookCardInsert   *sql.Stmt
	txMonsterBookCardIncr     *sql.Stmt
	txQuickslotUpsert         *sql.Stmt
	txQuickslotDelete         *sql.Stmt
	txMemoryStoneUpsert       *sql.Stmt
}

func (st *storeStmts) close() {
	all := []*sql.Stmt{
		st.getCharByID, st.getCharByAcctName, st.getCharByGlobalName,
		st.getCharItems, st.getCharQuests, st.getCharSkills,
		st.auctionCountActive, st.auctionListActive, st.auctionCountActiveItem, st.auctionListActiveItem,
		st.mailListCount, st.mailListPage,
		st.playerStoreListOpen, st.playerStoreGetByID, st.playerStoreItemsByStore,
		st.pvpGetRanking, st.pvpLeaderboard, st.monsterBookList, st.monsterBookCardsList, st.quickslotList, st.memoryStoneList,
		st.updateChar,
		st.txSelectItemsFull, st.txDeleteItemSlot, st.txUpsertItem,
		st.txSelectQuestsFull, st.txDeleteQuest, st.txUpsertQuest,
		st.txSelectSkillsFull, st.txDeleteSkill, st.txUpsertSkill,
		st.txSelectCharZed, st.txUpdateCharZed, st.txDeleteItemByUID,
		st.txSelectUsedSlots, st.txInsertItem,
		st.txSelectCharIDByName, st.txSelectCharNameZed, st.txSelectCharItemByUID, st.txDecrementCharItemCount,
		st.txAuctionSelectByID, st.txAuctionMarkSold, st.txAuctionInsert,
		st.txMailCountInbox, st.txMailInsert, st.txMailSelectForClaim, st.txMailMarkClaimed,
		st.txPlayerStoreSelectStatus, st.txPlayerStoreItemByID, st.txPlayerStoreItemByUID,
		st.txPlayerStoreDeleteItem, st.txPlayerStoreDecItem, st.txPlayerStoreHasItems, st.txPlayerStoreClose,
		st.txPvPSelectCharAndRank, st.txPvPUpsertRanking,
		st.txMonsterBookUpsert, st.txMonsterBookCardInsert, st.txMonsterBookCardIncr, st.txQuickslotUpsert, st.txQuickslotDelete, st.txMemoryStoneUpsert,
	}
	for _, s := range all {
		if s != nil {
			_ = s.Close()
		}
	}
}

// Store provides thread-safe, ACID SQLite WAL persistence for accounts, characters, items, quests, skills, and friends.
type Store struct {
	writeMu sync.Mutex
	path    string
	db      *sql.DB
	readDB  *sql.DB
	stmts   storeStmts
}

// Open initializes the SQLite WAL persistent store at path (or in-memory if path == "" or ":memory:").
// If path ends in ".json", it maps to the sibling ".db" file and transparently migrates any existing
// legacy JSON database inside an ACID transaction on first open.
// Pre-seeds accounts wk3r (GM=true) and dummy (GM=false) if missing.
func Open(path string) (*Store, error) {
	var (
		sqlitePath string
		legacyJSON string
		inMemory   bool
	)

	trimmed := strings.TrimSpace(path)
	switch {
	case trimmed == "" || trimmed == ":memory:":
		inMemory = true
	case strings.EqualFold(filepath.Ext(trimmed), ".json"):
		legacyJSON = trimmed
		sqlitePath = strings.TrimSuffix(trimmed, filepath.Ext(trimmed)) + ".db"
	default:
		sqlitePath = trimmed
	}

	dsn, err := buildSQLiteDSN(sqlitePath, inMemory)
	if err != nil {
		return nil, err
	}

	if !inMemory {
		dir := filepath.Dir(sqlitePath)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("mkdir db dir: %w", err)
		}
	}

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", sqlitePath, err)
	}

	// Single dedicated connection for writes guarantees prepared tx statements always hit
	// the cached driver.Stmt on that connection with zero sqlite3_prepare_v3 churn.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	ctx := context.Background()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite %s: %w", sqlitePath, err)
	}

	if err := initSchema(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}

	readDB := db
	if !inMemory {
		rdb, err := sql.Open("sqlite", dsn)
		if err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("open sqlite read pool %s: %w", sqlitePath, err)
		}
		readConns := runtime.NumCPU()
		if readConns < 8 {
			readConns = 8
		}
		if readConns > 32 {
			readConns = 32
		}
		rdb.SetMaxOpenConns(readConns)
		rdb.SetMaxIdleConns(readConns)
		if err := rdb.PingContext(ctx); err != nil {
			_ = rdb.Close()
			_ = db.Close()
			return nil, fmt.Errorf("ping sqlite read pool %s: %w", sqlitePath, err)
		}
		readDB = rdb
	}

	s := &Store{
		path:   sqlitePath,
		db:     db,
		readDB: readDB,
	}

	if err := s.prepareHotStatements(ctx); err != nil {
		_ = s.Close()
		return nil, err
	}

	if legacyJSON != "" {
		if err := s.migrateLegacyJSONIfPresent(ctx, legacyJSON); err != nil {
			_ = s.Close()
			return nil, err
		}
	}

	if err := s.SeedDefaultAccounts(); err != nil {
		_ = s.Close()
		return nil, err
	}

	return s, nil
}

func (s *Store) prepareHotStatements(ctx context.Context) error {
	prep := func(db *sql.DB, dst **sql.Stmt, query string) error {
		st, err := db.PrepareContext(ctx, query)
		if err != nil {
			return fmt.Errorf("prepare statement: %w", err)
		}
		*dst = st
		return nil
	}

	if err := prep(s.readDB, &s.stmts.getCharByID, selectCharacterBaseSQL+` WHERE char_id = ? LIMIT 1`); err != nil {
		return err
	}
	if err := prep(s.readDB, &s.stmts.getCharByAcctName, selectCharacterBaseSQL+` WHERE account_id = ? AND name = ? COLLATE NOCASE LIMIT 1`); err != nil {
		return err
	}
	if err := prep(s.readDB, &s.stmts.getCharByGlobalName, selectCharacterBaseSQL+` WHERE name = ? COLLATE NOCASE LIMIT 1`); err != nil {
		return err
	}
	if err := prep(s.readDB, &s.stmts.getCharItems, `
		SELECT uid, item_id, container, slot, count, enchant_level, rare_type, options_json
		FROM character_items
		WHERE char_id = ?
		ORDER BY container ASC, slot ASC`); err != nil {
		return err
	}
	if err := prep(s.readDB, &s.stmts.getCharQuests, `
		SELECT quest_id, status, progress, objectives_json, expires_at_ms
		FROM character_quests
		WHERE char_id = ?
		ORDER BY quest_id ASC`); err != nil {
		return err
	}
	if err := prep(s.readDB, &s.stmts.getCharSkills, `
		SELECT skill_id, level
		FROM character_skills
		WHERE char_id = ?
		ORDER BY skill_id ASC`); err != nil {
		return err
	}

	if err := prep(s.db, &s.stmts.updateChar, `
		UPDATE characters SET
			slot = ?,
			name = ?,
			class_id = ?,
			class_name = ?,
			gender = ?,
			job_tier = ?,
			job2_id = ?,
			job3_id = ?,
			level = ?,
			exp = ?,
			max_exp = ?,
			hp = ?,
			max_hp = ?,
			mp = ?,
			max_mp = ?,
			zed = ?,
			map_id = ?,
			pos_x = ?,
			pos_y = ?,
			stat_str = ?,
			stat_dex = ?,
			stat_int = ?,
			stat_vit = ?,
			stat_luck = ?,
			stat_wis = ?,
			bonus_stats = ?,
			skill_points = ?,
			hair_id = ?,
			face_id = ?,
			shirt_id = ?,
			bottom_id = ?,
			tutorial_step = ?,
			updated_at = CURRENT_TIMESTAMP
		WHERE char_id = ?`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txSelectItemsFull, `
		SELECT container, slot, item_id, count, enchant_level, rare_type, options_json
		FROM character_items
		WHERE char_id = ?`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txDeleteItemSlot, `DELETE FROM character_items WHERE char_id = ? AND container = ? AND slot = ?`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txUpsertItem, `
		INSERT INTO character_items (char_id, item_id, container, slot, count, enchant_level, rare_type, options_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(char_id, container, slot) DO UPDATE SET
			item_id = excluded.item_id,
			count = excluded.count,
			enchant_level = excluded.enchant_level,
			rare_type = excluded.rare_type,
			options_json = excluded.options_json`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txSelectQuestsFull, `
		SELECT quest_id, status, progress, objectives_json, expires_at_ms
		FROM character_quests
		WHERE char_id = ?`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txDeleteQuest, `DELETE FROM character_quests WHERE char_id = ? AND quest_id = ?`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txUpsertQuest, `
		INSERT INTO character_quests (char_id, quest_id, status, progress, objectives_json, expires_at_ms, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(char_id, quest_id) DO UPDATE SET
			status = excluded.status,
			progress = excluded.progress,
			objectives_json = excluded.objectives_json,
			expires_at_ms = excluded.expires_at_ms,
			updated_at = CURRENT_TIMESTAMP`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txSelectSkillsFull, `
		SELECT skill_id, level
		FROM character_skills
		WHERE char_id = ?`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txDeleteSkill, `DELETE FROM character_skills WHERE char_id = ? AND skill_id = ?`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txUpsertSkill, `
		INSERT INTO character_skills (char_id, skill_id, level)
		VALUES (?, ?, ?)
		ON CONFLICT(char_id, skill_id) DO UPDATE SET level = excluded.level`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txSelectCharZed, `SELECT zed FROM characters WHERE char_id = ?`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txUpdateCharZed, `UPDATE characters SET zed = ?, updated_at = CURRENT_TIMESTAMP WHERE char_id = ?`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txDeleteItemByUID, `DELETE FROM character_items WHERE char_id = ? AND uid = ?`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txSelectUsedSlots, `SELECT slot FROM character_items WHERE char_id = ? AND container = ? ORDER BY slot ASC`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txInsertItem, `
		INSERT INTO character_items (char_id, item_id, container, slot, count, enchant_level, rare_type, options_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`); err != nil {
		return err
	}

	// Wave 3 read statements (prepared on readDB)
	if err := prep(s.readDB, &s.stmts.auctionCountActive, `
		SELECT COUNT(*) FROM auction_listings WHERE status = ? AND expires_at > ?`); err != nil {
		return err
	}
	if err := prep(s.readDB, &s.stmts.auctionListActive, `
		SELECT id, seller_char_id, seller_name, item_id, count, enchant_level, rare_type,
		       options_json, container, price_zed, fee_paid, created_at, expires_at
		FROM auction_listings INDEXED BY idx_auction_listings_status_created_id
		WHERE status = ? AND expires_at > ?
		ORDER BY created_at DESC, id DESC
		LIMIT ? OFFSET ?`); err != nil {
		return err
	}
	if err := prep(s.readDB, &s.stmts.auctionCountActiveItem, `
		SELECT COUNT(*) FROM auction_listings WHERE status = ? AND expires_at > ? AND item_id = ?`); err != nil {
		return err
	}
	if err := prep(s.readDB, &s.stmts.auctionListActiveItem, `
		SELECT id, seller_char_id, seller_name, item_id, count, enchant_level, rare_type,
		       options_json, container, price_zed, fee_paid, created_at, expires_at
		FROM auction_listings INDEXED BY idx_auction_listings_item_status_created
		WHERE status = ? AND expires_at > ? AND item_id = ?
		ORDER BY created_at DESC, id DESC
		LIMIT ? OFFSET ?`); err != nil {
		return err
	}
	if err := prep(s.readDB, &s.stmts.mailListCount, `
		SELECT COUNT(*), COALESCE(SUM(CASE WHEN is_read = 0 THEN 1 ELSE 0 END), 0)
		FROM mail_messages
		WHERE recipient_char_id = ?`); err != nil {
		return err
	}
	if err := prep(s.readDB, &s.stmts.mailListPage, `
		SELECT id, sender_char_id, sender_name, recipient_char_id, subject, body,
		       zed_amount, item_json, is_read, is_claimed, created_at
		FROM mail_messages
		WHERE recipient_char_id = ?
		ORDER BY created_at DESC, id DESC
		LIMIT ? OFFSET ?`); err != nil {
		return err
	}
	if err := prep(s.readDB, &s.stmts.playerStoreListOpen, `
		SELECT store_id, owner_char_id, owner_name, title, map_id, x, y, status, created_at
		FROM player_stores
		WHERE map_id = ? AND status = 'open'
		ORDER BY store_id ASC`); err != nil {
		return err
	}
	if err := prep(s.readDB, &s.stmts.playerStoreGetByID, `
		SELECT store_id, owner_char_id, owner_name, title, map_id, x, y, status, created_at
		FROM player_stores
		WHERE store_id = ? LIMIT 1`); err != nil {
		return err
	}
	if err := prep(s.readDB, &s.stmts.playerStoreItemsByStore, `
		SELECT id, store_id, slot, item_uid, item_id, container, count, enchant_level, rare_type, options_json, price_zed
		FROM player_store_items
		WHERE store_id = ?
		ORDER BY slot ASC`); err != nil {
		return err
	}
	if err := prep(s.readDB, &s.stmts.pvpGetRanking, `
		SELECT c.name, c.class_id, c.level,
		       COALESCE(p.points, 0), COALESCE(p.wins, 0), COALESCE(p.losses, 0),
		       COALESCE(p.draws, 0), COALESCE(p.rank_level, 1), COALESCE(p.updated_at, '')
		FROM characters c
		LEFT JOIN pvp_rankings p ON p.char_id = c.char_id
		WHERE c.char_id = ? LIMIT 1`); err != nil {
		return err
	}
	if err := prep(s.readDB, &s.stmts.pvpLeaderboard, `
		SELECT p.char_id, c.name, c.class_id, c.level, p.points, p.wins, p.losses, p.draws, p.rank_level, p.updated_at
		FROM pvp_rankings p
		INNER JOIN characters c ON c.char_id = p.char_id
		ORDER BY p.points DESC, p.wins DESC, p.char_id ASC
		LIMIT ?`); err != nil {
		return err
	}
	if err := prep(s.readDB, &s.stmts.monsterBookList, `
		SELECT char_id, mob_id, kills, unlocked_at
		FROM character_monsterbook
		WHERE char_id = ?
		ORDER BY mob_id ASC`); err != nil {
		return err
	}
	if err := prep(s.readDB, &s.stmts.monsterBookCardsList, `
		SELECT char_id, mob_id, card_item_id, count, registered_at
		FROM character_monsterbook_cards
		WHERE char_id = ?
		ORDER BY mob_id ASC, card_item_id ASC`); err != nil {
		return err
	}
	if err := prep(s.readDB, &s.stmts.quickslotList, `
		SELECT char_id, slot, kind, target_id, updated_at
		FROM character_quickslots
		WHERE char_id = ?
		ORDER BY slot ASC`); err != nil {
		return err
	}
	if err := prep(s.readDB, &s.stmts.memoryStoneList, `
		SELECT char_id, slot, map_id, x, y, label, updated_at
		FROM character_memory_stones
		WHERE char_id = ?
		ORDER BY slot ASC`); err != nil {
		return err
	}

	// Wave 3 write/tx statements (prepared on primary write db)
	if err := prep(s.db, &s.stmts.txSelectCharIDByName, `SELECT char_id FROM characters WHERE name = ? COLLATE NOCASE LIMIT 1`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txSelectCharNameZed, `SELECT name, zed FROM characters WHERE char_id = ? LIMIT 1`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txSelectCharItemByUID, `
		SELECT item_id, container, count, enchant_level, rare_type, options_json
		FROM character_items
		WHERE uid = ? AND char_id = ?
		LIMIT 1`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txDecrementCharItemCount, `UPDATE character_items SET count = count - ? WHERE uid = ? AND char_id = ? AND count >= ?`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txAuctionSelectByID, `
		SELECT id, seller_char_id, seller_name, item_id, count, enchant_level, rare_type,
		       options_json, container, price_zed, fee_paid, status, created_at, expires_at, buyer_char_id
		FROM auction_listings
		WHERE id = ? LIMIT 1`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txAuctionMarkSold, `UPDATE auction_listings SET status = 'sold', buyer_char_id = ? WHERE id = ? AND status = 'active'`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txAuctionInsert, `
		INSERT INTO auction_listings (
			seller_char_id, seller_name, item_id, count, enchant_level, rare_type,
			options_json, container, price_zed, fee_paid, status, created_at, expires_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'active', ?, ?)`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txMailCountInbox, `SELECT COUNT(*) FROM mail_messages WHERE recipient_char_id = ?`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txMailInsert, `
		INSERT INTO mail_messages (
			sender_char_id, sender_name, recipient_char_id, subject, body,
			zed_amount, item_json, is_read, is_claimed, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, 0, 0, ?)`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txMailSelectForClaim, `
		SELECT recipient_char_id, zed_amount, item_json, is_claimed
		FROM mail_messages
		WHERE id = ? LIMIT 1`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txMailMarkClaimed, `UPDATE mail_messages SET is_claimed = 1, is_read = 1 WHERE id = ? AND recipient_char_id = ? AND is_claimed = 0`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txPlayerStoreSelectStatus, `SELECT owner_char_id, status FROM player_stores WHERE store_id = ? LIMIT 1`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txPlayerStoreItemByID, `
		SELECT id, store_id, slot, item_uid, item_id, container, count, enchant_level, rare_type, options_json, price_zed
		FROM player_store_items
		WHERE store_id = ? AND id = ?
		LIMIT 1`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txPlayerStoreItemByUID, `
		SELECT id, store_id, slot, item_uid, item_id, container, count, enchant_level, rare_type, options_json, price_zed
		FROM player_store_items
		WHERE store_id = ? AND item_uid = ?
		LIMIT 1`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txPlayerStoreDeleteItem, `DELETE FROM player_store_items WHERE store_id = ? AND id = ?`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txPlayerStoreDecItem, `UPDATE player_store_items SET count = count - ? WHERE store_id = ? AND id = ? AND count >= ?`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txPlayerStoreHasItems, `SELECT EXISTS(SELECT 1 FROM player_store_items WHERE store_id = ?)`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txPlayerStoreClose, `UPDATE player_stores SET status = 'closed', updated_at = CURRENT_TIMESTAMP WHERE store_id = ?`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txPvPSelectCharAndRank, `
		SELECT c.name, c.class_id, c.level,
		       COALESCE(p.points, 0), COALESCE(p.wins, 0), COALESCE(p.losses, 0),
		       COALESCE(p.draws, 0), COALESCE(p.rank_level, 1)
		FROM characters c
		LEFT JOIN pvp_rankings p ON p.char_id = c.char_id
		WHERE c.char_id = ? LIMIT 1`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txPvPUpsertRanking, `
		INSERT INTO pvp_rankings (char_id, points, wins, losses, draws, rank_level, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(char_id) DO UPDATE SET
			points = excluded.points,
			wins = excluded.wins,
			losses = excluded.losses,
			draws = excluded.draws,
			rank_level = excluded.rank_level,
			updated_at = excluded.updated_at`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txMonsterBookUpsert, `
		INSERT INTO character_monsterbook (char_id, mob_id, kills, unlocked_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(char_id, mob_id) DO UPDATE SET
			kills = character_monsterbook.kills + excluded.kills`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txMonsterBookCardInsert, `
		INSERT OR IGNORE INTO character_monsterbook_cards (char_id, mob_id, card_item_id, count, registered_at)
		VALUES (?, ?, ?, 1, ?)`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txMonsterBookCardIncr, `
		UPDATE character_monsterbook_cards
		SET count = count + 1, registered_at = ?
		WHERE char_id = ? AND card_item_id = ?`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txQuickslotUpsert, `
		INSERT INTO character_quickslots (char_id, slot, kind, target_id, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(char_id, slot) DO UPDATE SET
			kind = excluded.kind,
			target_id = excluded.target_id,
			updated_at = excluded.updated_at`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txQuickslotDelete, `
		DELETE FROM character_quickslots
		WHERE char_id = ? AND slot = ?`); err != nil {
		return err
	}
	if err := prep(s.db, &s.stmts.txMemoryStoneUpsert, `
		INSERT INTO character_memory_stones (char_id, slot, map_id, x, y, label, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(char_id, slot) DO UPDATE SET
			map_id = excluded.map_id,
			x = excluded.x,
			y = excluded.y,
			label = excluded.label,
			updated_at = excluded.updated_at`); err != nil {
		return err
	}
	return nil
}

func buildSQLiteDSN(sqlitePath string, inMemory bool) (string, error) {
	const pragmas = "_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)&_pragma=cache_size(-16000)&_pragma=temp_store(MEMORY)"
	if inMemory {
		return "file::memory:?" + pragmas, nil
	}
	absPath, err := filepath.Abs(sqlitePath)
	if err != nil {
		return "", fmt.Errorf("resolve sqlite path %s: %w", sqlitePath, err)
	}
	u := &url.URL{
		Scheme:   "file",
		Path:     filepath.ToSlash(absPath),
		RawQuery: "_pragma=journal_mode(WAL)&" + pragmas,
	}
	return u.String(), nil
}

// Close closes the underlying SQLite database handles and prepared statements cleanly.
func (s *Store) Close() error {
	if s == nil {
		return nil
	}
	s.stmts.close()
	var err error
	if s.readDB != nil && s.readDB != s.db {
		if rErr := s.readDB.Close(); rErr != nil && err == nil {
			err = rErr
		}
	}
	if s.db != nil {
		if wErr := s.db.Close(); wErr != nil && err == nil {
			err = wErr
		}
	}
	return err
}

func (s *Store) withWriteTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

// SeedDefaultAccounts ensures the canonical dev/test accounts wk3r (GM=true) and dummy (GM=false) exist.
func (s *Store) SeedDefaultAccounts() error {
	type seedDef struct {
		username string
		password string
		isGM     bool
	}
	seeds := []seedDef{
		{username: "wk3r", password: "wk3r", isGM: true},
		{username: "dummy", password: "dummy", isGM: false},
	}

	return s.withWriteTx(context.Background(), func(tx *sql.Tx) error {
		for _, sd := range seeds {
			var exists int
			err := tx.QueryRow(`SELECT 1 FROM accounts WHERE username = ? COLLATE NOCASE LIMIT 1`, sd.username).Scan(&exists)
			if err == nil {
				continue
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("check seed account %s: %w", sd.username, err)
			}
			salt, err := auth.GenerateSalt()
			if err != nil {
				return err
			}
			hash := auth.HashPassword(sd.password, salt)
			isGMInt := 0
			if sd.isGM {
				isGMInt = 1
			}
			if _, err := tx.Exec(
				`INSERT INTO accounts (username, password_hash, salt, is_gm) VALUES (?, ?, ?, ?)`,
				sd.username, hash, salt, isGMInt,
			); err != nil {
				return fmt.Errorf("insert seed account %s: %w", sd.username, err)
			}
		}
		return nil
	})
}

func (s *Store) migrateLegacyJSONIfPresent(ctx context.Context, jsonPath string) error {
	raw, err := os.ReadFile(jsonPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read legacy json %s: %w", jsonPath, err)
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil
	}

	var legacy legacyJSONState
	if err := json.Unmarshal(raw, &legacy); err != nil {
		return fmt.Errorf("parse legacy json %s: %w", jsonPath, err)
	}

	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var existingCount int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM accounts`).Scan(&existingCount); err != nil {
			return fmt.Errorf("count accounts during migration: %w", err)
		}
		if existingCount > 0 {
			// SQLite DB already populated; do not overwrite or re-import.
			return nil
		}

		// Sort accounts by ID for deterministic migration.
		accs := make([]*Account, 0, len(legacy.Accounts))
		for _, acc := range legacy.Accounts {
			if acc != nil && strings.TrimSpace(acc.Username) != "" && acc.PasswordHash != "" && acc.Salt != "" {
				accs = append(accs, acc)
			}
		}
		sort.Slice(accs, func(i, j int) bool { return accs[i].ID < accs[j].ID })

		for _, acc := range accs {
			isGMInt := 0
			if acc.IsGM {
				isGMInt = 1
			}
			if acc.ID > 0 {
				if _, err := tx.ExecContext(ctx,
					`INSERT OR IGNORE INTO accounts (id, username, password_hash, salt, is_gm) VALUES (?, ?, ?, ?, ?)`,
					acc.ID, acc.Username, acc.PasswordHash, acc.Salt, isGMInt,
				); err != nil {
					return fmt.Errorf("migrate account %s: %w", acc.Username, err)
				}
			} else {
				if _, err := tx.ExecContext(ctx,
					`INSERT OR IGNORE INTO accounts (username, password_hash, salt, is_gm) VALUES (?, ?, ?, ?)`,
					acc.Username, acc.PasswordHash, acc.Salt, isGMInt,
				); err != nil {
					return fmt.Errorf("migrate account %s: %w", acc.Username, err)
				}
			}
		}

		chars := make([]*Character, 0, len(legacy.Characters))
		for _, ch := range legacy.Characters {
			if ch != nil && ch.Name != "" {
				chars = append(chars, ch)
			}
		}
		sort.Slice(chars, func(i, j int) bool { return chars[i].CharID < chars[j].CharID })

		for _, ch := range chars {
			jobTier := ch.JobTier
			if jobTier == 0 {
				jobTier = 1
			}
			maxExp := ch.MaxExp
			if maxExp <= 0 {
				maxExp = 100
			}
			maxHP := ch.MaxHP
			if maxHP <= 0 {
				maxHP = 1
			}
			maxMP := ch.MaxMP
			if maxMP <= 0 {
				maxMP = 1
			}
			level := ch.Level
			if level < 1 {
				level = 1
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO characters (
					char_id, account_id, slot, name, class_id, class_name, gender,
					job_tier, job2_id, job3_id,
					level, exp, max_exp, hp, max_hp, mp, max_mp, zed,
					map_id, pos_x, pos_y,
					stat_str, stat_dex, stat_int, stat_vit, stat_luck, stat_wis,
					bonus_stats, skill_points,
					hair_id, face_id, shirt_id, bottom_id, tutorial_step
				) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				ch.CharID, ch.AccountID, ch.Slot, ch.Name, ch.ClassID, ch.ClassName, ch.Gender,
				jobTier, ch.Job2ID, ch.Job3ID,
				level, ch.Exp, maxExp, ch.HP, maxHP, ch.MP, maxMP, ch.Zed,
				ch.MapID, ch.X, ch.Y,
				ch.Stats.Str, ch.Stats.Dex, ch.Stats.Int, ch.Stats.Vit, ch.Stats.Luck, ch.Stats.Wis,
				ch.BonusStats, ch.SkillPoints,
				ch.Appearance.HairID, ch.Appearance.FaceID, ch.Appearance.ShirtID, ch.Appearance.BottomID, ch.TutorialStep,
			); err != nil {
				return fmt.Errorf("migrate character %s: %w", ch.Name, err)
			}

			items := ch.Items
			if len(items) == 0 {
				items = buildItemsFromLegacy(ch.Equipped, ch.Inventory, nil)
			}
			if err := s.syncCharacterItemsTx(ctx, tx, ch.CharID, items); err != nil {
				return fmt.Errorf("migrate items for %s: %w", ch.Name, err)
			}
			if err := s.syncCharacterQuestsTx(ctx, tx, ch.CharID, ch.Quests); err != nil {
				return fmt.Errorf("migrate quests for %s: %w", ch.Name, err)
			}
			if len(ch.Skills) > 0 {
				if err := s.syncCharacterSkillsTx(ctx, tx, ch.CharID, ch.Skills); err != nil {
					return fmt.Errorf("migrate skills for %s: %w", ch.Name, err)
				}
			}
		}

		return nil
	})
}

// Authenticate verifies username & password via Argon2i in constant time.
// Returns (account, code, ptbrMessage) with code 0=ok, 1=account_not_exist, 2=wrong_password.
func (s *Store) Authenticate(username, password string) (*Account, int, string) {
	trimmed := strings.TrimSpace(username)
	if trimmed == "" {
		return nil, protocol.AuthCodeAccountNotExist, "Conta não encontrada."
	}

	var (
		acc     Account
		isGMInt int
	)
	err := s.readDB.QueryRow(
		`SELECT id, username, password_hash, salt, is_gm FROM accounts WHERE username = ? COLLATE NOCASE LIMIT 1`,
		trimmed,
	).Scan(&acc.ID, &acc.Username, &acc.PasswordHash, &acc.Salt, &isGMInt)
	if err != nil {
		return nil, protocol.AuthCodeAccountNotExist, "Conta não encontrada."
	}
	acc.IsGM = isGMInt == 1

	// Argon2i runs outside any lock or DB transaction (docs/25 §7.2).
	if !auth.VerifyPassword(password, acc.Salt, acc.PasswordHash) {
		return nil, protocol.AuthCodeWrongPassword, "Senha incorreta."
	}
	return &acc, protocol.AuthCodeOK, ""
}

// ValidateCharacterName checks syntax rules (2..16 runes, letters/digits/_/-).
func ValidateCharacterName(name string) bool {
	if name != strings.TrimSpace(name) {
		return false
	}
	n := utf8.RuneCountInString(name)
	if n < 2 || n > 16 {
		return false
	}
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' {
			continue
		}
		return false
	}
	return true
}

// CheckName checks validity and global case-insensitive availability.
func (s *Store) CheckName(name string) (available bool, code int, msg string) {
	if !ValidateCharacterName(name) {
		return false, protocol.NameCodeInvalid, "Nome inválido. Use entre 2 e 16 letras, números, '_' ou '-'."
	}
	var exists int
	err := s.readDB.QueryRow(`SELECT 1 FROM characters WHERE name = ? COLLATE NOCASE LIMIT 1`, name).Scan(&exists)
	if err == nil {
		return false, protocol.NameCodeTaken, "Este nome já está em uso."
	}
	return true, protocol.NameCodeAvailable, "Nome disponível!"
}

// CheckNameAvailable is a compatibility alias for CheckName.
func (s *Store) CheckNameAvailable(name string) (available bool, code int, msg string) {
	return s.CheckName(name)
}

// ListCharacters returns all characters for accountID sorted by slot.
func (s *Store) ListCharacters(accountID int) []*Character {
	rows, err := s.readDB.Query(`SELECT char_id FROM characters WHERE account_id = ? ORDER BY slot ASC`, accountID)
	if err != nil {
		return nil
	}
	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	_ = rows.Close()

	list := make([]*Character, 0, len(ids))
	for _, id := range ids {
		if ch, ok := s.GetCharacter(id); ok {
			list = append(list, ch)
		}
	}
	return list
}

// GetCharacter loads a complete character snapshot by charID.
func (s *Store) GetCharacter(charID int) (*Character, bool) {
	row := s.stmts.getCharByID.QueryRow(charID)
	return s.loadCharacterFromRow(row)
}

// GetCharacterByName finds a character belonging to accountID by case-insensitive name.
func (s *Store) GetCharacterByName(accountID int, name string) (*Character, bool) {
	target := strings.TrimSpace(name)
	if target == "" {
		return nil, false
	}
	row := s.stmts.getCharByAcctName.QueryRow(accountID, target)
	return s.loadCharacterFromRow(row)
}

// GetCharacterByGlobalName finds any character across all accounts by case-insensitive name.
func (s *Store) GetCharacterByGlobalName(name string) (*Character, bool) {
	target := strings.TrimSpace(name)
	if target == "" {
		return nil, false
	}
	row := s.stmts.getCharByGlobalName.QueryRow(target)
	return s.loadCharacterFromRow(row)
}

// GetCharacterBySlotAndName finds a character belonging to accountID matching slot and/or name.
func (s *Store) GetCharacterBySlotAndName(accountID, slot int, name string) (*Character, bool) {
	target := strings.TrimSpace(name)
	var row *sql.Row
	switch {
	case target != "" && slot >= 0:
		row = s.readDB.QueryRow(selectCharacterBaseSQL+` WHERE account_id = ? AND slot = ? AND name = ? COLLATE NOCASE LIMIT 1`, accountID, slot, target)
	case target != "":
		row = s.stmts.getCharByAcctName.QueryRow(accountID, target)
	default:
		row = s.readDB.QueryRow(selectCharacterBaseSQL+` WHERE account_id = ? AND slot = ? LIMIT 1`, accountID, slot)
	}
	return s.loadCharacterFromRow(row)
}

const selectCharacterBaseSQL = `
SELECT
	char_id, account_id, slot, name, class_id, class_name, gender,
	job_tier, job2_id, job3_id,
	level, exp, max_exp, hp, max_hp, mp, max_mp, zed,
	map_id, pos_x, pos_y,
	stat_str, stat_dex, stat_int, stat_vit, stat_luck, stat_wis,
	bonus_stats, skill_points,
	hair_id, face_id, shirt_id, bottom_id, tutorial_step
FROM characters`

func (s *Store) loadCharacterFromRow(row *sql.Row) (*Character, bool) {
	ch := &Character{
		Quests: make(map[int]*StoredQuest),
		Skills: make(map[int]int),
	}
	err := row.Scan(
		&ch.CharID, &ch.AccountID, &ch.Slot, &ch.Name, &ch.ClassID, &ch.ClassName, &ch.Gender,
		&ch.JobTier, &ch.Job2ID, &ch.Job3ID,
		&ch.Level, &ch.Exp, &ch.MaxExp, &ch.HP, &ch.MaxHP, &ch.MP, &ch.MaxMP, &ch.Zed,
		&ch.MapID, &ch.X, &ch.Y,
		&ch.Stats.Str, &ch.Stats.Dex, &ch.Stats.Int, &ch.Stats.Vit, &ch.Stats.Luck, &ch.Stats.Wis,
		&ch.BonusStats, &ch.SkillPoints,
		&ch.Appearance.HairID, &ch.Appearance.FaceID, &ch.Appearance.ShirtID, &ch.Appearance.BottomID, &ch.TutorialStep,
	)
	if err != nil {
		return nil, false
	}

	// Load items (already sorted by container ASC, slot ASC).
	itemRows, err := s.stmts.getCharItems.Query(ch.CharID)
	if err == nil {
		for itemRows.Next() {
			var (
				it     ItemInstance
				optRaw []byte
			)
			if err := itemRows.Scan(&it.UID, &it.ItemID, &it.Container, &it.Slot, &it.Count, &it.EnchantLevel, &it.RareType, &optRaw); err == nil {
				if len(optRaw) > 2 {
					_ = json.Unmarshal(optRaw, &it.Options)
				}
				ch.Items = append(ch.Items, it)
			}
		}
		_ = itemRows.Close()
	}
	ch.Equipped, ch.Inventory = deriveLegacyFromSortedItems(ch.Items)

	// Load quests (including multi-objective progress JSON and timed quest expiration).
	questRows, err := s.stmts.getCharQuests.Query(ch.CharID)
	if err == nil {
		for questRows.Next() {
			sq := &StoredQuest{}
			var objRaw []byte
			if err := questRows.Scan(&sq.QuestID, &sq.Status, &sq.Progress, &objRaw, &sq.ExpiresAtMs); err == nil {
				if len(objRaw) > 2 {
					_ = json.Unmarshal(objRaw, &sq.Objectives)
				}
				ch.Quests[sq.QuestID] = sq
			}
		}
		_ = questRows.Close()
	}

	// Load skills.
	skillRows, err := s.stmts.getCharSkills.Query(ch.CharID)
	if err == nil {
		for skillRows.Next() {
			var sid, lvl int
			if err := skillRows.Scan(&sid, &lvl); err == nil {
				ch.Skills[sid] = lvl
			}
		}
		_ = skillRows.Close()
	}

	ch.recordSyncBaseline()
	return ch, true
}

// CreateCharacter atomically validates slot, global unique name, class & appearance,
// creates the character at Map 300 default spawn with starter items, and persists in an ACID transaction.
func (s *Store) CreateCharacter(acc *Account, req protocol.CharCreateReq, gd *data.GameData) (*Character, error) {
	if req.Slot < 0 || req.Slot >= MaxSlotsPerAccount {
		return nil, ErrInvalidSlot
	}
	if !ValidateCharacterName(req.Name) {
		return nil, ErrInvalidName
	}

	cls, app, equipped, inv, err := gd.ResolveStarterKit(
		req.ClassID, req.Gender,
		req.HairIndex, req.FaceIndex, req.ShirtIndex, req.BottomIndex,
		acc.IsGM,
	)
	if err != nil {
		return nil, err
	}

	spawnMapID := 300
	spawnX, spawnY := 151.0, 606.0
	if m, ok := gd.Maps[spawnMapID]; ok {
		spawnX = m.DefaultSpawn.X
		spawnY = m.DefaultSpawn.Y
	}

	var created *Character
	ctx := context.Background()
	err = s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var nameExists int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM characters WHERE name = ? COLLATE NOCASE LIMIT 1`, req.Name).Scan(&nameExists); err == nil {
			return ErrNameTaken
		} else if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("check character name: %w", err)
		}

		rows, err := tx.QueryContext(ctx, `SELECT slot FROM characters WHERE account_id = ?`, acc.ID)
		if err != nil {
			return fmt.Errorf("query account slots: %w", err)
		}
		accountCount := 0
		slotTaken := false
		for rows.Next() {
			var sl int
			if err := rows.Scan(&sl); err != nil {
				_ = rows.Close()
				return fmt.Errorf("scan slot: %w", err)
			}
			accountCount++
			if sl == req.Slot {
				slotTaken = true
			}
		}
		_ = rows.Close()
		if slotTaken {
			return ErrSlotOccupied
		}
		if accountCount >= MaxSlotsPerAccount {
			return ErrMaxSlotsReached
		}

		res, err := tx.ExecContext(ctx, `
			INSERT INTO characters (
				account_id, slot, name, class_id, class_name, gender,
				job_tier, job2_id, job3_id,
				level, exp, max_exp, hp, max_hp, mp, max_mp, zed,
				map_id, pos_x, pos_y,
				stat_str, stat_dex, stat_int, stat_vit, stat_luck, stat_wis,
				bonus_stats, skill_points,
				hair_id, face_id, shirt_id, bottom_id, tutorial_step
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			acc.ID, req.Slot, req.Name, cls.ID, cls.NamePTBR, req.Gender,
			1, 0, 0,
			1, 0, 100, cls.BaseHP, cls.BaseHP, cls.BaseMP, cls.BaseMP, 0,
			spawnMapID, spawnX, spawnY,
			cls.BaseStats.Str, cls.BaseStats.Dex, cls.BaseStats.Int, cls.BaseStats.Vit, cls.BaseStats.Luck, cls.BaseStats.Wis,
			0, 0,
			app.HairID, app.FaceID, app.ShirtID, app.BottomID, 1,
		)
		if err != nil {
			return classifyConstraintError(err)
		}
		charID64, err := res.LastInsertId()
		if err != nil {
			return fmt.Errorf("last insert char_id: %w", err)
		}
		charID := int(charID64)

		starterItems := buildItemsFromLegacy(equipped, inv, nil)
		for i := range starterItems {
			optJSON, err := marshalItemOptions(starterItems[i].Options)
			if err != nil {
				return err
			}
			itemRes, err := tx.ExecContext(ctx, `
				INSERT INTO character_items (char_id, item_id, container, slot, count, enchant_level, rare_type, options_json)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				charID, starterItems[i].ItemID, starterItems[i].Container, starterItems[i].Slot,
				starterItems[i].Count, starterItems[i].EnchantLevel, starterItems[i].RareType, optJSON,
			)
			if err != nil {
				return fmt.Errorf("insert starter item %d: %w", starterItems[i].ItemID, err)
			}
			if uid, err := itemRes.LastInsertId(); err == nil {
				starterItems[i].UID = uid
			}
		}

		eqOut, invOut := deriveLegacyFromItems(starterItems)
		ch := &Character{
			CharID:       charID,
			AccountID:    acc.ID,
			Slot:         req.Slot,
			Name:         req.Name,
			ClassID:      cls.ID,
			ClassName:    cls.NamePTBR,
			Gender:       req.Gender,
			JobTier:      1,
			Job2ID:       0,
			Job3ID:       0,
			Level:        1,
			Exp:          0,
			MaxExp:       100,
			HP:           cls.BaseHP,
			MaxHP:        cls.BaseHP,
			MP:           cls.BaseMP,
			MaxMP:        cls.BaseMP,
			Zed:          0,
			MapID:        spawnMapID,
			X:            spawnX,
			Y:            spawnY,
			Stats:        cls.BaseStats,
			BonusStats:   0,
			SkillPoints:  0,
			Equipped:     eqOut,
			Appearance:   app,
			Inventory:    invOut,
			Items:        starterItems,
			TutorialStep: 1,
			Quests:       make(map[int]*StoredQuest),
			Skills:       make(map[int]int),
		}
		ch.recordSyncBaseline()
		created = ch
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created.Clone(), nil
}

// DeleteCharacter removes a character owned by accountID and cascades child rows in an ACID transaction.
func (s *Store) DeleteCharacter(accountID, slot int, name string) error {
	target := strings.TrimSpace(name)
	ctx := context.Background()
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		var charID int
		var err error
		if target == "" {
			err = tx.QueryRowContext(ctx,
				`SELECT char_id FROM characters WHERE account_id = ? AND slot = ? LIMIT 1`,
				accountID, slot,
			).Scan(&charID)
		} else {
			err = tx.QueryRowContext(ctx,
				`SELECT char_id FROM characters WHERE account_id = ? AND slot = ? AND name = ? COLLATE NOCASE LIMIT 1`,
				accountID, slot, target,
			).Scan(&charID)
		}
		if errors.Is(err, sql.ErrNoRows) {
			return ErrCharNotFound
		}
		if err != nil {
			return fmt.Errorf("find character to delete: %w", err)
		}

		if err := cleanupGuildOnCharDeleteTx(ctx, tx, charID); err != nil {
			return err
		}

		res, err := tx.ExecContext(ctx, `DELETE FROM characters WHERE char_id = ?`, charID)
		if err != nil {
			return fmt.Errorf("delete character %d: %w", charID, err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrCharNotFound
		}
		return nil
	})
}

// SaveCharacter updates an existing character snapshot (stats, progression, items, quests, skills)
// inside a single ACID SQLite transaction using prepared statements and live DB row diffing.
func (s *Store) SaveCharacter(ch *Character) error {
	if ch == nil {
		return nil
	}
	jobTier := ch.JobTier
	if jobTier == 0 {
		jobTier = 1
	}
	effectiveItems := resolveEffectiveItemsReadOnly(ch)

	ctx := context.Background()
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.StmtContext(ctx, s.stmts.updateChar).ExecContext(ctx,
			ch.Slot, ch.Name, ch.ClassID, ch.ClassName, ch.Gender,
			jobTier, ch.Job2ID, ch.Job3ID,
			ch.Level, ch.Exp, ch.MaxExp,
			ch.HP, ch.MaxHP, ch.MP, ch.MaxMP,
			ch.Zed, ch.MapID, ch.X, ch.Y,
			ch.Stats.Str, ch.Stats.Dex, ch.Stats.Int, ch.Stats.Vit, ch.Stats.Luck, ch.Stats.Wis,
			ch.BonusStats, ch.SkillPoints,
			ch.Appearance.HairID, ch.Appearance.FaceID, ch.Appearance.ShirtID, ch.Appearance.BottomID,
			ch.TutorialStep,
			ch.CharID,
		)
		if err != nil {
			return classifyConstraintError(err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrCharNotFound
		}

		if err := s.syncCharacterItemsTx(ctx, tx, ch.CharID, effectiveItems); err != nil {
			return err
		}
		if ch.Quests != nil {
			if err := s.syncCharacterQuestsTx(ctx, tx, ch.CharID, ch.Quests); err != nil {
				return err
			}
		}
		if ch.Skills != nil {
			if err := s.syncCharacterSkillsTx(ctx, tx, ch.CharID, ch.Skills); err != nil {
				return err
			}
		}
		return nil
	})
}

// SaveCharacterProgress persists character state, progression, quests, skills, and items atomically.
func (s *Store) SaveCharacterProgress(ch *Character) error {
	return s.SaveCharacter(ch)
}

// UpsertItem inserts or updates a single item instance in character_items inside an ACID transaction.
func (s *Store) UpsertItem(charID int, item ItemInstance) (int64, error) {
	optJSON, err := marshalItemOptions(item.Options)
	if err != nil {
		return 0, err
	}
	var uid int64
	ctx := context.Background()
	err = s.withWriteTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO character_items (char_id, item_id, container, slot, count, enchant_level, rare_type, options_json)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(char_id, container, slot) DO UPDATE SET
				item_id = excluded.item_id,
				count = excluded.count,
				enchant_level = excluded.enchant_level,
				rare_type = excluded.rare_type,
				options_json = excluded.options_json`,
			charID, item.ItemID, item.Container, item.Slot,
			item.Count, item.EnchantLevel, item.RareType, optJSON,
		)
		if err != nil {
			return err
		}
		return tx.QueryRowContext(ctx,
			`SELECT uid FROM character_items WHERE char_id = ? AND container = ? AND slot = ?`,
			charID, item.Container, item.Slot,
		).Scan(&uid)
	})
	return uid, err
}

// DeleteItem removes a specific item instance owned by charID inside an ACID transaction.
func (s *Store) DeleteItem(charID int, uid int64) error {
	ctx := context.Background()
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM character_items WHERE char_id = ? AND uid = ?`, charID, uid)
		return err
	})
}

// SaveCharacterSkills atomically persists the full skill map for charID.
func (s *Store) SaveCharacterSkills(charID int, skills map[int]int) error {
	ctx := context.Background()
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		return s.syncCharacterSkillsTx(ctx, tx, charID, skills)
	})
}

// AddFriend creates a bidirectional friendship (relation_type=1) in a single ACID transaction.
func (s *Store) AddFriend(charID, friendCharID int) error {
	ctx := context.Background()
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		// Deterministic lock/insert ordering by char_id (docs/25 §7.2).
		a, b := charID, friendCharID
		if a > b {
			a, b = b, a
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO character_friends (char_id, friend_char_id, relation_type)
			VALUES (?, ?, ?)
			ON CONFLICT(char_id, friend_char_id) DO UPDATE SET relation_type = excluded.relation_type`,
			a, b, RelationFriend,
		); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO character_friends (char_id, friend_char_id, relation_type)
			VALUES (?, ?, ?)
			ON CONFLICT(char_id, friend_char_id) DO UPDATE SET relation_type = excluded.relation_type`,
			b, a, RelationFriend,
		); err != nil {
			return err
		}
		return nil
	})
}

// RemoveFriend removes a bidirectional friendship in a single ACID transaction.
func (s *Store) RemoveFriend(charID, friendCharID int) error {
	ctx := context.Background()
	return s.withWriteTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM character_friends WHERE (char_id = ? AND friend_char_id = ?) OR (char_id = ? AND friend_char_id = ?)`,
			charID, friendCharID, friendCharID, charID,
		); err != nil {
			return err
		}
		return nil
	})
}

// ListFriends returns all friend character IDs (relation_type=1) for charID sorted ascending.
func (s *Store) ListFriends(charID int) ([]int, error) {
	rows, err := s.readDB.Query(
		`SELECT friend_char_id FROM character_friends WHERE char_id = ? AND relation_type = ? ORDER BY friend_char_id ASC`,
		charID, RelationFriend,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	friends := make([]int, 0)
	for rows.Next() {
		var fid int
		if err := rows.Scan(&fid); err != nil {
			return nil, err
		}
		friends = append(friends, fid)
	}
	return friends, rows.Err()
}

type itemSlotKey struct {
	container int
	slot      int
}

type dbItemRow struct {
	itemID       int
	count        int
	enchantLevel int
	rareType     int
	optionsJSON  string
}

func (s *Store) syncCharacterItemsTx(ctx context.Context, tx *sql.Tx, charID int, items []ItemInstance) error {
	desired := make(map[itemSlotKey]int, len(items))
	for i := range items {
		key := itemSlotKey{container: items[i].Container, slot: items[i].Slot}
		desired[key] = i
	}

	rows, err := tx.StmtContext(ctx, s.stmts.txSelectItemsFull).QueryContext(ctx, charID)
	if err != nil {
		return fmt.Errorf("query existing items: %w", err)
	}
	existing := make(map[itemSlotKey]dbItemRow, len(items))
	var toDelete []itemSlotKey
	for rows.Next() {
		var (
			k   itemSlotKey
			row dbItemRow
		)
		if err := rows.Scan(&k.container, &k.slot, &row.itemID, &row.count, &row.enchantLevel, &row.rareType, &row.optionsJSON); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan existing item key: %w", err)
		}
		if _, keep := desired[k]; !keep {
			toDelete = append(toDelete, k)
		} else {
			existing[k] = row
		}
	}
	_ = rows.Close()

	if len(toDelete) > 0 {
		delStmt := tx.StmtContext(ctx, s.stmts.txDeleteItemSlot)
		for _, k := range toDelete {
			if _, err := delStmt.ExecContext(ctx, charID, k.container, k.slot); err != nil {
				return fmt.Errorf("delete stale item (%d,%d): %w", k.container, k.slot, err)
			}
		}
	}

	type pendingItemUpsert struct {
		it      ItemInstance
		optJSON string
	}
	var toUpsert []pendingItemUpsert
	for i := range items {
		it := items[i]
		key := itemSlotKey{container: it.Container, slot: it.Slot}
		// If duplicate (container,slot) exists in input slice, only last wins (matching map semantics).
		if desired[key] != i {
			continue
		}
		optJSON, err := marshalItemOptions(it.Options)
		if err != nil {
			return err
		}
		if ex, ok := existing[key]; ok &&
			ex.itemID == it.ItemID &&
			ex.count == it.Count &&
			ex.enchantLevel == it.EnchantLevel &&
			ex.rareType == it.RareType &&
			ex.optionsJSON == optJSON {
			continue
		}
		toUpsert = append(toUpsert, pendingItemUpsert{it: it, optJSON: optJSON})
	}

	if len(toUpsert) == 0 {
		return nil
	}

	slices.SortFunc(toUpsert, func(a, b pendingItemUpsert) int {
		if c := cmp.Compare(a.it.Container, b.it.Container); c != 0 {
			return c
		}
		return cmp.Compare(a.it.Slot, b.it.Slot)
	})

	upsertStmt := tx.StmtContext(ctx, s.stmts.txUpsertItem)
	for _, u := range toUpsert {
		it := u.it
		if _, err := upsertStmt.ExecContext(ctx,
			charID, it.ItemID, it.Container, it.Slot,
			it.Count, it.EnchantLevel, it.RareType, u.optJSON,
		); err != nil {
			return fmt.Errorf("upsert item %d (container=%d slot=%d): %w", it.ItemID, it.Container, it.Slot, err)
		}
	}
	return nil
}

type dbQuestRow struct {
	status      string
	progress    int
	objJSON     string
	expiresAtMs int64
}

func (s *Store) syncCharacterQuestsTx(ctx context.Context, tx *sql.Tx, charID int, quests map[int]*StoredQuest) error {
	rows, err := tx.StmtContext(ctx, s.stmts.txSelectQuestsFull).QueryContext(ctx, charID)
	if err != nil {
		return fmt.Errorf("query existing quests: %w", err)
	}
	existing := make(map[int]dbQuestRow, len(quests))
	var toDelete []int
	for rows.Next() {
		var (
			qid int
			row dbQuestRow
		)
		if err := rows.Scan(&qid, &row.status, &row.progress, &row.objJSON, &row.expiresAtMs); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan existing quest_id: %w", err)
		}
		if _, keep := quests[qid]; !keep {
			toDelete = append(toDelete, qid)
		} else {
			existing[qid] = row
		}
	}
	_ = rows.Close()

	if len(toDelete) > 0 {
		delStmt := tx.StmtContext(ctx, s.stmts.txDeleteQuest)
		for _, qid := range toDelete {
			if _, err := delStmt.ExecContext(ctx, charID, qid); err != nil {
				return fmt.Errorf("delete stale quest %d: %w", qid, err)
			}
		}
	}

	type pendingQuestUpsert struct {
		qid         int
		status      string
		progress    int
		objJSON     string
		expiresAtMs int64
	}
	var toUpsert []pendingQuestUpsert
	for qid, sq := range quests {
		if sq == nil {
			continue
		}
		status := sq.Status
		if status == "" {
			status = "active"
		}
		objJSON, err := marshalQuestObjectives(sq.Objectives)
		if err != nil {
			return fmt.Errorf("marshal quest %d objectives: %w", qid, err)
		}
		if ex, ok := existing[qid]; ok &&
			ex.status == status &&
			ex.progress == sq.Progress &&
			ex.objJSON == objJSON &&
			ex.expiresAtMs == sq.ExpiresAtMs {
			continue
		}
		toUpsert = append(toUpsert, pendingQuestUpsert{
			qid:         qid,
			status:      status,
			progress:    sq.Progress,
			objJSON:     objJSON,
			expiresAtMs: sq.ExpiresAtMs,
		})
	}

	if len(toUpsert) == 0 {
		return nil
	}

	slices.SortFunc(toUpsert, func(a, b pendingQuestUpsert) int {
		return cmp.Compare(a.qid, b.qid)
	})

	upsertStmt := tx.StmtContext(ctx, s.stmts.txUpsertQuest)
	for _, u := range toUpsert {
		if _, err := upsertStmt.ExecContext(ctx, charID, u.qid, u.status, u.progress, u.objJSON, u.expiresAtMs); err != nil {
			return fmt.Errorf("upsert quest %d: %w", u.qid, err)
		}
	}
	return nil
}

func (s *Store) syncCharacterSkillsTx(ctx context.Context, tx *sql.Tx, charID int, skills map[int]int) error {
	rows, err := tx.StmtContext(ctx, s.stmts.txSelectSkillsFull).QueryContext(ctx, charID)
	if err != nil {
		return fmt.Errorf("query existing skills: %w", err)
	}
	existing := make(map[int]int, len(skills))
	var toDelete []int
	for rows.Next() {
		var sid, lvl int
		if err := rows.Scan(&sid, &lvl); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan existing skill_id: %w", err)
		}
		if _, keep := skills[sid]; !keep {
			toDelete = append(toDelete, sid)
		} else {
			existing[sid] = lvl
		}
	}
	_ = rows.Close()

	if len(toDelete) > 0 {
		delStmt := tx.StmtContext(ctx, s.stmts.txDeleteSkill)
		for _, sid := range toDelete {
			if _, err := delStmt.ExecContext(ctx, charID, sid); err != nil {
				return fmt.Errorf("delete stale skill %d: %w", sid, err)
			}
		}
	}

	var toUpsert []int
	for sid, lvl := range skills {
		if exLvl, ok := existing[sid]; ok && exLvl == lvl {
			continue
		}
		toUpsert = append(toUpsert, sid)
	}
	if len(toUpsert) == 0 {
		return nil
	}

	slices.Sort(toUpsert)
	upsertStmt := tx.StmtContext(ctx, s.stmts.txUpsertSkill)
	for _, sid := range toUpsert {
		if _, err := upsertStmt.ExecContext(ctx, charID, sid, skills[sid]); err != nil {
			return fmt.Errorf("upsert skill %d: %w", sid, err)
		}
	}
	return nil
}

func classifyConstraintError(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	if strings.Contains(msg, "UNIQUE constraint failed: characters.name") {
		return ErrNameTaken
	}
	if strings.Contains(msg, "UNIQUE constraint failed: characters.account_id, characters.slot") {
		return ErrSlotOccupied
	}
	return err
}

func marshalQuestObjectives(objs map[string]int) (string, error) {
	if len(objs) == 0 {
		return "{}", nil
	}
	b, err := json.Marshal(objs)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func marshalItemOptions(opts []ItemOption) (string, error) {
	if len(opts) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(opts)
	if err != nil {
		return "", fmt.Errorf("marshal item options: %w", err)
	}
	return string(b), nil
}

func cloneItemInstances(in []ItemInstance) []ItemInstance {
	if in == nil {
		return nil
	}
	out := make([]ItemInstance, len(in))
	for i, it := range in {
		cp := it
		if len(it.Options) > 0 {
			cp.Options = append([]ItemOption(nil), it.Options...)
		}
		out[i] = cp
	}
	return out
}

func deriveLegacyFromSortedItems(items []ItemInstance) ([]int, []protocol.ItemStack) {
	equipped := make([]int, 0, 8)
	inv := make([]protocol.ItemStack, 0, len(items))
	for _, it := range items {
		switch it.Container {
		case ContainerEquipped:
			equipped = append(equipped, it.ItemID)
		case ContainerEquip, ContainerEtc:
			inv = append(inv, protocol.ItemStack{ItemID: it.ItemID, Amount: it.Count})
		}
	}
	return equipped, inv
}

func deriveLegacyFromItems(items []ItemInstance) ([]int, []protocol.ItemStack) {
	sorted := cloneItemInstances(items)
	slices.SortFunc(sorted, func(a, b ItemInstance) int {
		if c := cmp.Compare(a.Container, b.Container); c != 0 {
			return c
		}
		return cmp.Compare(a.Slot, b.Slot)
	})
	return deriveLegacyFromSortedItems(sorted)
}

func buildItemsFromLegacy(equipped []int, inventory []protocol.ItemStack, preserveCosmetics []ItemInstance) []ItemInstance {
	items := make([]ItemInstance, 0, len(equipped)+len(inventory)+len(preserveCosmetics))
	for _, it := range preserveCosmetics {
		if it.Container == ContainerCosmeticWardrobe {
			items = append(items, it)
		}
	}
	slot := 0
	for _, itemID := range equipped {
		if itemID <= 0 {
			continue
		}
		items = append(items, ItemInstance{
			ItemID:    itemID,
			Container: ContainerEquipped,
			Slot:      slot,
			Count:     1,
		})
		slot++
	}
	invSlot := 0
	for _, stack := range inventory {
		if stack.ItemID <= 0 || stack.Amount <= 0 {
			continue
		}
		items = append(items, ItemInstance{
			ItemID:    stack.ItemID,
			Container: ContainerEtc,
			Slot:      invSlot,
			Count:     stack.Amount,
		})
		invSlot++
	}
	return items
}

// resolveEffectiveItemsReadOnly resolves the effective item slice without unnecessary deep clones
// for read-only consumption inside SaveCharacter.
func resolveEffectiveItemsReadOnly(ch *Character) []ItemInstance {
	if !ch.hasSyncBaseline {
		if len(ch.Items) > 0 {
			return ch.Items
		}
		return buildItemsFromLegacy(ch.Equipped, ch.Inventory, nil)
	}

	itemsChanged := !itemInstancesEqual(ch.Items, ch.syncedItems)
	if itemsChanged {
		return ch.Items
	}
	equippedChanged := !intSlicesEqual(ch.Equipped, ch.syncedEquipped)
	invChanged := !itemStacksEqual(ch.Inventory, ch.syncedInventory)

	if !equippedChanged && !invChanged {
		return ch.Items
	}

	merged := make([]ItemInstance, 0, len(ch.Items)+len(ch.Equipped)+len(ch.Inventory))
	for _, it := range ch.Items {
		switch it.Container {
		case ContainerCosmeticWardrobe:
			merged = append(merged, it)
		case ContainerEquipped:
			if !equippedChanged {
				merged = append(merged, it)
			}
		case ContainerEquip, ContainerEtc:
			if !invChanged {
				merged = append(merged, it)
			}
		}
	}
	if equippedChanged {
		slot := 0
		for _, itemID := range ch.Equipped {
			if itemID <= 0 {
				continue
			}
			merged = append(merged, ItemInstance{
				ItemID:    itemID,
				Container: ContainerEquipped,
				Slot:      slot,
				Count:     1,
			})
			slot++
		}
	}
	if invChanged {
		slot := 0
		for _, st := range ch.Inventory {
			if st.ItemID <= 0 || st.Amount <= 0 {
				continue
			}
			merged = append(merged, ItemInstance{
				ItemID:    st.ItemID,
				Container: ContainerEtc,
				Slot:      slot,
				Count:     st.Amount,
			})
			slot++
		}
	}
	return merged
}

func intSlicesEqual(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func itemStacksEqual(a, b []protocol.ItemStack) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func itemInstancesEqual(a, b []ItemInstance) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].UID != b[i].UID ||
			a[i].ItemID != b[i].ItemID ||
			a[i].Container != b[i].Container ||
			a[i].Slot != b[i].Slot ||
			a[i].Count != b[i].Count ||
			a[i].EnchantLevel != b[i].EnchantLevel ||
			a[i].RareType != b[i].RareType ||
			len(a[i].Options) != len(b[i].Options) {
			return false
		}
		for j := range a[i].Options {
			if a[i].Options[j] != b[i].Options[j] {
				return false
			}
		}
	}
	return true
}
