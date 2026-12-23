package protocol

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type sharedProtocolDoc struct {
	ProtocolVersion    string                       `json:"protocol_version"`
	CompatibleVersions []string                     `json:"compatible_versions"`
	Transport          string                       `json:"transport"`
	Enums              map[string]json.RawMessage   `json:"enums"`
	Messages           map[string]sharedMessageSpec `json:"messages"`
}

type sharedMessageSpec struct {
	Direction    string          `json:"direction"`
	LegacyOpcode *int            `json:"legacy_opcode"`
	Since        string          `json:"since"`
	Example      json.RawMessage `json:"example"`
}

func loadSharedProtocolDoc(t *testing.T) sharedProtocolDoc {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "shared", "protocol", "messages.json"))
	if err != nil {
		t.Fatalf("read shared/protocol/messages.json: %v", err)
	}
	var doc sharedProtocolDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal messages.json: %v", err)
	}
	return doc
}

var v100MessageTypes = []string{
	TypeAuthLogin,
	TypeAuthLoginOK,
	TypeAuthError,
	TypeChannelList,
	TypeChannelSelect,
	TypeChannelSelected,
	TypeCharList,
	TypeCharCheckName,
	TypeCharCheckNameResult,
	TypeCharCreate,
	TypeCharCreated,
	TypeCharDelete,
	TypeCharDeleted,
	TypeCharSelect,
	TypeCharSelected,
	TypeWorldEnter,
	TypeWorldSnapshot,
	TypePlayerAppear,
	TypePlayerLeave,
	TypePlayerMove,
	TypePlayerJump,
	TypePlayerDash,
	TypePlayerAttack,
	TypePlayerExp,
	TypeMapChange,
	TypeMapChanged,
	TypeNpcTalk,
	TypeNpcDialog,
	TypeQuestAccept,
	TypeQuestComplete,
	TypeQuestState,
	TypeMobDamage,
	TypeMobDamaged,
	TypeMobDie,
	TypeMobRespawn,
	TypeChatSend,
	TypeChatMessage,
	TypeTutorialProgress,
	TypeTutorialState,
	TypePing,
	TypePong,
	TypeNotice,
}

var v110MessageTypes = []string{
	// Stats, Skills, Rest & Revive (9)
	TypePlayerAllocStat,
	TypePlayerAllocSkill,
	TypePlayerSkill,
	TypePlayerRest,
	TypePlayerRevive,
	TypePlayerStatsUpdate,
	TypePlayerBuffUpdate,
	TypePlayerDeath,
	TypePlayerRevived,
	// Inventory, Drops, Shops & Warper (12)
	TypeDropSpawn,
	TypeDropPickup,
	TypeDropDisappear,
	TypeInventoryEquip,
	TypeInventoryUnequip,
	TypeInventoryMove,
	TypeInventoryUse,
	TypeInventoryDrop,
	TypeInventoryUpdate,
	TypeShopBuy,
	TypeShopSell,
	TypeWarperUse,
	// Quests, Job Change, Mission Maps & PT Missions (6)
	TypeQuestAbandon,
	TypeJobChange,
	TypeJobChanged,
	TypePTMissionAccept,
	TypePTMissionComplete,
	TypePTMissionUpdate,
	// P2P Economy, Warehouse, Enchant, Craft & Mining (17)
	TypeTradeRequest,
	TypeTradeRespond,
	TypeTradeOffer,
	TypeTradeLock,
	TypeTradeConfirm,
	TypeTradeCancel,
	TypeTradeState,
	TypeWarehouseList,
	TypeWarehouseDeposit,
	TypeWarehouseWithdraw,
	TypeWarehouseState,
	TypeItemEnchant,
	TypeItemEnchantResult,
	TypeCraftMake,
	TypeCraftResult,
	TypeMiningGather,
	TypeMiningResult,
	// Social: Extended Chat, Party, Party Forum, Friends, Guild, Pets (34)
	TypeChatWhisper,
	TypeChatParty,
	TypeChatGuild,
	TypePartyInvite,
	TypePartyRespond,
	TypePartyLeave,
	TypePartyKick,
	TypePartyTransfer,
	TypePartyLootMode,
	TypePartyState,
	TypePartyForumPost,
	TypePartyForumList,
	TypePartyForumState,
	TypeFriendInvite,
	TypeFriendRespond,
	TypeFriendRemove,
	TypeFriendBlock,
	TypeFriendList,
	TypeFriendState,
	TypeFriendStatus,
	TypeGuildCreate,
	TypeGuildInvite,
	TypeGuildRespond,
	TypeGuildLeave,
	TypeGuildExpel,
	TypeGuildPromote,
	TypeGuildTransfer,
	TypeGuildDisband,
	TypeGuildState,
	TypePetSummon,
	TypePetDismiss,
	TypePetFeed,
	TypePetLoot,
	TypePetState,
}

