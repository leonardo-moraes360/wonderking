package protocol

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"sync"
)

const ProtocolVersion = "1.2.2"

// Canonical message types matching wonder-world/shared/protocol/messages.json 1:1.
// v1.0.0 types (42) are strictly frozen and backward-compatible with the Godot 4 client.
const (
	// --- v1.0.0 Auth, Channel, Character, World, Movement, Combat, Quest, Chat, Tutorial (42) ---
	TypeAuthLogin           = "auth.login"
	TypeAuthLoginOK         = "auth.login_ok"
	TypeAuthError           = "auth.error"
	TypeChannelList         = "channel.list"
	TypeChannelSelect       = "channel.select"
	TypeChannelSelected     = "channel.selected"
	TypeCharList            = "char.list"
	TypeCharCheckName       = "char.check_name"
	TypeCharCheckNameResult = "char.check_name_result"
	TypeCharCreate          = "char.create"
	TypeCharCreated         = "char.created"
	TypeCharDelete          = "char.delete"
	TypeCharDeleted         = "char.deleted"
	TypeCharSelect          = "char.select"
	TypeCharSelected        = "char.selected"
	TypeWorldEnter          = "world.enter"
	TypeWorldSnapshot       = "world.snapshot"
	TypePlayerAppear        = "player.appear"
	TypePlayerLeave         = "player.leave"
	TypePlayerMove          = "player.move"
	TypePlayerJump          = "player.jump"
	TypePlayerDash          = "player.dash"
	TypePlayerAttack        = "player.attack"
	TypePlayerExp           = "player.exp"
	TypeMapChange           = "map.change"
	TypeMapChanged          = "map.changed"
	TypeNpcTalk             = "npc.talk"
	TypeNpcDialog           = "npc.dialog"
	TypeQuestAccept         = "quest.accept"
	TypeQuestComplete       = "quest.complete"
	TypeQuestState          = "quest.state"
	TypeMobDamage           = "mob.damage"
	TypeMobDamaged          = "mob.damaged"
	TypeMobDie              = "mob.die"
	TypeMobRespawn          = "mob.respawn"
	TypeChatSend            = "chat.send"
	TypeChatMessage         = "chat.message"
	TypeTutorialProgress    = "tutorial.progress"
	TypeTutorialState       = "tutorial.state"
	TypePing                = "ping"
	TypePong                = "pong"
	TypeNotice              = "notice"

	// --- v1.1.0 Stats, Skills, Rest & Revive (9) ---
	TypePlayerAllocStat   = "player.alloc_stat"
	TypePlayerAllocSkill  = "player.alloc_skill"
	TypePlayerSkill       = "player.skill"
	TypePlayerRest        = "player.rest"
	TypePlayerRevive      = "player.revive"
	TypePlayerStatsUpdate = "player.stats_update"
	TypePlayerBuffUpdate  = "player.buff_update"
	TypePlayerDeath       = "player.death"
	TypePlayerRevived     = "player.revived"

	// --- v1.1.0 Inventory, Drops, Shops & Warper (12) ---
	TypeDropSpawn        = "drop.spawn"
	TypeDropPickup       = "drop.pickup"
	TypeDropDisappear    = "drop.disappear"
	TypeInventoryEquip   = "inventory.equip"
	TypeInventoryUnequip = "inventory.unequip"
	TypeInventoryMove    = "inventory.move"
	TypeInventoryUse     = "inventory.use"
	TypeInventoryDrop    = "inventory.drop"
	TypeInventoryUpdate  = "inventory.update"
	TypeShopBuy          = "shop.buy"
	TypeShopSell         = "shop.sell"
	TypeWarperUse        = "warper.use"

	// --- v1.1.0 Quests, Job Change, Mission Maps & PT Missions (6) ---
	TypeQuestAbandon      = "quest.abandon"
	TypeJobChange         = "job.change"
	TypeJobChanged        = "job.changed"
	TypePTMissionAccept   = "pt_mission.accept"
	TypePTMissionComplete = "pt_mission.complete"
	TypePTMissionUpdate   = "pt_mission.update"

	// --- v1.1.0 P2P Economy, Warehouse, Enchant, Craft & Mining (17) ---
	TypeTradeRequest      = "trade.request"
	TypeTradeRespond      = "trade.respond"
	TypeTradeOffer        = "trade.offer"
	TypeTradeLock         = "trade.lock"
	TypeTradeConfirm      = "trade.confirm"
	TypeTradeCancel       = "trade.cancel"
	TypeTradeState        = "trade.state"
	TypeWarehouseList     = "warehouse.list"
	TypeWarehouseDeposit  = "warehouse.deposit"
	TypeWarehouseWithdraw = "warehouse.withdraw"
	TypeWarehouseState    = "warehouse.state"
	TypeItemEnchant       = "item.enchant"
	TypeItemEnchantResult = "item.enchant_result"
	TypeCraftMake         = "craft.make"
	TypeCraftResult       = "craft.result"
	TypeMiningGather      = "mining.gather"
	TypeMiningResult      = "mining.result"

	// --- v1.1.0 Social: Extended Chat, Party, Party Forum, Friends, Guild, Pets (34) ---
	TypeChatWhisper     = "chat.whisper"
	TypeChatParty       = "chat.party"
	TypeChatGuild       = "chat.guild"
	TypePartyInvite     = "party.invite"
	TypePartyRespond    = "party.respond"
	TypePartyLeave      = "party.leave"
	TypePartyKick       = "party.kick"
	TypePartyTransfer   = "party.transfer"
	TypePartyLootMode   = "party.loot_mode"
	TypePartyState      = "party.state"
	TypePartyForumPost  = "party.forum_post"
	TypePartyForumList  = "party.forum_list"
	TypePartyForumState = "party.forum_state"
	TypeFriendInvite    = "friend.invite"
	TypeFriendRespond   = "friend.respond"
	TypeFriendRemove    = "friend.remove"
	TypeFriendBlock     = "friend.block"
	TypeFriendList      = "friend.list"
	TypeFriendState     = "friend.state"
	TypeFriendStatus    = "friend.status"
	TypeGuildCreate     = "guild.create"
	TypeGuildInvite     = "guild.invite"
	TypeGuildRespond    = "guild.respond"
	TypeGuildLeave      = "guild.leave"
	TypeGuildExpel      = "guild.expel"
	TypeGuildPromote    = "guild.promote"
	TypeGuildTransfer   = "guild.transfer"
	TypeGuildDisband    = "guild.disband"
	TypeGuildState      = "guild.state"
	TypePetSummon       = "pet.summon"
	TypePetDismiss      = "pet.dismiss"
	TypePetFeed         = "pet.feed"
	TypePetLoot         = "pet.loot"
	TypePetState        = "pet.state"

	// --- v1.2.0 AuctionHouse (5) ---
	TypeAuctionList   = "auction.list"
	TypeAuctionCreate = "auction.create"
	TypeAuctionBuy    = "auction.buy"
	TypeAuctionCancel = "auction.cancel"
	TypeAuctionState  = "auction.state"

	// --- v1.2.0 Mail Offline + ACID Attachments (6) ---
	TypeMailList   = "mail.list"
	TypeMailSend   = "mail.send"
	TypeMailRead   = "mail.read"
	TypeMailClaim  = "mail.claim"
	TypeMailDelete = "mail.delete"
	TypeMailState  = "mail.state"

	// --- v1.2.0 PlayerStore Map 994 (6) ---
	TypePStoreOpen  = "pstore.open"
	TypePStoreClose = "pstore.close"
	TypePStoreList  = "pstore.list"
	TypePStoreView  = "pstore.view"
	TypePStoreBuy   = "pstore.buy"
	TypePStoreState = "pstore.state"

	// --- v1.2.0 PvP Rooms & GvG over WebSocket (11, ZERO UDP 11050) ---
	TypePvPCreate    = "pvp.create"
	TypePvPJoin      = "pvp.join"
	TypePvPLeave     = "pvp.leave"
	TypePvPReady     = "pvp.ready"
	TypePvPStart     = "pvp.start"
	TypePvPHit       = "pvp.hit"
	TypePvPState     = "pvp.state"
	TypePvPRank      = "pvp.rank"
	TypeGvGChallenge = "gvg.challenge"
	TypeGvGRespond   = "gvg.respond"
	TypeGvGState     = "gvg.state"

	// --- v1.2.0 Classic Extra Content (10) ---
	TypeMonsterBookList      = "monsterbook.list"
	TypeMonsterBookTransform = "monsterbook.transform"
	TypeMonsterBookState     = "monsterbook.state"
	TypeWonderPuzzleSubmit   = "wonderpuzzle.submit"
	TypeWonderPuzzleState    = "wonderpuzzle.state"
	TypeWonderGateEnter      = "wondergate.enter"
	TypeWonderGateState      = "wondergate.state"
	TypeMemoryStoneBind      = "memorystone.bind"
	TypeMemoryStoneUse       = "memorystone.use"
	TypeMemoryStoneState     = "memorystone.state"

	// --- v1.2.1 Wiring E2E: Quickslots & Mob Combat (4) ---
	TypePlayerSetQuickslot     = "player.set_quickslot"
	TypePlayerQuickslotsUpdate = "player.quickslots_update"
	TypeMobMove                = "mob.move"
	TypeMobAttack              = "mob.attack"

	// --- v1.2.2 Lobby, Game Options & Restart Parity (3) ---
	TypeChannelLeave  = "channel.leave"
	TypePlayerOptions = "player.options"
	TypePlayerRestart = "player.restart"
)

// Auth error codes (docs/20-headless-canais.md, messages.json).
const (
	AuthCodeOK              = 0
	AuthCodeAccountNotExist = 1
	AuthCodeWrongPassword   = 2
)

// Name check codes.
const (
	NameCodeAvailable = 0
	NameCodeTaken     = 1
	NameCodeInvalid   = 2
)