var v120MessageTypes = []string{
	// AuctionHouse (5)
	TypeAuctionList,
	TypeAuctionCreate,
	TypeAuctionBuy,
	TypeAuctionCancel,
	TypeAuctionState,
	// Mail Offline + ACID Attachments (6)
	TypeMailList,
	TypeMailSend,
	TypeMailRead,
	TypeMailClaim,
	TypeMailDelete,
	TypeMailState,
	// PlayerStore Map 994 (6)
	TypePStoreOpen,
	TypePStoreClose,
	TypePStoreList,
	TypePStoreView,
	TypePStoreBuy,
	TypePStoreState,
	// PvP Rooms & GvG WebSocket (11)
	TypePvPCreate,
	TypePvPJoin,
	TypePvPLeave,
	TypePvPReady,
	TypePvPStart,
	TypePvPHit,
	TypePvPState,
	TypePvPRank,
	TypeGvGChallenge,
	TypeGvGRespond,
	TypeGvGState,
	// Classic Extra Content (10)
	TypeMonsterBookList,
	TypeMonsterBookTransform,
	TypeMonsterBookState,
	TypeWonderPuzzleSubmit,
	TypeWonderPuzzleState,
	TypeWonderGateEnter,
	TypeWonderGateState,
	TypeMemoryStoneBind,
	TypeMemoryStoneUse,
	TypeMemoryStoneState,
}

var v121MessageTypes = []string{
	// Quickslots A/S/D/F (2)
	TypePlayerSetQuickslot,
	TypePlayerQuickslotsUpdate,
	// Mob -> Player Combat & AI Movement (2)
	TypeMobMove,
	TypeMobAttack,
}

var v122MessageTypes = []string{
	// Lobby, Game Options & Restart Parity (3)
	TypeChannelLeave,
	TypePlayerOptions,
	TypePlayerRestart,
}

func TestAllSharedProtocolMessageTypesCovered(t *testing.T) {
	doc := loadSharedProtocolDoc(t)

	if doc.ProtocolVersion != ProtocolVersion {
		t.Fatalf("protocol_version mismatch: shared=%q go=%q", doc.ProtocolVersion, ProtocolVersion)
	}
	if len(v100MessageTypes) != 42 {
		t.Fatalf("expected exactly 42 frozen v1.0.0 message types, got %d", len(v100MessageTypes))
	}
	if len(v110MessageTypes) != 78 {
		t.Fatalf("expected exactly 78 additive v1.1.0 message types, got %d", len(v110MessageTypes))
	}
	if len(v120MessageTypes) != 38 {
		t.Fatalf("expected exactly 38 additive v1.2.0 message types, got %d", len(v120MessageTypes))
	}
	if len(v121MessageTypes) != 4 {
		t.Fatalf("expected exactly 4 additive v1.2.1 message types, got %d", len(v121MessageTypes))
	}
	if len(v122MessageTypes) != 3 {
		t.Fatalf("expected exactly 3 additive v1.2.2 message types, got %d", len(v122MessageTypes))
	}

	known := make(map[string]bool, len(v100MessageTypes)+len(v110MessageTypes)+len(v120MessageTypes)+len(v121MessageTypes)+len(v122MessageTypes))
	for _, msgType := range v100MessageTypes {
		if known[msgType] {
			t.Fatalf("duplicate v1.0.0 message type %q", msgType)
		}
		known[msgType] = true
		if _, ok := doc.Messages[msgType]; !ok {
			t.Errorf("frozen v1.0.0 message type %q is missing from messages.json", msgType)
		}
	}
	for _, msgType := range v110MessageTypes {
		if known[msgType] {
			t.Fatalf("duplicate or colliding v1.1.0 message type %q", msgType)
		}
		known[msgType] = true
		spec, ok := doc.Messages[msgType]
		if !ok {
			t.Errorf("v1.1.0 message type %q is missing from messages.json", msgType)
			continue
		}
		if spec.Since != "1.1.0" {
			t.Errorf("v1.1.0 message type %q should declare since=\"1.1.0\", got %q", msgType, spec.Since)
		}
	}
	for _, msgType := range v120MessageTypes {
		if known[msgType] {
			t.Fatalf("duplicate or colliding v1.2.0 message type %q", msgType)
		}
		known[msgType] = true
		spec, ok := doc.Messages[msgType]
		if !ok {
			t.Errorf("v1.2.0 message type %q is missing from messages.json", msgType)
			continue
		}
		if spec.Since != "1.2.0" {
			t.Errorf("v1.2.0 message type %q should declare since=\"1.2.0\", got %q", msgType, spec.Since)
		}
	}
	for _, msgType := range v121MessageTypes {
		if known[msgType] {
			t.Fatalf("duplicate or colliding v1.2.1 message type %q", msgType)
		}
		known[msgType] = true
		spec, ok := doc.Messages[msgType]
		if !ok {
			t.Errorf("v1.2.1 message type %q is missing from messages.json", msgType)
			continue
		}
		if spec.Since != "1.2.1" {
			t.Errorf("v1.2.1 message type %q should declare since=\"1.2.1\", got %q", msgType, spec.Since)
		}
	}
	for _, msgType := range v122MessageTypes {
		if known[msgType] {
			t.Fatalf("duplicate or colliding v1.2.2 message type %q", msgType)
		}
		known[msgType] = true
		spec, ok := doc.Messages[msgType]
		if !ok {
			t.Errorf("v1.2.2 message type %q is missing from messages.json", msgType)
			continue
		}
		if spec.Since != "1.2.2" {
			t.Errorf("v1.2.2 message type %q should declare since=\"1.2.2\", got %q", msgType, spec.Since)
		}
	}

	for msgType := range doc.Messages {
		if !known[msgType] {
			t.Errorf("messages.json defines %q which is missing in internal/protocol", msgType)
		}
	}
	for msgType := range known {
		if _, ok := doc.Messages[msgType]; !ok {
			t.Errorf("internal/protocol defines %q which is not in messages.json", msgType)
		}
	}
	if len(doc.Messages) != 165 {
		t.Errorf("expected 165 total message types (42 v1.0.0 + 78 v1.1.0 + 38 v1.2.0 + 4 v1.2.1 + 3 v1.2.2), got %d", len(doc.Messages))
	}
}