// Stat allocation indices (docs/23 §4.1, legacy opcode 67).
const (
	StatIndexStr  = 0
	StatIndexDex  = 1
	StatIndexInt  = 2
	StatIndexVit  = 3
	StatIndexLuck = 4
	StatIndexWis  = 5
)

// Inventory containers (docs/24 §3.1, docs/25 §7.1).
// Container 4 (Cash) is strictly banned by anti-P2W policy.
const (
	ContainerEquipped         = 0
	ContainerCosmeticWardrobe = 1 // 0 combat stats, cosmetic-only
	ContainerEquip            = 2
	ContainerEtc              = 3
	ContainerWarehouse        = 5
	ContainerGiftBox          = 6
)

// Party loot and Zed payment distribution modes (docs/25 §5.2).
const (
	LootModeFFA        = 0
	LootModeRoundRobin = 1
	LootModeRandom     = 2
	LootModeLeaderOnly = 3

	PaymentModeSplit  = 0
	PaymentModePicker = 1
)

// Friend relation types (docs/25 §7.1).
const (
	FriendRelationFriend  = 1
	FriendRelationBlocked = 2
)

// Guild hierarchy ranks (docs/25 §5.2).
const (
	GuildRankMember     = 1
	GuildRankSenior     = 2
	GuildRankElder      = 3
	GuildRankViceMaster = 4
	GuildRankMaster     = 5
)

// PlayerTrade FSM states (docs/24 §4.1).
const (
	TradeStatusRequested  = "requested"
	TradeStatusOpen       = "open"
	TradeStatusLockedOne  = "locked_one"
	TradeStatusLockedBoth = "locked_both"
	TradeStatusCompleted  = "completed"
	TradeStatusCancelled  = "cancelled"
)

// Enchant outcomes (docs/24 §3.3).
const (
	EnchantOutcomeSuccess = "success"
	EnchantOutcomeFail    = "fail"
	EnchantOutcomeBroken  = "broken"
)

// Canonical item & skill IDs referenced by v1.1.0 / v1.2.0 contracts.
const (
	ItemIDTownScroll      = 432
	ItemIDZed             = 435
	ItemIDPickaxe         = 436
	ItemIDGuildUnionStone = 1675
	ItemIDPetFood         = 3934
	ItemIDMemoryStone     = 4125 // Teleport Stone [M] (craft/Zed); 3702 global cash stone remains banned
	SkillIDRest           = 41
)

// AuctionHouse constants (docs/24 §4.2).
const (
	AuctionFeeRatePct           = 7
	AuctionDefaultDurationHours = 72

	AuctionStatusActive    = "active"
	AuctionStatusSold      = "sold"
	AuctionStatusCancelled = "cancelled"
	AuctionStatusExpired   = "expired"
)

// PlayerStore constants (docs/24 §4.3).
const (
	MapIDPlayerStore = 994

	PStoreStatusOpen   = "open"
	PStoreStatusClosed = "closed"
)

// PvP Rooms & GvG WebSocket constants (docs/25 §5.2 — ZERO UDP 11050).
const (
	PvPStatusWaiting    = "waiting"
	PvPStatusCountdown  = "countdown"
	PvPStatusInProgress = "in_progress"
	PvPStatusEnded      = "ended"
	PvPStatusClosed     = "closed"

	PvPModeDuel = "duel"
	PvPModeFFA  = "ffa"
	PvPModeTeam = "team"

	GvGStatusChallengable         = "challengable"
	GvGStatusConsideringChallenge = "considering_challenge"
	GvGStatusStandby              = "standby"
	GvGStatusInProgress           = "in_progress"
	GvGStatusEnded                = "ended"
	GvGStatusCancelled            = "cancelled"

	MapIDPvPLobby          = 399
	MapIDPvPWait           = 400
	MapIDPvPArena          = 989
	MapIDGvGArena          = 991
	MapIDWonderGateBonusI  = 903
	MapIDWonderGateBonusII = 904
	MapIDWonderPuzzle      = 998

	MemoryStoneMaxSlots = 10

	// Quickslot constants (v1.2.1: keys A/S/D/F -> slots 0..3).
	QuickslotMaxSlots  = 4
	QuickslotKindEmpty = ""
	QuickslotKindItem  = "item"
	QuickslotKindSkill = "skill"

	// Canonical 2010 jump flags (legacy opcode 29 Player_Jump, v1.2.2 additive parity).
	JumpFlagNormal     = 1
	JumpFlagDropDown   = 10001
	JumpFlagDoubleJump = 30001
)

// Envelope is the mandatory JSON WebSocket frame wrapper.
type Envelope struct {
	Type    string          `json:"type"`
	Seq     int             `json:"seq"`
	Payload json.RawMessage `json:"payload"`
}

var (
	emptyJSONObject = []byte("{}")
	envelopeBufPool = sync.Pool{
		New: func() any { return bytes.NewBuffer(make([]byte, 0, 512)) },
	}
)

func isSimpleJSONString(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c >= 0x7f || c == '"' || c == '\\' || c == '<' || c == '>' || c == '&' {
			return false
		}
	}
	return true
}

// MarshalEnvelope serializes a typed message into a JSON Envelope in a single pass.
// Payload is guaranteed to be a JSON object ({} when nil).
func MarshalEnvelope(msgType string, seq int, payload any) ([]byte, error) {
	if !isSimpleJSONString(msgType) {
		var raw json.RawMessage
		if payload == nil {
			raw = json.RawMessage(emptyJSONObject)
		} else {
			b, err := json.Marshal(payload)
			if err != nil {
				return nil, fmt.Errorf("marshal payload for %s: %w", msgType, err)
			}
			if len(b) == 4 && b[0] == 'n' && b[1] == 'u' && b[2] == 'l' && b[3] == 'l' {
				raw = json.RawMessage(emptyJSONObject)
			} else {
				raw = json.RawMessage(b)
			}
		}
		return json.Marshal(Envelope{
			Type:    msgType,
			Seq:     seq,
			Payload: raw,
		})
	}

	buf := envelopeBufPool.Get().(*bytes.Buffer)
	buf.Reset()
	defer func() {
		if buf.Cap() <= 1<<20 {
			envelopeBufPool.Put(buf)
		}
	}()

	buf.WriteString(`{"type":"`)
	buf.WriteString(msgType)
	buf.WriteString(`","seq":`)
	var numBuf [24]byte
	buf.Write(strconv.AppendInt(numBuf[:0], int64(seq), 10))
	buf.WriteString(`,"payload":`)

	if payload == nil {
		buf.Write(emptyJSONObject)
	} else {
		payloadStart := buf.Len()
		enc := json.NewEncoder(buf)
		if err := enc.Encode(payload); err != nil {
			return nil, fmt.Errorf("marshal payload for %s: %w", msgType, err)
		}
		// json.Encoder.Encode appends a trailing '\n'; strip it.
		b := buf.Bytes()
		if len(b) > payloadStart && b[len(b)-1] == '\n' {
			buf.Truncate(len(b) - 1)
			b = buf.Bytes()
		}
		if len(b)-payloadStart == 4 &&
			b[payloadStart] == 'n' && b[payloadStart+1] == 'u' &&
			b[payloadStart+2] == 'l' && b[payloadStart+3] == 'l' {
			buf.Truncate(payloadStart)
			buf.Write(emptyJSONObject)
		}
	}
	buf.WriteByte('}')

	out := make([]byte, buf.Len())
	copy(out, buf.Bytes())
	return out, nil
}

// --- Shared domain types ---

type ServerInfo struct {
	WorldID  int           `json:"world_id"`
	Name     string        `json:"name"`
	Status   string        `json:"status"`
	Channels []ChannelInfo `json:"channels"`
}

type ChannelInfo struct {
	ChannelID int    `json:"channel_id"`
	Label     string `json:"label"`
	Load      int    `json:"load"`
	MaxLoad   int    `json:"max_load"`
	Status    string `json:"status"`
}

type Stats struct {
	Str  int `json:"str"`
	Dex  int `json:"dex"`
	Int  int `json:"int"`
	Vit  int `json:"vit"`
	Luck int `json:"luck"`
	Wis  int `json:"wis"`
}

type DerivedStatsState struct {
	EffectiveStats Stats   `json:"effective_stats"`
	Melee          int     `json:"melee"`
	MinMelee       int     `json:"min_melee"`
	MaxMelee       int     `json:"max_melee"`
	Ranged         int     `json:"ranged"`
	MinRanged      int     `json:"min_ranged"`
	MaxRanged      int     `json:"max_ranged"`
	Hit            int     `json:"hit"`
	MagicPower     int     `json:"magic_power"`
	Evasion        int     `json:"evasion"`
	Crit           int     `json:"crit"`
	PhysDef        int     `json:"phys_def"`
	ElemDmg        int     `json:"elem_dmg"`
	ElemDef        int     `json:"elem_def"`
	Speed          float64 `json:"speed"`
	Jump           float64 `json:"jump"`
	HPRegen        int     `json:"hp_regen"`
	MPRegen        int     `json:"mp_regen"`
}

type SkillEntry struct {
	SkillID             int   `json:"skill_id"`
	Level               int   `json:"level"`
	CooldownRemainingMs int64 `json:"cooldown_remaining_ms,omitempty"`
}

type BuffState struct {
	SkillID     int   `json:"skill_id"`
	Level       int   `json:"level"`
	RemainingMs int64 `json:"remaining_ms"`
	DurationMs  int64 `json:"duration_ms,omitempty"`
}

type Appearance struct {
	HairID   int `json:"hair_id"`
	FaceID   int `json:"face_id"`
	ShirtID  int `json:"shirt_id"`
	BottomID int `json:"bottom_id"`
}

type ItemStack struct {
	ItemID int `json:"item_id"`
	Amount int `json:"amount"`
}

type ItemOption struct {
	Type  int `json:"type"`
	Value int `json:"value"`
}

type ItemInstanceState struct {
	UID          int64        `json:"uid"`
	ItemID       int          `json:"item_id"`
	Container    int          `json:"container"`
	Slot         int          `json:"slot"`
	Count        int          `json:"count"`
	EnchantLevel int          `json:"enchant_level"`
	RareType     int          `json:"rare_type"`
	Options      []ItemOption `json:"options,omitempty"`
}

type PetStateInfo struct {
	UID        int64  `json:"uid"`
	PetItemID  int    `json:"pet_item_id"`
	PetID      int    `json:"pet_id"`
	Name       string `json:"name"`
	Level      int    `json:"level"`
	Exp        int    `json:"exp"`
	Satiety    int    `json:"satiety"`
	MaxSatiety int    `json:"max_satiety"`
	IsActive   bool   `json:"is_active"`
}

type CharacterSummary struct {
	CharID     int        `json:"char_id"`
	Slot       int        `json:"slot"`
	Name       string     `json:"name"`
	ClassID    int        `json:"class_id"`
	ClassName  string     `json:"class_name"`
	Gender     int        `json:"gender"`
	Level      int        `json:"level"`
	Exp        int        `json:"exp"`
	MaxExp     int        `json:"max_exp"`
	HP         int        `json:"hp"`
	MaxHP      int        `json:"max_hp"`
	MP         int        `json:"mp"`
	MaxMP      int        `json:"max_mp"`
	Zed        int        `json:"zed"`
	MapID      int        `json:"map_id"`
	X          float64    `json:"x"`
	Y          float64    `json:"y"`
	Stats      Stats      `json:"stats"`
	Equipped   []int      `json:"equipped"`
	Appearance Appearance `json:"appearance"`
}

type PlayerState struct {
	InGameID         int                 `json:"in_game_id"`
	CharID           int                 `json:"char_id"`
	Name             string              `json:"name"`
	ClassID          int                 `json:"class_id"`
	ClassName        string              `json:"class_name"`
	Gender           int                 `json:"gender"`
	Level            int                 `json:"level"`
	Exp              int                 `json:"exp"`
	MaxExp           int                 `json:"max_exp"`
	HP               int                 `json:"hp"`
	MaxHP            int                 `json:"max_hp"`
	MP               int                 `json:"mp"`
	MaxMP            int                 `json:"max_mp"`
	Zed              int                 `json:"zed"`
	X                float64             `json:"x"`
	Y                float64             `json:"y"`
	VX               float64             `json:"vx"`
	VY               float64             `json:"vy"`
	Facing           int                 `json:"facing"`
	Stats            Stats               `json:"stats"`
	Equipped         []int               `json:"equipped"`
	Appearance       Appearance          `json:"appearance"`
	Inventory        []ItemStack         `json:"inventory"`
	BonusStats       int                 `json:"bonus_stats,omitempty"`
	SkillPoints      int                 `json:"skill_points,omitempty"`
	JobTier          int                 `json:"job_tier,omitempty"`
	JobID            int                 `json:"job_id,omitempty"`
	Skills           []SkillEntry        `json:"skills,omitempty"`
	Buffs            []BuffState         `json:"buffs,omitempty"`
	Items            []ItemInstanceState `json:"items,omitempty"`
	ActivePet        *PetStateInfo       `json:"active_pet,omitempty"`
	TransformedMobID int                 `json:"transformed_mob_id,omitempty"`
	Quickslots       []QuickslotEntry    `json:"quickslots,omitempty"`
}

type RemotePlayerState struct {
	InGameID         int           `json:"in_game_id"`
	CharID           int           `json:"char_id"`
	Name             string        `json:"name"`
	ClassID          int           `json:"class_id"`
	Gender           int           `json:"gender"`
	Level            int           `json:"level"`
	X                float64       `json:"x"`
	Y                float64       `json:"y"`
	VX               float64       `json:"vx"`
	VY               float64       `json:"vy"`
	Facing           int           `json:"facing"`
	Equipped         []int         `json:"equipped"`
	GuildID          int           `json:"guild_id"`
	PvPLevel         int           `json:"pvp_level"`
	GuildName        string        `json:"guild_name,omitempty"`
	Buffs            []BuffState   `json:"buffs,omitempty"`
	ActivePet        *PetStateInfo `json:"active_pet,omitempty"`
	TransformedMobID int           `json:"transformed_mob_id,omitempty"`
}

type NpcInstanceState struct {
	ObjectID        int     `json:"object_id"`
	NpcID           int     `json:"npc_id"`
	MobID           int     `json:"mob_id"`
	Name            string  `json:"name"`
	Role            string  `json:"role"`
	IsHostile       bool    `json:"is_hostile"`
	Alive           bool    `json:"alive"`
	Level           int     `json:"level,omitempty"`
	HideLevel       bool    `json:"hide_level,omitempty"`
	IsMissionTarget bool    `json:"is_mission_target,omitempty"`
	X               float64 `json:"x"`
	Y               float64 `json:"y"`
	HP              int     `json:"hp"`
	MaxHP           int     `json:"max_hp"`
	FootholdLeft    float64 `json:"foothold_left"`
	FootholdRight   float64 `json:"foothold_right"`
	Sprite          string  `json:"sprite,omitempty"`
	Portrait        string  `json:"portrait,omitempty"`
}

type DropState struct {
	ObjectID              int     `json:"object_id"`
	ItemID                int     `json:"item_id"`
	Amount                int     `json:"amount"`
	X                     float64 `json:"x"`
	Y                     float64 `json:"y"`
	OwnerInGameID         int     `json:"owner_in_game_id,omitempty"`
	OwnerProtectedUntilMs int64   `json:"owner_protected_until_ms,omitempty"`
}

type QuestObjectiveProgress struct {
	Kind       string `json:"kind"` // "mob" | "item" | "deliver" | "talk"
	TargetID   int    `json:"target_id"`
	TargetName string `json:"target_name,omitempty"`
	Current    int    `json:"current"`
	Required   int    `json:"required"`
}

type QuestProgress struct {
	QuestID      int                      `json:"quest_id"`
	Name         string                   `json:"name"`
	Status       string                   `json:"status"`
	Progress     int                      `json:"progress"`
	Required     int                      `json:"required"`
	Objectives   []QuestObjectiveProgress `json:"objectives,omitempty"`
	IsDelivery   bool                     `json:"is_delivery,omitempty"`
	IsMission    bool                     `json:"is_mission,omitempty"`
	MissionMapID int                      `json:"mission_map_id,omitempty"`
	TimeLimitSec int                      `json:"time_limit_sec,omitempty"`
	ExpiresAtMs  int64                    `json:"expires_at_ms,omitempty"`
	RemainingSec int                      `json:"remaining_sec,omitempty"`
}

type RewardsGranted struct {
	Zed   int         `json:"zed"`
	Exp   int         `json:"exp"`
	Items []ItemStack `json:"items"`
}

type QuestRewardItem struct {
	ItemID int    `json:"item_id"`
	Name   string `json:"name,omitempty"`
	Amount int    `json:"amount"`
}

type NpcQuestOffer struct {
	QuestID       int                      `json:"quest_id"`
	Name          string                   `json:"name"`
	Status        string                   `json:"status"`
	CanAccept     bool                     `json:"can_accept"`
	CanComplete   bool                     `json:"can_complete"`
	Summary       string                   `json:"summary"`
	Dialog        []string                 `json:"dialog"`
	Progress      int                      `json:"progress"`
	Required      int                      `json:"required"`
	Objectives    []QuestObjectiveProgress `json:"objectives,omitempty"`
	RewardZed     int                      `json:"reward_zed,omitempty"`
	RewardExp     int                      `json:"reward_exp,omitempty"`
	FixedRewards  []QuestRewardItem        `json:"fixed_rewards,omitempty"`
	ChoiceRewards []QuestRewardItem        `json:"choice_rewards,omitempty"`
	IsDelivery    bool                     `json:"is_delivery,omitempty"`
	IsMission     bool                     `json:"is_mission,omitempty"`
	MissionMapID  int                      `json:"mission_map_id,omitempty"`
	TimeLimitSec  int                      `json:"time_limit_sec,omitempty"`
	ExpiresAtMs   int64                    `json:"expires_at_ms,omitempty"`
	RemainingSec  int                      `json:"remaining_sec,omitempty"`
}

// --- Auth & Channel payloads (v1.0.0) ---

type AuthLoginReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type AuthLoginOK struct {
	Code      int          `json:"code"`
	AccountID int          `json:"account_id"`
	Username  string       `json:"username"`
	IsGM      bool         `json:"is_gm"`
	Servers   []ServerInfo `json:"servers"`
}