func TestAllExamplesUnmarshalIntoTypedGoStructs(t *testing.T) {
	doc := loadSharedProtocolDoc(t)

	factories := map[string]func() any{
		// v1.0.0 (42)
		TypeAuthLogin:           func() any { return &AuthLoginReq{} },
		TypeAuthLoginOK:         func() any { return &AuthLoginOK{} },
		TypeAuthError:           func() any { return &AuthError{} },
		TypeChannelList:         func() any { return &ChannelListResp{} },
		TypeChannelSelect:       func() any { return &ChannelSelectReq{} },
		TypeChannelSelected:     func() any { return &ChannelSelectedResp{} },
		TypeCharList:            func() any { return &CharListResp{} },
		TypeCharCheckName:       func() any { return &CharCheckNameReq{} },
		TypeCharCheckNameResult: func() any { return &CharCheckNameResult{} },
		TypeCharCreate:          func() any { return &CharCreateReq{} },
		TypeCharCreated:         func() any { return &CharCreatedResp{} },
		TypeCharDelete:          func() any { return &CharDeleteReq{} },
		TypeCharDeleted:         func() any { return &CharDeletedResp{} },
		TypeCharSelect:          func() any { return &CharSelectReq{} },
		TypeCharSelected:        func() any { return &CharSelectedResp{} },
		TypeWorldEnter:          func() any { return &WorldEnterReq{} },
		TypeWorldSnapshot:       func() any { return &WorldSnapshot{} },
		TypePlayerAppear:        func() any { return &PlayerAppear{} },
		TypePlayerLeave:         func() any { return &PlayerLeave{} },
		TypePlayerMove:          func() any { return &PlayerMove{} },
		TypePlayerJump:          func() any { return &PlayerJump{} },
		TypePlayerDash:          func() any { return &PlayerDash{} },
		TypePlayerAttack:        func() any { return &PlayerAttack{} },
		TypePlayerExp:           func() any { return &PlayerExp{} },
		TypeMapChange:           func() any { return &MapChangeReq{} },
		TypeMapChanged:          func() any { return &MapChangedResp{} },
		TypeNpcTalk:             func() any { return &NpcTalkReq{} },
		TypeNpcDialog:           func() any { return &NpcDialogResp{} },
		TypeQuestAccept:         func() any { return &QuestAcceptReq{} },
		TypeQuestComplete:       func() any { return &QuestCompleteReq{} },
		TypeQuestState:          func() any { return &QuestStateResp{} },
		TypeMobDamage:           func() any { return &MobDamageReq{} },
		TypeMobDamaged:          func() any { return &MobDamaged{} },
		TypeMobDie:              func() any { return &MobDie{} },
		TypeMobRespawn:          func() any { return &MobRespawn{} },
		TypeChatSend:            func() any { return &ChatSendReq{} },
		TypeChatMessage:         func() any { return &ChatMessage{} },
		TypeTutorialProgress:    func() any { return &TutorialProgressReq{} },
		TypeTutorialState:       func() any { return &TutorialState{} },
		TypePing:                func() any { return &PingPong{} },
		TypePong:                func() any { return &PingPong{} },
		TypeNotice:              func() any { return &Notice{} },

		// v1.1.0 Stats, Skills, Rest & Revive (9)
		TypePlayerAllocStat:   func() any { return &PlayerAllocStatReq{} },
		TypePlayerAllocSkill:  func() any { return &PlayerAllocSkillReq{} },
		TypePlayerSkill:       func() any { return &PlayerSkill{} },
		TypePlayerRest:        func() any { return &PlayerRestReq{} },
		TypePlayerRevive:      func() any { return &PlayerReviveReq{} },
		TypePlayerStatsUpdate: func() any { return &PlayerStatsUpdateResp{} },
		TypePlayerBuffUpdate:  func() any { return &PlayerBuffUpdate{} },
		TypePlayerDeath:       func() any { return &PlayerDeath{} },
		TypePlayerRevived:     func() any { return &PlayerRevived{} },

		// v1.1.0 Inventory, Drops, Shops & Warper (12)
		TypeDropSpawn:        func() any { return &DropSpawn{} },
		TypeDropPickup:       func() any { return &DropPickupResp{} },
		TypeDropDisappear:    func() any { return &DropDisappear{} },
		TypeInventoryEquip:   func() any { return &InventoryEquipReq{} },
		TypeInventoryUnequip: func() any { return &InventoryUnequipReq{} },
		TypeInventoryMove:    func() any { return &InventoryMoveReq{} },
		TypeInventoryUse:     func() any { return &InventoryUseReq{} },
		TypeInventoryDrop:    func() any { return &InventoryDropReq{} },
		TypeInventoryUpdate:  func() any { return &InventoryUpdateResp{} },
		TypeShopBuy:          func() any { return &ShopBuyReq{} },
		TypeShopSell:         func() any { return &ShopSellReq{} },
		TypeWarperUse:        func() any { return &WarperUseReq{} },

		// v1.1.0 Quests, Job Change, Mission Maps & PT Missions (6)
		TypeQuestAbandon:      func() any { return &QuestAbandonReq{} },
		TypeJobChange:         func() any { return &JobChangeReq{} },
		TypeJobChanged:        func() any { return &JobChangedResp{} },
		TypePTMissionAccept:   func() any { return &PTMissionAcceptReq{} },
		TypePTMissionComplete: func() any { return &PTMissionCompleteReq{} },
		TypePTMissionUpdate:   func() any { return &PTMissionUpdateResp{} },

		// v1.1.0 P2P Economy, Warehouse, Enchant, Craft & Mining (17)
		TypeTradeRequest:      func() any { return &TradeRequestReq{} },
		TypeTradeRespond:      func() any { return &TradeRespondReq{} },
		TypeTradeOffer:        func() any { return &TradeOfferReq{} },
		TypeTradeLock:         func() any { return &TradeLockReq{} },
		TypeTradeConfirm:      func() any { return &TradeConfirmReq{} },
		TypeTradeCancel:       func() any { return &TradeCancelReq{} },
		TypeTradeState:        func() any { return &TradeStateResp{} },
		TypeWarehouseList:     func() any { return &WarehouseListReq{} },
		TypeWarehouseDeposit:  func() any { return &WarehouseDepositReq{} },
		TypeWarehouseWithdraw: func() any { return &WarehouseWithdrawReq{} },
		TypeWarehouseState:    func() any { return &WarehouseStateResp{} },
		TypeItemEnchant:       func() any { return &ItemEnchantReq{} },
		TypeItemEnchantResult: func() any { return &ItemEnchantResultResp{} },
		TypeCraftMake:         func() any { return &CraftMakeReq{} },
		TypeCraftResult:       func() any { return &CraftResultResp{} },
		TypeMiningGather:      func() any { return &MiningGatherReq{} },
		TypeMiningResult:      func() any { return &MiningResultResp{} },

		// v1.1.0 Social (34)
		TypeChatWhisper:     func() any { return &ChatWhisper{} },
		TypeChatParty:       func() any { return &ChatParty{} },
		TypeChatGuild:       func() any { return &ChatGuild{} },
		TypePartyInvite:     func() any { return &PartyInviteReq{} },
		TypePartyRespond:    func() any { return &PartyRespondReq{} },
		TypePartyLeave:      func() any { return &PartyLeaveReq{} },
		TypePartyKick:       func() any { return &PartyKickReq{} },
		TypePartyTransfer:   func() any { return &PartyTransferReq{} },
		TypePartyLootMode:   func() any { return &PartyLootModeReq{} },
		TypePartyState:      func() any { return &PartyStateResp{} },
		TypePartyForumPost:  func() any { return &PartyForumPostReq{} },
		TypePartyForumList:  func() any { return &PartyForumListReq{} },
		TypePartyForumState: func() any { return &PartyForumStateResp{} },
		TypeFriendInvite:    func() any { return &FriendInviteReq{} },
		TypeFriendRespond:   func() any { return &FriendRespondReq{} },
		TypeFriendRemove:    func() any { return &FriendRemoveReq{} },
		TypeFriendBlock:     func() any { return &FriendBlockReq{} },
		TypeFriendList:      func() any { return &FriendListReq{} },
		TypeFriendState:     func() any { return &FriendStateResp{} },
		TypeFriendStatus:    func() any { return &FriendStatusNotify{} },
		TypeGuildCreate:     func() any { return &GuildCreateReq{} },
		TypeGuildInvite:     func() any { return &GuildInviteReq{} },
		TypeGuildRespond:    func() any { return &GuildRespondReq{} },
		TypeGuildLeave:      func() any { return &GuildLeaveReq{} },
		TypeGuildExpel:      func() any { return &GuildExpelReq{} },
		TypeGuildPromote:    func() any { return &GuildPromoteReq{} },
		TypeGuildTransfer:   func() any { return &GuildTransferReq{} },
		TypeGuildDisband:    func() any { return &GuildDisbandReq{} },
		TypeGuildState:      func() any { return &GuildStateResp{} },
		TypePetSummon:       func() any { return &PetSummonReq{} },
		TypePetDismiss:      func() any { return &PetDismissReq{} },
		TypePetFeed:         func() any { return &PetFeedReq{} },
		TypePetLoot:         func() any { return &PetLootReq{} },
		TypePetState:        func() any { return &PetStateResp{} },

		// v1.2.0 AuctionHouse (5)
		TypeAuctionList:   func() any { return &AuctionListReq{} },
		TypeAuctionCreate: func() any { return &AuctionCreateReq{} },
		TypeAuctionBuy:    func() any { return &AuctionBuyReq{} },
		TypeAuctionCancel: func() any { return &AuctionCancelReq{} },
		TypeAuctionState:  func() any { return &AuctionStateResp{} },

		// v1.2.0 Mail Offline + ACID Attachments (6)
		TypeMailList:   func() any { return &MailListReq{} },
		TypeMailSend:   func() any { return &MailSendReq{} },
		TypeMailRead:   func() any { return &MailReadReq{} },
		TypeMailClaim:  func() any { return &MailClaimReq{} },
		TypeMailDelete: func() any { return &MailDeleteReq{} },
		TypeMailState:  func() any { return &MailStateResp{} },

		// v1.2.0 PlayerStore Map 994 (6)
		TypePStoreOpen:  func() any { return &PStoreOpenReq{} },
		TypePStoreClose: func() any { return &PStoreCloseReq{} },
		TypePStoreList:  func() any { return &PStoreListReq{} },
		TypePStoreView:  func() any { return &PStoreViewReq{} },
		TypePStoreBuy:   func() any { return &PStoreBuyReq{} },
		TypePStoreState: func() any { return &PStoreStateResp{} },

		// v1.2.0 PvP Rooms & GvG WebSocket (11)
		TypePvPCreate:    func() any { return &PvPCreateReq{} },
		TypePvPJoin:      func() any { return &PvPJoinReq{} },
		TypePvPLeave:     func() any { return &PvPLeaveReq{} },
		TypePvPReady:     func() any { return &PvPReadyReq{} },
		TypePvPStart:     func() any { return &PvPStartReq{} },
		TypePvPHit:       func() any { return &PvPHitReq{} },
		TypePvPState:     func() any { return &PvPStateResp{} },
		TypePvPRank:      func() any { return &PvPRankResp{} },
		TypeGvGChallenge: func() any { return &GvGChallengeReq{} },
		TypeGvGRespond:   func() any { return &GvGRespondReq{} },
		TypeGvGState:     func() any { return &GvGStateResp{} },

		// v1.2.0 Classic Extra Content (10)
		TypeMonsterBookList:      func() any { return &MonsterBookListReq{} },
		TypeMonsterBookTransform: func() any { return &MonsterBookTransformReq{} },
		TypeMonsterBookState:     func() any { return &MonsterBookStateResp{} },
		TypeWonderPuzzleSubmit:   func() any { return &WonderPuzzleSubmitReq{} },
		TypeWonderPuzzleState:    func() any { return &WonderPuzzleStateResp{} },
		TypeWonderGateEnter:      func() any { return &WonderGateEnterReq{} },
		TypeWonderGateState:      func() any { return &WonderGateStateResp{} },
		TypeMemoryStoneBind:      func() any { return &MemoryStoneBindReq{} },
		TypeMemoryStoneUse:       func() any { return &MemoryStoneUseReq{} },
		TypeMemoryStoneState:     func() any { return &MemoryStoneStateResp{} },

		// v1.2.1 Wiring E2E: Quickslots & Mob Combat (4)
		TypePlayerSetQuickslot:     func() any { return &PlayerSetQuickslotReq{} },
		TypePlayerQuickslotsUpdate: func() any { return &PlayerQuickslotsUpdateResp{} },
		TypeMobMove:                func() any { return &MobMove{} },
		TypeMobAttack:              func() any { return &MobAttack{} },

		// v1.2.2 Lobby, Game Options & Restart Parity (3)
		TypeChannelLeave:  func() any { return &ChannelLeaveReq{} },
		TypePlayerOptions: func() any { return &PlayerOptions{} },
		TypePlayerRestart: func() any { return &PlayerRestartReq{} },
	}

	if len(factories) != len(doc.Messages) {
		t.Fatalf("factory map size %d != messages.json size %d", len(factories), len(doc.Messages))
	}

	for msgType, spec := range doc.Messages {
		ctor, ok := factories[msgType]
		if !ok {
			t.Errorf("missing Go struct factory for %q", msgType)
			continue
		}
		if len(spec.Example) == 0 {
			t.Errorf("message %q has no example in messages.json", msgType)
			continue
		}
		target := ctor()
		dec := json.NewDecoder(bytes.NewReader(spec.Example))
		dec.DisallowUnknownFields()
		if err := dec.Decode(target); err != nil {
			t.Errorf("example for %q failed strict decode into %T: %v", msgType, target, err)
			continue
		}
		raw, err := MarshalEnvelope(msgType, 1, target)
		if err != nil {
			t.Errorf("MarshalEnvelope failed for %q: %v", msgType, err)
			continue
		}
		var env Envelope
		if err := json.Unmarshal(raw, &env); err != nil {
			t.Errorf("round-trip Envelope unmarshal failed for %q: %v", msgType, err)
			continue
		}
		if env.Type != msgType || env.Seq != 1 {
			t.Errorf("round-trip Envelope mismatch for %q: got type=%q seq=%d", msgType, env.Type, env.Seq)
		}
	}

	// Also verify request struct for bidirectional drop.pickup.
	reqRaw, err := MarshalEnvelope(TypeDropPickup, 7, DropPickupReq{ObjectID: 10})
	if err != nil {
		t.Fatalf("MarshalEnvelope drop.pickup req: %v", err)
	}
	var env Envelope
	if err := json.Unmarshal(reqRaw, &env); err != nil {
		t.Fatalf("unmarshal drop.pickup req envelope: %v", err)
	}
	var pickupReq DropPickupReq
	if err := json.Unmarshal(env.Payload, &pickupReq); err != nil || pickupReq.ObjectID != 10 {
		t.Fatalf("unexpected drop.pickup req decode: %+v err=%v", pickupReq, err)
	}

	// Also verify request struct for bidirectional pvp.rank (strict decode).
	pvpRankReqRaw, err := MarshalEnvelope(TypePvPRank, 8, PvPRankReq{CharID: 1, Limit: 10})
	if err != nil {
		t.Fatalf("MarshalEnvelope pvp.rank req: %v", err)
	}
	var pvpEnv Envelope
	if err := json.Unmarshal(pvpRankReqRaw, &pvpEnv); err != nil {
		t.Fatalf("unmarshal pvp.rank req envelope: %v", err)
	}
	var rankReq PvPRankReq
	dec := json.NewDecoder(bytes.NewReader(pvpEnv.Payload))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rankReq); err != nil || rankReq.CharID != 1 || rankReq.Limit != 10 {
		t.Fatalf("unexpected pvp.rank req decode: %+v err=%v", rankReq, err)
	}
}