type AuthError struct {
	Code    int    `json:"code"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

type ChannelListResp struct {
	Servers []ServerInfo `json:"servers"`
}

type ChannelSelectReq struct {
	WorldID   int `json:"world_id"`
	ChannelID int `json:"channel_id"`
}

// ChannelLeaveReq leaves the currently selected channel while keeping the WS session authenticated in StateLobby (v1.2.2).
type ChannelLeaveReq struct{}

// PlayerOptions represents classic Game_Options (op 74): 6-step BGM/SFX volume (0..5) and 7 social-refusal flags (v1.2.2).
type PlayerOptions struct {
	OK               *bool  `json:"ok,omitempty"`
	BgmLevel         int    `json:"bgm_level"`
	SfxLevel         int    `json:"sfx_level"`
	RefuseWhisper    bool   `json:"refuse_whisper"`
	RefuseParty      bool   `json:"refuse_party"`
	RefuseFriend     bool   `json:"refuse_friend"`
	RefuseTrade      bool   `json:"refuse_trade"`
	RefuseQuestAlert bool   `json:"refuse_quest_alert"`
	RefuseMail       bool   `json:"refuse_mail"`
	RefusePvP        bool   `json:"refuse_pvp"`
	Error            string `json:"error,omitempty"`
}

// PlayerRestartReq transitions an authenticated in-game session cleanly back to StateLobby
// ("char_select" keeps channel and replies char.list; "channel" leaves channel and replies channel.list) (op 73, v1.2.2).
type PlayerRestartReq struct {
	Target string `json:"target,omitempty"` // "char_select" | "channel"
}

type ChannelSelectedResp struct {
	WorldID      int                `json:"world_id"`
	WorldName    string             `json:"world_name"`
	ChannelID    int                `json:"channel_id"`
	ChannelLabel string             `json:"channel_label"`
	MaxSlots     int                `json:"max_slots"`
	Characters   []CharacterSummary `json:"characters"`
}

// --- Character payloads (v1.0.0) ---

type CharListResp struct {
	MaxSlots   int                `json:"max_slots"`
	Characters []CharacterSummary `json:"characters"`
}

type CharCheckNameReq struct {
	Name string `json:"name"`
}

type CharCheckNameResult struct {
	Name      string `json:"name"`
	Available bool   `json:"available"`
	Code      int    `json:"code"`
	Message   string `json:"message"`
}

type CharCreateReq struct {
	Slot        int    `json:"slot"`
	Name        string `json:"name"`
	ClassID     int    `json:"class_id"`
	Gender      int    `json:"gender"`
	HairIndex   int    `json:"hair_index"`
	FaceIndex   int    `json:"face_index"`
	ShirtIndex  int    `json:"shirt_index"`
	BottomIndex int    `json:"bottom_index"`
}

type CharCreatedResp struct {
	OK        bool              `json:"ok"`
	Character *CharacterSummary `json:"character"`
	Error     string            `json:"error,omitempty"`
}

type CharDeleteReq struct {
	Slot int    `json:"slot"`
	Name string `json:"name"`
}

type CharDeletedResp struct {
	OK    bool   `json:"ok"`
	Slot  int    `json:"slot"`
	Name  string `json:"name"`
	Error string `json:"error,omitempty"`
}

type CharSelectReq struct {
	Slot int    `json:"slot"`
	Name string `json:"name"`
}

type CharSelectedResp struct {
	OK     bool   `json:"ok"`
	CharID int    `json:"char_id"`
	Name   string `json:"name"`
	MapID  int    `json:"map_id"`
	Error  string `json:"error,omitempty"`
}

// --- World & Presence payloads (v1.0.0) ---

type WorldEnterReq struct {
	CharName string `json:"char_name"`
}

type WorldSnapshot struct {
	MapID        int                 `json:"map_id"`
	MapName      string              `json:"map_name"`
	Self         PlayerState         `json:"self"`
	Players      []RemotePlayerState `json:"players"`
	NPCs         []NpcInstanceState  `json:"npcs"`
	Drops        []DropState         `json:"drops"`
	TutorialStep int                 `json:"tutorial_step"`
	Quests       []QuestProgress     `json:"quests"`
	Notice       string              `json:"notice"`
}

type PlayerAppear = RemotePlayerState

type PlayerLeave struct {
	InGameID int `json:"in_game_id"`
}

// --- Movement, Actions, Map Change (v1.0.0) ---

type PlayerMove struct {
	InGameID int     `json:"in_game_id"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	VX       float64 `json:"vx"`
	VY       float64 `json:"vy"`
	Facing   int     `json:"facing"`
	State    string  `json:"state"`
	IsSit    bool    `json:"is_sit"`
}

type PlayerJump struct {
	InGameID   int     `json:"in_game_id"`
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	Facing     int     `json:"facing"`
	DoubleJump bool    `json:"double_jump"`
	DropDown   bool    `json:"drop_down,omitempty"`
	JumpFlag   int     `json:"jump_flag,omitempty"`
}

type PlayerDash struct {
	InGameID  int     `json:"in_game_id"`
	Direction int     `json:"direction"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	Flag      int     `json:"flag"`
}

type PlayerAttack struct {
	InGameID   int     `json:"in_game_id"`
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	Facing     int     `json:"facing"`
	AttackType string  `json:"attack_type"`
}

type MapChangeReq struct {
	TargetMapID int `json:"target_map_id"`
}

type MapChangedResp struct {
	OK           bool                `json:"ok"`
	FromMapID    int                 `json:"from_map_id"`
	MapID        int                 `json:"map_id"`
	MapName      string              `json:"map_name"`
	X            float64             `json:"x"`
	Y            float64             `json:"y"`
	Players      []RemotePlayerState `json:"players"`
	NPCs         []NpcInstanceState  `json:"npcs"`
	Drops        []DropState         `json:"drops"`
	TutorialStep int                 `json:"tutorial_step"`
	MapMeta      *MapChangedMeta     `json:"map_meta,omitempty"`
	Reason       string              `json:"reason,omitempty"`
	VFX          string              `json:"vfx,omitempty"`
	Error        string              `json:"error,omitempty"`
}

// --- NPCs, Quests, Combat (v1.0.0) ---

type NpcTalkReq struct {
	NpcID    int `json:"npc_id"`
	ObjectID int `json:"object_id"`
}

type NpcDialogResp struct {
	NpcID        int                 `json:"npc_id"`
	ObjectID     int                 `json:"object_id"`
	NpcName      string              `json:"npc_name"`
	Portrait     string              `json:"portrait"`
	Greeting     string              `json:"greeting"`
	Lines        []string            `json:"lines"`
	Quests       []NpcQuestOffer     `json:"quests"`
	WarperRoutes []WarperRouteOption `json:"warper_routes,omitempty"`
}

type QuestAcceptReq struct {
	QuestID int `json:"quest_id"`
	NpcID   int `json:"npc_id"`
}

type QuestCompleteReq struct {
	QuestID     int  `json:"quest_id"`
	NpcID       int  `json:"npc_id"`
	ChoiceIndex int  `json:"choice_index,omitempty"`
	RewardIndex *int `json:"reward_index,omitempty"`
}

// ResolvedChoiceIndex returns *RewardIndex when explicitly supplied by the client (v1.2.2 Pass_Quest parity),
// falling back to legacy ChoiceIndex (v1.1.0).
func (r QuestCompleteReq) ResolvedChoiceIndex() int {
	if r.RewardIndex != nil {
		return *r.RewardIndex
	}
	return r.ChoiceIndex
}

type QuestStateResp struct {
	QuestID        int                      `json:"quest_id"`
	Name           string                   `json:"name"`
	Status         string                   `json:"status"`
	Progress       int                      `json:"progress"`
	Required       int                      `json:"required"`
	RewardsGranted RewardsGranted           `json:"rewards_granted"`
	Objectives     []QuestObjectiveProgress `json:"objectives,omitempty"`
	IsDelivery     bool                     `json:"is_delivery,omitempty"`
	IsMission      bool                     `json:"is_mission,omitempty"`
	MissionMapID   int                      `json:"mission_map_id,omitempty"`
	TimeLimitSec   int                      `json:"time_limit_sec,omitempty"`
	ExpiresAtMs    int64                    `json:"expires_at_ms,omitempty"`
	RemainingSec   int                      `json:"remaining_sec,omitempty"`
	Expired        bool                     `json:"expired,omitempty"`
	Error          string                   `json:"error,omitempty"`
}

type MobDamageReq struct {
	ObjectID int `json:"object_id"`
	SkillID  int `json:"skill_id"`
}

type MobDamaged struct {
	ObjectID         int  `json:"object_id"`
	MobID            int  `json:"mob_id"`
	AttackerInGameID int  `json:"attacker_in_game_id"`
	Damage           int  `json:"damage"`
	HP               int  `json:"hp"`
	MaxHP            int  `json:"max_hp"`
	IsCrit           bool `json:"is_crit"`
}

type MobDie struct {
	ObjectID       int `json:"object_id"`
	MobID          int `json:"mob_id"`
	KillerInGameID int `json:"killer_in_game_id"`
}

type MobRespawn struct {
	ObjectID int     `json:"object_id"`
	MobID    int     `json:"mob_id"`
	Name     string  `json:"name"`
	Role     string  `json:"role"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	HP       int     `json:"hp"`
	MaxHP    int     `json:"max_hp"`
}

type PlayerExp struct {
	Gained    int  `json:"gained"`
	Exp       int  `json:"exp"`
	MaxExp    int  `json:"max_exp"`
	Level     int  `json:"level"`
	LeveledUp bool `json:"leveled_up"`
	Zed       int  `json:"zed"`
}

// --- Chat, Tutorial, Keep-Alive, Notice (v1.0.0) ---

type ChatSendReq struct {
	Text string `json:"text"`
}

type ChatMessage struct {
	SenderInGameID int    `json:"sender_in_game_id"`
	SenderName     string `json:"sender_name"`
	Text           string `json:"text"`
}

type TutorialProgressReq struct {
	Step int `json:"step"`
}

type TutorialState struct {
	CurrentStep int    `json:"current_step"`
	Completed   bool   `json:"completed"`
	TextPTBR    string `json:"text_ptbr"`
}

type PingPong struct {
	TimestampMs int64 `json:"timestamp_ms"`
}

type Notice struct {
	Level   string   `json:"level"`
	Lines   []string `json:"lines"`
	Message string   `json:"message"`
}

// ============================================================================
// v1.1.0 Payloads (100% additive, zero P2W / zero Cash / zero Job4)
// ============================================================================

// --- v1.1.0 Stats, Skills, Rest & Revive ---

type PlayerAllocStatReq struct {
	StatIndex int `json:"stat_index"`       // 0=STR, 1=DEX, 2=INT, 3=VIT, 4=LUK, 5=WIS
	Amount    int `json:"amount,omitempty"` // default 1 when <= 0
}

type PlayerAllocSkillReq struct {
	SkillID int `json:"skill_id"`
}

type PlayerSkill struct {
	InGameID       int     `json:"in_game_id"`
	SkillID        int     `json:"skill_id"`
	SkillLevel     int     `json:"skill_level"`
	Facing         int     `json:"facing"` // -1 | 1 (fixes legacy offset-6 job mislabeling)
	X              float64 `json:"x"`
	Y              float64 `json:"y"`
	TargetObjectID int     `json:"target_object_id,omitempty"`
	TargetInGameID int     `json:"target_in_game_id,omitempty"`
	HP             int     `json:"hp,omitempty"`
	MaxHP          int     `json:"max_hp,omitempty"`
	MP             int     `json:"mp,omitempty"`
	MaxMP          int     `json:"max_mp,omitempty"`
	Error          string  `json:"error,omitempty"`
}

type PlayerRestReq struct {
	Resting bool `json:"resting"` // true=enter Rest (SID 41, 5s/8s regen), false=stand/cancel
}

// PlayerReviveReq intentionally accepts NO client map_id; server resolves RespawnMapID authoritatively.
type PlayerReviveReq struct{}

type PlayerStatsUpdateResp struct {
	OK          bool              `json:"ok"`
	InGameID    int               `json:"in_game_id"`
	Level       int               `json:"level"`
	JobTier     int               `json:"job_tier"`
	JobID       int               `json:"job_id"`
	HP          int               `json:"hp"`
	MaxHP       int               `json:"max_hp"`
	MP          int               `json:"mp"`
	MaxMP       int               `json:"max_mp"`
	Stats       Stats             `json:"stats"`
	BonusStats  int               `json:"bonus_stats"`
	SkillPoints int               `json:"skill_points"`
	Derived     DerivedStatsState `json:"derived"`
	Skills      []SkillEntry      `json:"skills,omitempty"`
	Buffs       []BuffState       `json:"buffs,omitempty"`
	IsResting   bool              `json:"is_resting"`
	Error       string            `json:"error,omitempty"`
}

type PlayerBuffUpdate struct {
	InGameID int         `json:"in_game_id"`
	Action   string      `json:"action"` // "applied" | "refreshed" | "expired" | "cancelled"
	Buff     *BuffState  `json:"buff,omitempty"`
	Buffs    []BuffState `json:"buffs"`
}

type PlayerDeath struct {
	InGameID       int `json:"in_game_id"`
	KillerObjectID int `json:"killer_object_id,omitempty"`
	KillerInGameID int `json:"killer_in_game_id,omitempty"`
	RespawnMapID   int `json:"respawn_map_id"`
}