func TestV100BackwardCompatibilityAndMarshalEnvelope(t *testing.T) {
	// Empty / nil payload must always marshal to JSON object {}.
	raw, err := MarshalEnvelope(TypePing, 0, nil)
	if err != nil {
		t.Fatalf("MarshalEnvelope nil payload: %v", err)
	}
	var env Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("unmarshal nil payload envelope: %v", err)
	}
	if string(env.Payload) != "{}" {
		t.Fatalf("expected {} payload for nil, got %s", string(env.Payload))
	}

	// v1.0.0 quest.complete without choice_index must decode cleanly with ChoiceIndex=0.
	var qc QuestCompleteReq
	if err := json.Unmarshal([]byte(`{"quest_id":4,"npc_id":16}`), &qc); err != nil {
		t.Fatalf("unmarshal v1.0.0 quest.complete: %v", err)
	}
	if qc.QuestID != 4 || qc.NpcID != 16 || qc.ChoiceIndex != 0 {
		t.Fatalf("unexpected v1.0.0 quest.complete decode: %+v", qc)
	}

	// v1.1.0 quest.complete with choice_index must decode cleanly.
	var qcV11 QuestCompleteReq
	if err := json.Unmarshal([]byte(`{"quest_id":44,"npc_id":89,"choice_index":2}`), &qcV11); err != nil {
		t.Fatalf("unmarshal v1.1.0 quest.complete: %v", err)
	}
	if qcV11.ChoiceIndex != 2 {
		t.Fatalf("expected ChoiceIndex=2, got %d", qcV11.ChoiceIndex)
	}

	// v1.0.0/v1.1.0 PlayerState without v1.2.0 transformed_mob_id must decode cleanly.
	var ps PlayerState
	if err := json.Unmarshal([]byte(`{"in_game_id":500,"char_id":1,"name":"Aventureiro","class_id":1}`), &ps); err != nil {
		t.Fatalf("unmarshal v1.0.0 PlayerState: %v", err)
	}
	if ps.TransformedMobID != 0 {
		t.Fatalf("expected TransformedMobID=0, got %d", ps.TransformedMobID)
	}

	// Verify v1.0.0, v1.1.0, v1.2.0, v1.2.1 and v1.2.2 protocol compatibility markers.
	doc := loadSharedProtocolDoc(t)
	has100, has110, has120, has121, has122 := false, false, false, false, false
	for _, v := range doc.CompatibleVersions {
		switch v {
		case "1.0.0":
			has100 = true
		case "1.1.0":
			has110 = true
		case "1.2.0":
			has120 = true
		case "1.2.1":
			has121 = true
		case "1.2.2":
			has122 = true
		}
	}
	if !has100 || !has110 || !has120 || !has121 || !has122 {
		t.Errorf("compatible_versions must include 1.0.0, 1.1.0, 1.2.0, 1.2.1 and 1.2.2, got %v", doc.CompatibleVersions)
	}
}