type PlayerRevived struct {
	OK       bool    `json:"ok"`
	InGameID int     `json:"in_game_id"`
	MapID    int     `json:"map_id"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	HP       int     `json:"hp"`
	MaxHP    int     `json:"max_hp"`
	MP       int     `json:"mp"`
	MaxMP    int     `json:"max_mp"`
	Error    string  `json:"error,omitempty"`
}

// --- v1.1.0 Inventory, Drops, Shops & Warper ---

type DropSpawn struct {
	ObjectID      int     `json:"object_id"`
	ItemID        int     `json:"item_id"`
	Amount        int     `json:"amount"`
	X             float64 `json:"x"`
	Y             float64 `json:"y"`
	OwnerInGameID int     `json:"owner_in_game_id,omitempty"`
	PartyID       int64   `json:"party_id,omitempty"`
	TTROSeconds   int     `json:"ttro_seconds,omitempty"`
	TTLSeconds    int     `json:"ttl_seconds,omitempty"`
}

type DropPickupReq struct {
	ObjectID int `json:"object_id"`
}

type DropPickupResp struct {
	OK             bool               `json:"ok"`
	ObjectID       int                `json:"object_id"`
	PickerInGameID int                `json:"picker_in_game_id"`
	ItemID         int                `json:"item_id"`
	Amount         int                `json:"amount"`
	IsZed          bool               `json:"is_zed,omitempty"`
	Zed            int64              `json:"zed,omitempty"`
	Item           *ItemInstanceState `json:"item,omitempty"`
	Error          string             `json:"error,omitempty"`
}

type DropDisappear struct {
	ObjectID int    `json:"object_id"`
	Reason   string `json:"reason,omitempty"` // "expired" | "picked_up"
}

type InventoryEquipReq struct {
	UID           int64 `json:"uid,omitempty"`
	FromContainer int   `json:"from_container"` // 2=Equip, 3=Etc (arrows); 4=Cash rejected
	FromSlot      int   `json:"from_slot"`
	TargetSlot    int   `json:"target_slot"`
	Cosmetic      bool  `json:"cosmetic,omitempty"` // true -> ContainerCosmeticWardrobe (1, zero stats)
}

type InventoryUnequipReq struct {
	UID           int64 `json:"uid,omitempty"`
	FromContainer int   `json:"from_container"` // 0=Equipped, 1=CosmeticWardrobe
	FromSlot      int   `json:"from_slot"`
	TargetSlot    int   `json:"target_slot,omitempty"` // -1 or omitted -> first free slot
}

type InventoryMoveReq struct {
	Container int `json:"container"` // 2=Equip, 3=Etc; 4=Cash rejected
	FromSlot  int `json:"from_slot"`
	ToSlot    int `json:"to_slot"`
}

type InventoryUseReq struct {
	UID       int64 `json:"uid,omitempty"`
	Container int   `json:"container"` // 3=Etc
	Slot      int   `json:"slot"`
	ItemID    int   `json:"item_id,omitempty"` // cross-checked against slot item
}

type InventoryDropReq struct {
	UID       int64 `json:"uid,omitempty"`
	Container int   `json:"container"` // 2=Equip, 3=Etc
	Slot      int   `json:"slot"`
	Amount    int   `json:"amount"`
	ZedAmount int64 `json:"zed_amount,omitempty"` // > 0 drops Zed (item 435)
}

type InventoryUpdateResp struct {
	OK           bool                `json:"ok"`
	Reason       string              `json:"reason,omitempty"`
	Zed          int64               `json:"zed"`
	Equipped     []int               `json:"equipped"`
	Items        []ItemInstanceState `json:"items"`
	GrantedItems []ItemStack         `json:"granted_items,omitempty"`
	Error        string              `json:"error,omitempty"`
}

type ShopBuyReq struct {
	NpcID     int `json:"npc_id"`
	ShopIndex int `json:"shop_index"`
	Quantity  int `json:"quantity"`
}

type ShopSellReq struct {
	NpcID     int   `json:"npc_id"`
	UID       int64 `json:"uid,omitempty"`
	Container int   `json:"container"`
	Slot      int   `json:"slot"`
	Quantity  int   `json:"quantity"`
}

// WarperUseReq resolves dest_map_id and cost_zed strictly server-side from warper_routes.json.
type WarperUseReq struct {
	NpcID      int `json:"npc_id"`
	RouteIndex int `json:"route_index"`
}

// --- v1.1.0 Quests, Job Change, Mission Maps & PT Missions ---

type QuestAbandonReq struct {
	QuestID int `json:"quest_id"`
}

type JobChangeReq struct {
	TargetTier  int `json:"target_tier"`   // 2=Job2 (Lv30), 3=Job3 (Lv60); >=4 strictly rejected
	TargetJobID int `json:"target_job_id"` // 5..12 or 13..20; >=21 (Job4) strictly rejected
	NpcID       int `json:"npc_id,omitempty"`
}

type JobChangedResp struct {
	OK       bool   `json:"ok"`
	InGameID int    `json:"in_game_id"`
	ClassID  int    `json:"class_id"`
	JobTier  int    `json:"job_tier"`
	JobID    int    `json:"job_id"`
	JobName  string `json:"job_name"`
	Error    string `json:"error,omitempty"`
}

type PTMissionAcceptReq struct {
	MissionID int `json:"mission_id"`
	NpcID     int `json:"npc_id,omitempty"`
}

type PTMissionCompleteReq struct {
	MissionID int `json:"mission_id"`
	NpcID     int `json:"npc_id,omitempty"`
}

type PTMissionEntry struct {
	MissionID int    `json:"mission_id"`
	Name      string `json:"name,omitempty"`
	Status    string `json:"status"` // "available" | "active" | "completed"
	Progress  int    `json:"progress"`
	Required  int    `json:"required,omitempty"`
}

type PTMissionUpdateResp struct {
	OK             bool             `json:"ok"`
	Mission        *PTMissionEntry  `json:"mission,omitempty"`
	Missions       []PTMissionEntry `json:"missions,omitempty"`
	RewardsGranted *RewardsGranted  `json:"rewards_granted,omitempty"`
	Error          string           `json:"error,omitempty"`
}

// --- v1.1.0 P2P Economy, Warehouse, Enchant, Craft & Mining ---

type TradeRequestReq struct {
	TargetInGameID int `json:"target_in_game_id"`
}

type TradeRespondReq struct {
	TradeID      int64 `json:"trade_id,omitempty"`
	FromInGameID int   `json:"from_in_game_id,omitempty"`
	Accept       bool  `json:"accept"`
}

type TradeOfferReq struct {
	TradeID       int64  `json:"trade_id,omitempty"`
	AddItemUID    int64  `json:"add_item_uid,omitempty"`
	AddCount      int    `json:"add_count,omitempty"`
	RemoveItemUID int64  `json:"remove_item_uid,omitempty"`
	Zed           *int64 `json:"zed,omitempty"`
}

type TradeLockReq struct {
	TradeID int64 `json:"trade_id,omitempty"`
}

type TradeConfirmReq struct {
	TradeID int64 `json:"trade_id,omitempty"`
}

type TradeCancelReq struct {
	TradeID int64 `json:"trade_id,omitempty"`
}

type TradeOfferItem struct {
	UID          int64        `json:"uid"`
	ItemID       int          `json:"item_id"`
	Count        int          `json:"count"`
	EnchantLevel int          `json:"enchant_level"`
	RareType     int          `json:"rare_type"`
	Options      []ItemOption `json:"options,omitempty"`
}

type TradeSideState struct {
	CharID    int              `json:"char_id"`
	InGameID  int              `json:"in_game_id"`
	Name      string           `json:"name"`
	Zed       int64            `json:"zed"`
	Items     []TradeOfferItem `json:"items"`
	Locked    bool             `json:"locked"`
	Confirmed bool             `json:"confirmed"`
}

type TradeStateResp struct {
	OK        bool            `json:"ok"`
	TradeID   int64           `json:"trade_id"`
	Status    string          `json:"status"` // requested | open | locked_one | locked_both | completed | cancelled
	Initiator *TradeSideState `json:"initiator,omitempty"`
	Partner   *TradeSideState `json:"partner,omitempty"`
	Reason    string          `json:"reason,omitempty"`
	Error     string          `json:"error,omitempty"`
}

type WarehouseListReq struct {
	NpcID int `json:"npc_id,omitempty"`
}

type WarehouseDepositReq struct {
	NpcID      int   `json:"npc_id,omitempty"`
	ItemUID    int64 `json:"item_uid,omitempty"`
	Count      int   `json:"count,omitempty"`
	TargetSlot int   `json:"target_slot,omitempty"`
	Zed        int64 `json:"zed,omitempty"`
}

type WarehouseWithdrawReq struct {
	NpcID      int   `json:"npc_id,omitempty"`
	ItemUID    int64 `json:"item_uid,omitempty"`
	Count      int   `json:"count,omitempty"`
	TargetSlot int   `json:"target_slot,omitempty"`
	Zed        int64 `json:"zed,omitempty"`
}

type WarehouseStateResp struct {
	OK           bool                `json:"ok"`
	AccountID    int                 `json:"account_id"`
	MaxSlots     int                 `json:"max_slots"`
	WarehouseZed int64               `json:"warehouse_zed"`
	PlayerZed    int64               `json:"player_zed"`
	Items        []ItemInstanceState `json:"items"`
	Error        string              `json:"error,omitempty"`
}

type ItemEnchantReq struct {
	TargetItemUID int64 `json:"target_item_uid"`
	StoneItemUID  int64 `json:"stone_item_uid"`
}

type ItemEnchantResultResp struct {
	OK            bool               `json:"ok"`
	TargetItemUID int64              `json:"target_item_uid"`
	ItemID        int                `json:"item_id"`
	Outcome       string             `json:"outcome"` // success | fail | broken
	OldLevel      int                `json:"old_level"`
	NewLevel      int                `json:"new_level"`
	Destroyed     bool               `json:"destroyed"`
	Item          *ItemInstanceState `json:"item,omitempty"`
	Error         string             `json:"error,omitempty"`
}

type CraftMakeReq struct {
	Mode         string `json:"mode"` // "craft" | "cook"
	RecipeItemID int    `json:"recipe_item_id"`
	NpcID        int    `json:"npc_id,omitempty"`
}

type CraftResultResp struct {
	OK           bool               `json:"ok"`
	Mode         string             `json:"mode"`
	RecipeItemID int                `json:"recipe_item_id"`
	ResultItem   *ItemInstanceState `json:"result_item,omitempty"`
	ZedSpent     int64              `json:"zed_spent"`
	Zed          int64              `json:"zed"`
	MixerLevel   int                `json:"mixer_level,omitempty"`
	Error        string             `json:"error,omitempty"`
}

type MiningGatherReq struct {
	Action string `json:"action,omitempty"` // "gather" | "start" | "stop"
	NodeID int    `json:"node_id,omitempty"`
}

type MiningResultResp struct {
	OK       bool        `json:"ok"`
	Active   bool        `json:"active"`
	Gathered []ItemStack `json:"gathered,omitempty"`
	Message  string      `json:"message,omitempty"`
	Messages []string    `json:"messages,omitempty"`
	Error    string      `json:"error,omitempty"`
}

// --- v1.1.0 Social: Extended Chat, Party, Party Forum, Friends, Guild, Pets ---

type ChatWhisper struct {
	ToName       string `json:"to_name"`
	FromName     string `json:"from_name,omitempty"`
	FromInGameID int    `json:"from_in_game_id,omitempty"`
	Message      string `json:"message"`
	OK           *bool  `json:"ok,omitempty"`
	Error        string `json:"error,omitempty"`
}

type ChatParty struct {
	SenderInGameID int    `json:"sender_in_game_id,omitempty"`
	SenderName     string `json:"sender_name,omitempty"`
	Message        string `json:"message"`
	Error          string `json:"error,omitempty"`
}

type ChatGuild struct {
	GuildID      int64  `json:"guild_id,omitempty"`
	SenderCharID int    `json:"sender_char_id,omitempty"`
	SenderName   string `json:"sender_name,omitempty"`
	Message      string `json:"message"`
	Error        string `json:"error,omitempty"`
}

type PartyInviteReq struct {
	TargetInGameID int    `json:"target_in_game_id,omitempty"`
	TargetName     string `json:"target_name,omitempty"`
}

type PartyRespondReq struct {
	PartyID       int64 `json:"party_id,omitempty"`
	InviterCharID int   `json:"inviter_char_id,omitempty"`
	Accept        bool  `json:"accept"`
}

type PartyLeaveReq struct{}

type PartyKickReq struct {
	TargetCharID int `json:"target_char_id"`
}

type PartyTransferReq struct {
	TargetCharID int `json:"target_char_id"`
}

type PartyLootModeReq struct {
	DropsMethod   int `json:"drops_method"`   // 0=FFA, 1=RoundRobin, 2=Random, 3=LeaderOnly
	PaymentMethod int `json:"payment_method"` // 0=Split, 1=Picker
}

type PartyMemberState struct {
	CharID   int    `json:"char_id"`
	InGameID int    `json:"in_game_id"`
	Name     string `json:"name"`
	ClassID  int    `json:"class_id"`
	Level    int    `json:"level"`
	MapID    int    `json:"map_id"`
	HP       int    `json:"hp"`
	MaxHP    int    `json:"max_hp"`
	MP       int    `json:"mp"`
	MaxMP    int    `json:"max_mp"`
	Online   bool   `json:"online"`
}

type PartyInviteInfo struct {
	PartyID       int64  `json:"party_id"`
	InviterCharID int    `json:"inviter_char_id"`
	InviterName   string `json:"inviter_name"`
}

type PartyStateResp struct {
	OK            bool               `json:"ok"`
	Event         string             `json:"event,omitempty"`
	PartyID       int64              `json:"party_id"`
	LeaderCharID  int                `json:"leader_char_id"`
	DropsMethod   int                `json:"drops_method"`
	PaymentMethod int                `json:"payment_method"`
	Members       []PartyMemberState `json:"members"`
	PendingInvite *PartyInviteInfo   `json:"pending_invite,omitempty"`
	Error         string             `json:"error,omitempty"`
}

type PartyForumPostReq struct {
	Action   string `json:"action,omitempty"` // "register" | "remove"
	Title    string `json:"title"`
	MinLevel int    `json:"min_level,omitempty"`
	MaxLevel int    `json:"max_level,omitempty"`
	MapID    int    `json:"map_id,omitempty"`
}

type PartyForumListReq struct {
	MapID    int `json:"map_id,omitempty"`
	MinLevel int `json:"min_level,omitempty"`
	MaxLevel int `json:"max_level,omitempty"`
}

type PartyForumListing struct {
	ListingID    int64  `json:"listing_id"`
	PartyID      int64  `json:"party_id"`
	LeaderCharID int    `json:"leader_char_id"`
	LeaderName   string `json:"leader_name"`
	Title        string `json:"title"`
	MapID        int    `json:"map_id"`
	MinLevel     int    `json:"min_level"`
	MaxLevel     int    `json:"max_level"`
	MemberCount  int    `json:"member_count"`
	MaxMembers   int    `json:"max_members"`
}

type PartyForumStateResp struct {
	OK       bool                `json:"ok"`
	Listings []PartyForumListing `json:"listings"`
	Error    string              `json:"error,omitempty"`
}

type FriendInviteReq struct {
	TargetName string `json:"target_name"`
}

type FriendRespondReq struct {
	FromCharID int    `json:"from_char_id,omitempty"`
	FromName   string `json:"from_name,omitempty"`
	Accept     bool   `json:"accept"`
}

type FriendRemoveReq struct {
	TargetCharID int    `json:"target_char_id,omitempty"`
	TargetName   string `json:"target_name,omitempty"`
}

type FriendBlockReq struct {
	TargetCharID int    `json:"target_char_id,omitempty"`
	TargetName   string `json:"target_name,omitempty"`
	Blocked      bool   `json:"blocked"`
}

type FriendListReq struct{}

type FriendEntry struct {
	CharID       int    `json:"char_id"`
	Name         string `json:"name"`
	RelationType int    `json:"relation_type"` // 1=Friend, 2=Blocked
	Online       bool   `json:"online"`
	ChannelID    int    `json:"channel_id,omitempty"`
	MapID        int    `json:"map_id,omitempty"`
	ClassID      int    `json:"class_id,omitempty"`
	Level        int    `json:"level,omitempty"`
}

type FriendInviteInfo struct {
	FromCharID int    `json:"from_char_id"`
	FromName   string `json:"from_name"`
}

type FriendStateResp struct {
	OK            bool              `json:"ok"`
	Event         string            `json:"event,omitempty"`
	Friends       []FriendEntry     `json:"friends"`
	Blocked       []FriendEntry     `json:"blocked,omitempty"`
	PendingInvite *FriendInviteInfo `json:"pending_invite,omitempty"`
	Error         string            `json:"error,omitempty"`
}

type FriendStatusNotify struct {
	CharID    int    `json:"char_id"`
	Name      string `json:"name"`
	Online    bool   `json:"online"`
	ChannelID int    `json:"channel_id,omitempty"`
	MapID     int    `json:"map_id,omitempty"`
	ClassID   int    `json:"class_id,omitempty"`
	Level     int    `json:"level,omitempty"`
}

type GuildCreateReq struct {
	Name   string `json:"name"`
	Notice string `json:"notice,omitempty"`
}

type GuildInviteReq struct {
	TargetName string `json:"target_name"`
}

type GuildRespondReq struct {
	GuildID int64 `json:"guild_id,omitempty"`
	Accept  bool  `json:"accept"`
}

type GuildLeaveReq struct{}

type GuildExpelReq struct {
	TargetCharID int `json:"target_char_id"`
}

type GuildPromoteReq struct {
	TargetCharID int `json:"target_char_id"`
	NewRank      int `json:"new_rank"` // 1..4 (rank 5 Master only via guild.transfer)
}

type GuildTransferReq struct {
	TargetCharID int `json:"target_char_id"`
}

type GuildDisbandReq struct{}

type GuildMemberState struct {
	CharID    int    `json:"char_id"`
	Name      string `json:"name"`
	Rank      int    `json:"rank"` // 1=Member..5=Master
	ClassID   int    `json:"class_id"`
	Level     int    `json:"level"`
	Online    bool   `json:"online"`
	ChannelID int    `json:"channel_id,omitempty"`
	MapID     int    `json:"map_id,omitempty"`
}

type GuildInviteInfo struct {
	GuildID       int64  `json:"guild_id"`
	GuildName     string `json:"guild_name"`
	InviterCharID int    `json:"inviter_char_id"`
	InviterName   string `json:"inviter_name"`
}

type GuildStateResp struct {
	OK            bool               `json:"ok"`
	Event         string             `json:"event,omitempty"`
	GuildID       int64              `json:"guild_id"`
	Name          string             `json:"name"`
	LeaderCharID  int                `json:"leader_char_id"`
	Notice        string             `json:"notice,omitempty"`
	Emblem        string             `json:"emblem,omitempty"`
	Members       []GuildMemberState `json:"members"`
	PendingInvite *GuildInviteInfo   `json:"pending_invite,omitempty"`
	Error         string             `json:"error,omitempty"`
}

type PetSummonReq struct {
	PetUID int64 `json:"pet_uid"`
}

type PetDismissReq struct{}

type PetFeedReq struct {
	PetUID      int64 `json:"pet_uid"`
	FoodItemUID int64 `json:"food_item_uid,omitempty"`
	FoodItemID  int   `json:"food_item_id,omitempty"` // 3934 Pet Food only; 4479 Super Pet Food banned
}

type PetLootReq struct {
	DropObjectID int `json:"drop_object_id"`
}

type PetStateResp struct {
	OK            bool           `json:"ok"`
	Event         string         `json:"event,omitempty"`
	OwnerInGameID int            `json:"owner_in_game_id"`
	ActivePet     *PetStateInfo  `json:"active_pet,omitempty"`
	Pets          []PetStateInfo `json:"pets,omitempty"`
	Error         string         `json:"error,omitempty"`
}

// ============================================================================
// v1.2.0 Payloads (100% additive, zero P2W / zero Cash / zero Job4 / zero UDP)
// ============================================================================

// --- v1.2.0 AuctionHouse (5) ---

type AuctionListReq struct {
	Page     int    `json:"page,omitempty"`
	PageSize int    `json:"page_size,omitempty"`
	ItemID   int    `json:"item_id,omitempty"`
	Query    string `json:"query,omitempty"`
}

type AuctionCreateReq struct {
	ItemUID       int64 `json:"item_uid"`
	Count         int   `json:"count"`
	PriceZed      int64 `json:"price_zed"`
	DurationHours int   `json:"duration_hours,omitempty"`
}

type AuctionBuyReq struct {
	ListingID int64 `json:"listing_id"`
}

type AuctionCancelReq struct {
	ListingID int64 `json:"listing_id"`
}

type AuctionListingState struct {
	ListingID    int64        `json:"listing_id"`
	SellerCharID int          `json:"seller_char_id"`
	SellerName   string       `json:"seller_name"`
	ItemID       int          `json:"item_id"`
	Count        int          `json:"count"`
	EnchantLevel int          `json:"enchant_level"`
	RareType     int          `json:"rare_type"`
	Options      []ItemOption `json:"options,omitempty"`
	PriceZed     int64        `json:"price_zed"`
	FeePaid      int64        `json:"fee_paid,omitempty"`
	Status       string       `json:"status"` // active | sold | cancelled | expired
	CreatedAt    int64        `json:"created_at,omitempty"`
	ExpiresAt    int64        `json:"expires_at,omitempty"`
	BuyerCharID  int          `json:"buyer_char_id,omitempty"`
}

type AuctionStateResp struct {
	OK         bool                  `json:"ok"`
	Event      string                `json:"event,omitempty"`
	Listings   []AuctionListingState `json:"listings"`
	Page       int                   `json:"page"`
	PageSize   int                   `json:"page_size"`
	Total      int                   `json:"total"`
	FeeRatePct int                   `json:"fee_rate_pct"` // canonical 7
	Error      string                `json:"error,omitempty"`
}

// --- v1.2.0 Mail Offline + ACID Attachments (6) ---

type MailListReq struct {
	Page     int `json:"page,omitempty"`
	PageSize int `json:"page_size,omitempty"`
}

type MailSendReq struct {
	ToName    string `json:"to_name"`
	Subject   string `json:"subject"`
	Body      string `json:"body"`
	ZedAmount int64  `json:"zed_amount,omitempty"`
	ItemUID   int64  `json:"item_uid,omitempty"`
	ItemCount int    `json:"item_count,omitempty"`
}

type MailReadReq struct {
	MailID int64 `json:"mail_id"`
}

type MailClaimReq struct {
	MailID int64 `json:"mail_id"`
}

type MailDeleteReq struct {
	MailID int64 `json:"mail_id"`
}

type MailMessageState struct {
	MailID          int64              `json:"mail_id"`
	SenderCharID    int                `json:"sender_char_id"`
	SenderName      string             `json:"sender_name"`
	RecipientCharID int                `json:"recipient_char_id"`
	Subject         string             `json:"subject"`
	Body            string             `json:"body"`
	ZedAmount       int64              `json:"zed_amount,omitempty"`
	Item            *ItemInstanceState `json:"item,omitempty"`
	IsRead          bool               `json:"is_read"`
	IsClaimed       bool               `json:"is_claimed"`
	CreatedAt       int64              `json:"created_at,omitempty"`
}

type MailStateResp struct {
	OK          bool               `json:"ok"`
	Event       string             `json:"event,omitempty"`
	Messages    []MailMessageState `json:"messages"`
	UnreadCount int                `json:"unread_count"`
	Error       string             `json:"error,omitempty"`
}

// --- v1.2.0 PlayerStore Map 994 (6) ---

type PStoreOpenItem struct {
	ItemUID  int64 `json:"item_uid"`
	Count    int   `json:"count"`
	PriceZed int64 `json:"price_zed"`
}

type PStoreOpenReq struct {
	Title string           `json:"title"`
	Items []PStoreOpenItem `json:"items"`
}

type PStoreCloseReq struct{}

type PStoreListReq struct{}

type PStoreViewReq struct {
	StoreID int64 `json:"store_id"`
}

type PStoreBuyReq struct {
	StoreID     int64 `json:"store_id"`
	StoreItemID int64 `json:"store_item_id"`
	Count       int   `json:"count"`
}

type PStoreItemState struct {
	StoreItemID  int64        `json:"store_item_id"`
	ItemUID      int64        `json:"item_uid"`
	ItemID       int          `json:"item_id"`
	Count        int          `json:"count"`
	PriceZed     int64        `json:"price_zed"`
	EnchantLevel int          `json:"enchant_level"`
	RareType     int          `json:"rare_type"`
	Options      []ItemOption `json:"options,omitempty"`
}

type PStoreStateInfo struct {
	StoreID       int64             `json:"store_id"`
	OwnerCharID   int               `json:"owner_char_id"`
	OwnerInGameID int               `json:"owner_in_game_id,omitempty"`
	OwnerName     string            `json:"owner_name"`
	Title         string            `json:"title"`
	MapID         int               `json:"map_id"` // strictly 994 (Open Market)
	X             float64           `json:"x,omitempty"`
	Y             float64           `json:"y,omitempty"`
	Status        string            `json:"status"` // open | closed
	Items         []PStoreItemState `json:"items,omitempty"`
}

type PStoreStateResp struct {
	OK     bool              `json:"ok"`
	Event  string            `json:"event,omitempty"`
	Store  *PStoreStateInfo  `json:"store,omitempty"`
	Stores []PStoreStateInfo `json:"stores,omitempty"`
	Error  string            `json:"error,omitempty"`
}

// --- v1.2.0 PvP Rooms & GvG over WebSocket (11, ZERO UDP 11050) ---

type PvPCreateReq struct {
	Title      string `json:"title"`
	Password   string `json:"password,omitempty"`
	MaxPlayers int    `json:"max_players"`
	Mode       string `json:"mode,omitempty"` // duel | ffa | team
}

type PvPJoinReq struct {
	RoomID   int64  `json:"room_id"`
	Password string `json:"password,omitempty"`
}

type PvPLeaveReq struct{}

type PvPReadyReq struct {
	Ready bool `json:"ready"`
}

type PvPStartReq struct{}

type PvPHitReq struct {
	TargetInGameID int `json:"target_in_game_id"`
	SkillID        int `json:"skill_id,omitempty"` // 0 = basic attack
}

type PvPPlayerState struct {
	CharID   int    `json:"char_id"`
	InGameID int    `json:"in_game_id"`
	Name     string `json:"name"`
	ClassID  int    `json:"class_id"`
	Level    int    `json:"level"`
	HP       int    `json:"hp"`
	MaxHP    int    `json:"max_hp"`
	Ready    bool   `json:"ready"`
	Team     int    `json:"team,omitempty"`
}

type PvPScoreEntry struct {
	CharID   int    `json:"char_id"`
	InGameID int    `json:"in_game_id"`
	Name     string `json:"name"`
	Kills    int    `json:"kills"`
	Deaths   int    `json:"deaths"`
	Damage   int    `json:"damage,omitempty"`
}

type PvPRoomState struct {
	RoomID      int64            `json:"room_id"`
	Title       string           `json:"title"`
	HasPassword bool             `json:"has_password"`
	HostCharID  int              `json:"host_char_id"`
	MaxPlayers  int              `json:"max_players"`
	Mode        string           `json:"mode"`
	Status      string           `json:"status"` // waiting | countdown | in_progress | ended | closed
	ArenaMapID  int              `json:"arena_map_id,omitempty"`
	Players     []PvPPlayerState `json:"players"`
}

type PvPStateResp struct {
	OK             bool            `json:"ok"`
	Event          string          `json:"event,omitempty"`
	Room           *PvPRoomState   `json:"room,omitempty"`
	Rooms          []PvPRoomState  `json:"rooms,omitempty"`
	Scores         []PvPScoreEntry `json:"scores,omitempty"`
	Status         string          `json:"status,omitempty"`
	WinnerInGameID int             `json:"winner_in_game_id,omitempty"`
	Error          string          `json:"error,omitempty"`
}

type PvPRankReq struct {
	CharID int `json:"char_id,omitempty"`
	Limit  int `json:"limit,omitempty"`
}

type PvPLeaderboardEntry struct {
	CharID    int    `json:"char_id"`
	Name      string `json:"name"`
	Points    int    `json:"points"`
	Wins      int    `json:"wins"`
	Losses    int    `json:"losses"`
	Draws     int    `json:"draws"`
	RankLevel int    `json:"rank_level"` // 1..24
	RankName  string `json:"rank_name"`
}

type PvPRankResp struct {
	OK          bool                  `json:"ok"`
	Points      int                   `json:"points"`
	Wins        int                   `json:"wins"`
	Losses      int                   `json:"losses"`
	Draws       int                   `json:"draws"`
	RankLevel   int                   `json:"rank_level"` // 1..24
	RankName    string                `json:"rank_name"`
	Leaderboard []PvPLeaderboardEntry `json:"leaderboard,omitempty"`
	Error       string                `json:"error,omitempty"`
}

type GvGChallengeReq struct {
	TargetGuildID int64 `json:"target_guild_id"`
}

type GvGRespondReq struct {
	MatchID int64 `json:"match_id"`
	Accept  bool  `json:"accept"`
}

type GvGStateResp struct {
	OK            bool   `json:"ok"`
	Event         string `json:"event,omitempty"`
	MatchID       int64  `json:"match_id"`
	GuildAID      int64  `json:"guild_a_id"`
	GuildBID      int64  `json:"guild_b_id"`
	ScoreA        int    `json:"score_a"`
	ScoreB        int    `json:"score_b"`
	Status        string `json:"status"` // challengable | considering_challenge | standby | in_progress | ended | cancelled
	WinnerGuildID int64  `json:"winner_guild_id,omitempty"`
	Error         string `json:"error,omitempty"`
}

// --- v1.2.0 Classic Extra Content (10) ---

type MonsterBookListReq struct{}

type MonsterBookTransformReq struct {
	MobID int `json:"mob_id"` // 0 to revert
}

type MonsterBookPassiveBonusState struct {
	MaxHP   int `json:"max_hp,omitempty"`
	MaxMP   int `json:"max_mp,omitempty"`
	MinAtk  int `json:"min_atk,omitempty"`
	MaxAtk  int `json:"max_atk,omitempty"`
	MinMAtk int `json:"min_matk,omitempty"`
	MaxMAtk int `json:"max_matk,omitempty"`
	Def     int `json:"def,omitempty"`
	MDef    int `json:"mdef,omitempty"`
	Str     int `json:"str,omitempty"`
	Dex     int `json:"dex,omitempty"`
	Con     int `json:"con,omitempty"`
	Int     int `json:"int,omitempty"`
	Luk     int `json:"luk,omitempty"`
	Wis     int `json:"wis,omitempty"`
	Hit     int `json:"hit,omitempty"`
	Crit    int `json:"crit,omitempty"`
}

type MonsterBookEntry struct {
	MobID          int            `json:"mob_id"`
	Name           string         `json:"name,omitempty"`
	Kills          int            `json:"kills"`
	UnlockedAt     int64          `json:"unlocked_at,omitempty"`
	CardsCollected []int          `json:"cards_collected,omitempty"`
	CardsRequired  []int          `json:"cards_required,omitempty"`
	CardCounts     map[string]int `json:"card_counts,omitempty"`
}

type MonsterBookStateResp struct {
	OK               bool                          `json:"ok"`
	Event            string                        `json:"event,omitempty"`
	UnlockedMobs     []MonsterBookEntry            `json:"unlocked_mobs"`
	TransformedMobID int                           `json:"transformed_mob_id"`
	RegisteredCards  []int                         `json:"registered_cards,omitempty"`
	PassiveBonus     *MonsterBookPassiveBonusState `json:"passive_bonus,omitempty"`
	CardItemID       int                           `json:"card_item_id,omitempty"`
	CardSlot         string                        `json:"card_slot,omitempty"`
	CardLabel        string                        `json:"card_label,omitempty"`
	Announcement     string                        `json:"announcement,omitempty"`
	Error            string                        `json:"error,omitempty"`
}

type WonderPuzzleSubmitReq struct {
	PuzzleID      int   `json:"puzzle_id"`
	AnswerIndices []int `json:"answer_indices"`
}

type WonderPuzzleStateResp struct {
	OK           bool   `json:"ok"`
	Event        string `json:"event,omitempty"`
	PuzzleID     int    `json:"puzzle_id"`
	Solved       bool   `json:"solved"`
	RewardZed    int64  `json:"reward_zed,omitempty"`
	RewardItemID int    `json:"reward_item_id,omitempty"`
	Error        string `json:"error,omitempty"`
}

type WonderGateEnterReq struct {
	GateID int64 `json:"gate_id"`
}

type WonderGateInfo struct {
	GateID      int64   `json:"gate_id"`
	SourceMapID int     `json:"source_map_id"`
	DestMapID   int     `json:"dest_map_id"` // 903 or 904 ([Bonus Map I/II])
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	ExpiresAt   int64   `json:"expires_at,omitempty"`
}

type WonderGateStateResp struct {
	OK            bool             `json:"ok"`
	Event         string           `json:"event,omitempty"`
	ActiveGates   []WonderGateInfo `json:"active_gates"`
	CurrentGateID int64            `json:"current_gate_id,omitempty"`
	Error         string           `json:"error,omitempty"`
}

type MemoryStoneBindReq struct {
	Slot  int    `json:"slot"` // 0..9
	Label string `json:"label,omitempty"`
}

type MemoryStoneUseReq struct {
	Slot int `json:"slot"` // 0..9
}

type MemoryStoneSlot struct {
	Slot  int     `json:"slot"`
	MapID int     `json:"map_id"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Label string  `json:"label,omitempty"`
}

type MemoryStoneStateResp struct {
	OK    bool              `json:"ok"`
	Event string            `json:"event,omitempty"`
	Slots []MemoryStoneSlot `json:"slots"`
	Error string            `json:"error,omitempty"`
}

// ============================================================================
// v1.2.1 Payloads (100% additive E2E Wiring: Quickslots, Mob Combat, Warper/MapMeta)
// ============================================================================

// --- v1.2.1 Quickslots A/S/D/F (2) ---

type QuickslotEntry struct {
	Slot int    `json:"slot"` // 0..3 (A/S/D/F)
	Kind string `json:"kind"` // "" | "item" | "skill"
	ID   int    `json:"id"`
}

type PlayerSetQuickslotReq struct {
	Slot int    `json:"slot"` // 0..3
	Kind string `json:"kind"` // "" (clear) | "item" | "skill"
	ID   int    `json:"id"`
}

type PlayerQuickslotsUpdateResp struct {
	OK         bool             `json:"ok"`
	Quickslots []QuickslotEntry `json:"quickslots"`
	Error      string           `json:"error,omitempty"`
}

// --- v1.2.1 Mob -> Player Combat & AI Movement (2) ---

type MobMove struct {
	ObjectID int     `json:"object_id"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	VelX     float64 `json:"vel_x"`
	Facing   int     `json:"facing"` // -1 | 1
	State    string  `json:"state"`  // "idle" | "patrol" | "chase" | "attack" | "return"
}

type MobAttack struct {
	ObjectID       int  `json:"object_id"`
	TargetInGameID int  `json:"target_in_game_id"`
	Damage         int  `json:"damage"`
	TargetHP       int  `json:"target_hp"`
	TargetMaxHP    int  `json:"target_max_hp"`
	Dead           bool `json:"dead"`
}

// --- v1.2.1 Warper Dialog Routes & MapChanged Metadata ---

type WarperRouteOption struct {
	RouteIndex    int    `json:"route_index"`
	DestMapID     int    `json:"dest_map_id"`
	DestMapName   string `json:"dest_map_name"`
	CostZed       int64  `json:"cost_zed"`
	RequiredLevel int    `json:"required_level"`
	MinLevel      int    `json:"min_level,omitempty"`
}

type MapFootholdMeta struct {
	X1   float64 `json:"x1"`
	Y1   float64 `json:"y1"`
	X2   float64 `json:"x2"`
	Y2   float64 `json:"y2"`
	Kind string  `json:"kind"`
}

type MapPortalMeta struct {
	ID           int     `json:"id"`
	Name         string  `json:"name"`
	X            float64 `json:"x"`
	Y            float64 `json:"y"`
	DestMapID    int     `json:"dest_map_id"`
	DestX        float64 `json:"dest_x"`
	DestY        float64 `json:"dest_y"`
	QuestCond    int     `json:"quest_cond"`
	IsMissionMap bool    `json:"is_mission_map"`
}

type MapNPCMeta struct {
	NpcID int     `json:"npc_id"`
	Name  string  `json:"name"`
	Kind  string  `json:"kind"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
}

type MapChangedMeta struct {
	MapID        int               `json:"map_id"`
	Name         string            `json:"name"`
	Width        float64           `json:"width"`
	Height       float64           `json:"height"`
	RespawnMapID int               `json:"respawn_map_id"`
	IsMissionMap bool              `json:"is_mission_map"`
	Footholds    []MapFootholdMeta `json:"footholds"`
	Portals      []MapPortalMeta   `json:"portals"`
	NPCs         []MapNPCMeta      `json:"npcs"`
}