func TestV121AdditiveWireContractsRoundTrip(t *testing.T) {
	// 1. MonsterBook A/B/C + PassiveBonus round-trip & strict JSON field checks.
	mb := MonsterBookStateResp{
		OK:    true,
		Event: "card_registered",
		UnlockedMobs: []MonsterBookEntry{
			{
				MobID:          21,
				Name:           "Yellow Puma",
				Kills:          5,
				UnlockedAt:     1700000000,
				CardsCollected: []int{4480, 4481, 4482},
				CardsRequired:  []int{4480, 4481, 4482},
			},
		},
		TransformedMobID: 21,
		RegisteredCards:  []int{4480, 4481, 4482},
		PassiveBonus: &MonsterBookPassiveBonusState{
			MaxHP: 30, MaxMP: 10, MinAtk: 2, MaxAtk: 4, MinMAtk: 1, MaxMAtk: 3,
			Def: 5, MDef: 4, Str: 1, Dex: 2, Con: 3, Int: 4, Luk: 5, Wis: 6, Hit: 7, Crit: 8,
		},
	}
	raw, err := MarshalEnvelope(TypeMonsterBookState, 11, mb)
	if err != nil {
		t.Fatalf("MarshalEnvelope monsterbook.state: %v", err)
	}
	var env Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("unmarshal monsterbook.state envelope: %v", err)
	}
	var decodedMB MonsterBookStateResp
	dec := json.NewDecoder(bytes.NewReader(env.Payload))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&decodedMB); err != nil {
		t.Fatalf("strict decode monsterbook.state v1.2.1: %v", err)
	}
	if decodedMB.PassiveBonus == nil || decodedMB.PassiveBonus.Crit != 8 || decodedMB.PassiveBonus.MaxMAtk != 3 || len(decodedMB.RegisteredCards) != 3 {
		t.Fatalf("unexpected monsterbook.state v1.2.1 decode: %+v", decodedMB)
	}

	// 2. Quickslots in PlayerState + set/update messages.
	ps := PlayerState{
		InGameID: 500,
		CharID:   1,
		Name:     "Aventureiro",
		Quickslots: []QuickslotEntry{
			{Slot: 0, Kind: QuickslotKindItem, ID: 1284},
			{Slot: 2, Kind: QuickslotKindSkill, ID: 585},
		},
	}
	psBytes, err := json.Marshal(ps)
	if err != nil {
		t.Fatalf("marshal PlayerState with quickslots: %v", err)
	}
	var psDec PlayerState
	if err := json.Unmarshal(psBytes, &psDec); err != nil || len(psDec.Quickslots) != 2 || psDec.Quickslots[1].ID != 585 {
		t.Fatalf("unexpected PlayerState quickslots round-trip: %+v err=%v", psDec.Quickslots, err)
	}
	// Empty quickslots must be omitted for v1.0.0/v1.1.0/v1.2.0 wire compactness.
	psEmptyBytes, err := json.Marshal(PlayerState{InGameID: 500, CharID: 1})
	if err != nil {
		t.Fatalf("marshal PlayerState empty quickslots: %v", err)
	}
	if strings.Contains(string(psEmptyBytes), `"quickslots"`) {
		t.Errorf("expected empty quickslots omitted from PlayerState JSON, got %s", string(psEmptyBytes))
	}

	// 3. NpcDialogResp with WarperRoutes (Wapi 442) & omission when empty.
	dlg := NpcDialogResp{
		NpcID:    442,
		ObjectID: 12,
		NpcName:  "Wapi",
		Greeting: "Para onde deseja viajar?",
		Lines:    []string{"Escolha um destino."},
		Quests:   []NpcQuestOffer{},
		WarperRoutes: []WarperRouteOption{
			{RouteIndex: 0, DestMapID: 39, DestMapName: "Francis Town", CostZed: 200, RequiredLevel: 1},
		},
	}
	dlgRaw, err := MarshalEnvelope(TypeNpcDialog, 12, dlg)
	if err != nil {
		t.Fatalf("MarshalEnvelope npc.dialog with warper_routes: %v", err)
	}
	var dlgEnv Envelope
	if err := json.Unmarshal(dlgRaw, &dlgEnv); err != nil {
		t.Fatalf("unmarshal npc.dialog envelope: %v", err)
	}
	var dlgDec NpcDialogResp
	dec = json.NewDecoder(bytes.NewReader(dlgEnv.Payload))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&dlgDec); err != nil || len(dlgDec.WarperRoutes) != 1 || dlgDec.WarperRoutes[0].CostZed != 200 {
		t.Fatalf("unexpected npc.dialog warper_routes decode: %+v err=%v", dlgDec, err)
	}

	// 4. MapChangedResp with MapMeta & backward compat when MapMeta is nil.
	mc := MapChangedResp{
		OK:           true,
		FromMapID:    300,
		MapID:        303,
		MapName:      "Cidade de Elgaill",
		X:            500,
		Y:            480,
		Players:      []RemotePlayerState{},
		NPCs:         []NpcInstanceState{},
		Drops:        []DropState{},
		TutorialStep: 8,
		MapMeta: &MapChangedMeta{
			MapID:        303,
			Name:         "Cidade de Elgaill",
			Width:        2400,
			Height:       900,
			RespawnMapID: 303,
			IsMissionMap: false,
			Footholds:    []MapFootholdMeta{{X1: 0, Y1: 600, X2: 2400, Y2: 600, Kind: "ground"}},
			Portals:      []MapPortalMeta{{ID: 1, Name: "Saída", X: 2200, Y: 580, DestMapID: 304, DestX: 120, DestY: 580, QuestCond: 0, IsMissionMap: false}},
			NPCs:         []MapNPCMeta{{NpcID: 442, Name: "Wapi", Kind: "warper", X: 640, Y: 600}},
		},
	}
	mcRaw, err := MarshalEnvelope(TypeMapChanged, 13, mc)
	if err != nil {
		t.Fatalf("MarshalEnvelope map.changed with map_meta: %v", err)
	}
	var mcEnv Envelope
	if err := json.Unmarshal(mcRaw, &mcEnv); err != nil {
		t.Fatalf("unmarshal map.changed envelope: %v", err)
	}
	var mcDec MapChangedResp
	dec = json.NewDecoder(bytes.NewReader(mcEnv.Payload))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&mcDec); err != nil || mcDec.MapMeta == nil || len(mcDec.MapMeta.Footholds) != 1 || len(mcDec.MapMeta.Portals) != 1 || len(mcDec.MapMeta.NPCs) != 1 {
		t.Fatalf("unexpected map.changed map_meta decode: %+v err=%v", mcDec, err)
	}
}

func TestAntiP2WAndAntiUDPProtocolInvariants(t *testing.T) {
	doc := loadSharedProtocolDoc(t)

	if doc.Transport != "websocket" {
		t.Errorf("transport MUST be \"websocket\" (UDP 11050 abolished), got %q", doc.Transport)
	}

	forbidden := []string{
		"cash",
		"gacha",
		"raffle",
		"wonderstone",
		"auto_battle",
		"fourthjob",
		"job4",
		"attraction",
		"megaphone",
		"bozer",
		"attendance",
		"udp",
		"11050",
		"p2p",
	}
	vetoedOpcodes := map[int]string{
		// Classic anti-P2W opcodes (<= 432)
		249: "Attendance",
		255: "Cash_BuyItem",
		256: "Cash_GiftItem",
		261: "Cash_Equip",
		262: "Cash_UnEquip",
		263: "Cash_Inventory",
		264: "Cash_Open_Package",
		266: "Cash_ItemExpiration1",
		267: "Cash_ItemExpiration2",
		268: "Cash_ItemUse",
		270: "Server_Mic",
		273: "Cash_Move",
		274: "Cashshop_Enter",
		276: "Cashshop_CheckGiftRecipient",
		277: "Cash_ItemExpiration3",
		279: "PCSign",
		314: "CashShop_Use_Coupon",
		315: "CashShop_Info",
		318: "Attraction",
		320: "Give_Fame_1",
		321: "Give_Fame_2",
		322: "Give_Fame_3",
		346: "SpinRaffle",
		347: "Raffle_Appear",
		353: "Wonderstone_Use",
		396: "DailyWinningBox",
		424: "Bozer_Item_Exchange",
		// Legacy PvP UDP 11050 opcodes (abolished)
		386: "SetUDPPortNumber",
		387: "PvP_UDP_387",
		388: "PvP_UDP_388",
		405: "PvP_UDP_BeginMatch",
		406: "PvP_UDP_406",
		407: "PvP_UDP_407",
	}

	for msgType, spec := range doc.Messages {
		lower := strings.ToLower(msgType)
		for _, bad := range forbidden {
			if strings.Contains(lower, bad) {
				t.Errorf("message type %q violates anti-P2W/anti-UDP policy (contains %q)", msgType, bad)
			}
		}
		if spec.LegacyOpcode != nil {
			op := *spec.LegacyOpcode
			if op > 432 {
				t.Errorf("message type %q references forbidden KR WK3 opcode %d (> 432)", msgType, op)
			}
			if reason, vetoed := vetoedOpcodes[op]; vetoed {
				t.Errorf("message type %q references vetoed legacy opcode %d (%s)", msgType, op, reason)
			}
		}
	}

	rawContainers, ok := doc.Enums["inventory_container"]
	if !ok {
		t.Fatalf("enums.inventory_container missing from messages.json")
	}
	var containers map[string]string
	if err := json.Unmarshal(rawContainers, &containers); err != nil {
		t.Fatalf("unmarshal enums.inventory_container: %v", err)
	}
	if _, hasCash := containers["4"]; hasCash {
		t.Errorf("inventory_container MUST NOT define container 4 (Cash is banned by anti-P2W policy)")
	}
}
