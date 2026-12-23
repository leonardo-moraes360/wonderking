package world

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"wonder-world/server/internal/protocol"
)

const socialMaxChatRunes = 120

// initSocial idempotently initializes all social subsystem managers (Party, Friends, Guild, Pets)
// and registers their lifecycle, EXP split, and drop loot hooks on World.
func (w *World) initSocial() {
	_ = w.partyManager()
	_ = w.friendManager()
	_ = w.guildManager()
	_ = w.petManager()
}

func socialBoolPtr(v bool) *bool {
	return &v
}

// socialSanitizeChat strips control characters, trims whitespace, and enforces the canonical
// 120-rune message length cap (docs/25 §5.2).
func socialSanitizeChat(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		if unicode.IsControl(r) && r != ' ' {
			continue
		}
		b.WriteRune(r)
	}
	trimmed := strings.TrimSpace(b.String())
	if utf8.RuneCountInString(trimmed) > socialMaxChatRunes {
		runes := []rune(trimmed)
		trimmed = strings.TrimSpace(string(runes[:socialMaxChatRunes]))
	}
	return trimmed
}

// handleChatWhisper handles cross-channel private whispers (legacy opcode 139).
// Rules (docs/25 §5.2):
//   - Always stamps FromName and FromInGameID server-side (anti-spoofing).
//   - Case-insensitive target lookup; returns explicit error if target is offline or nonexistent.
//   - Respects recipient blocklist (`store.IsBlocked(targetCharID, senderCharID)`).
//   - Delivers to target and echoes confirmation to sender.
func (w *World) handleChatWhisper(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.ChatWhisper
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypeChatWhisper, seq, protocol.ChatWhisper{
			OK:    socialBoolPtr(false),
			Error: "Requisição de sussurro inválida.",
		})
		return
	}

	senderInGameID, _ := sess.InGameState()
	senderCharID := sess.CharID()
	senderName := sess.CharName()
	if senderInGameID <= 0 || senderCharID <= 0 {
		return
	}

	toName := strings.TrimSpace(req.ToName)
	msg := socialSanitizeChat(req.Message)
	if toName == "" {
		sess.Send(protocol.TypeChatWhisper, seq, protocol.ChatWhisper{
			FromName:     senderName,
			FromInGameID: senderInGameID,
			Message:      msg,
			OK:           socialBoolPtr(false),
			Error:        "Informe o nome do destinatário.",
		})
		return
	}
	if msg == "" {
		sess.Send(protocol.TypeChatWhisper, seq, protocol.ChatWhisper{
			ToName:       toName,
			FromName:     senderName,
			FromInGameID: senderInGameID,
			OK:           socialBoolPtr(false),
			Error:        "Mensagem vazia não pode ser enviada.",
		})
		return
	}

	targetSess := w.findSessionByCharName(toName)
	if targetSess == nil || targetSess.State() != StateInGame {
		sess.Send(protocol.TypeChatWhisper, seq, protocol.ChatWhisper{
			ToName:       toName,
			FromName:     senderName,
			FromInGameID: senderInGameID,
			Message:      msg,
			OK:           socialBoolPtr(false),
			Error:        fmt.Sprintf("Jogador %q está offline ou não existe.", toName),
		})
		return
	}

	targetCharID := targetSess.CharID()
	targetName := targetSess.CharName()

	if targetCharID != senderCharID && w.store != nil {
		blocked, err := w.store.IsBlocked(targetCharID, senderCharID)
		if err == nil && blocked {
			sess.Send(protocol.TypeChatWhisper, seq, protocol.ChatWhisper{
				ToName:       targetName,
				FromName:     senderName,
				FromInGameID: senderInGameID,
				Message:      msg,
				OK:           socialBoolPtr(false),
				Error:        fmt.Sprintf("Não foi possível enviar sussurro para %s (você está bloqueado).", targetName),
			})
			return
		}
	}
	if targetSess != sess && targetSess.Options().RefuseWhisper {
		sess.Send(protocol.TypeChatWhisper, seq, protocol.ChatWhisper{
			ToName:       targetName,
			FromName:     senderName,
			FromInGameID: senderInGameID,
			Message:      msg,
			OK:           socialBoolPtr(false),
			Error:        fmt.Sprintf("O jogador %s está recusando sussurros.", targetName),
		})
		return
	}

	out := protocol.ChatWhisper{
		ToName:       targetName,
		FromName:     senderName,
		FromInGameID: senderInGameID,
		Message:      msg,
		OK:           socialBoolPtr(true),
	}
	if targetSess != sess {
		targetSess.Send(protocol.TypeChatWhisper, 0, out)
	}
	sess.Send(protocol.TypeChatWhisper, seq, out)
}

// handleChatParty handles party-only chat (`#`, legacy opcode 174).
// Requires active party membership, stamps sender identity server-side,
// and delivers to all online party members across maps.
func (w *World) handleChatParty(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.ChatParty
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypeChatParty, seq, protocol.ChatParty{
			Error: "Requisição de chat de party inválida.",
		})
		return
	}

	senderInGameID, _ := sess.InGameState()
	senderCharID := sess.CharID()
	senderName := sess.CharName()
	if senderInGameID <= 0 || senderCharID <= 0 {
		return
	}

	msg := socialSanitizeChat(req.Message)
	if msg == "" {
		sess.Send(protocol.TypeChatParty, seq, protocol.ChatParty{
			SenderInGameID: senderInGameID,
			SenderName:     senderName,
			Error:          "Mensagem de party vazia.",
		})
		return
	}

	memberIDs, inParty := w.partyManager().memberCharIDsForChar(senderCharID)
	if !inParty || len(memberIDs) == 0 {
		sess.Send(protocol.TypeChatParty, seq, protocol.ChatParty{
			SenderInGameID: senderInGameID,
			SenderName:     senderName,
			Message:        msg,
			Error:          "Você não está em uma party.",
		})
		return
	}

	out := protocol.ChatParty{
		SenderInGameID: senderInGameID,
		SenderName:     senderName,
		Message:        msg,
	}
	rawZero, _ := protocol.MarshalEnvelope(protocol.TypeChatParty, 0, out)
	for _, cid := range memberIDs {
		ms := w.findSessionByCharID(cid)
		if ms == nil || ms.State() != StateInGame {
			continue
		}
		if ms == sess && seq != 0 {
			ms.Send(protocol.TypeChatParty, seq, out)
		} else if len(rawZero) > 0 {
			ms.SendRaw(rawZero)
		} else {
			ms.Send(protocol.TypeChatParty, 0, out)
		}
	}
}

// handleChatGuild handles cross-channel guild chat (`@`, legacy opcode 224).
// Requires guild membership, stamps sender identity and GuildID server-side,
// and delivers to all online guild members across all channels/maps.
func (w *World) handleChatGuild(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.ChatGuild
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypeChatGuild, seq, protocol.ChatGuild{
			Error: "Requisição de chat de guilda inválida.",
		})
		return
	}

	senderCharID := sess.CharID()
	senderName := sess.CharName()
	if senderCharID <= 0 {
		return
	}

	msg := socialSanitizeChat(req.Message)
	if msg == "" {
		sess.Send(protocol.TypeChatGuild, seq, protocol.ChatGuild{
			SenderCharID: senderCharID,
			SenderName:   senderName,
			Error:        "Mensagem de guilda vazia.",
		})
		return
	}

	g, ok, err := w.store.GetGuildByChar(senderCharID)
	if err != nil || !ok || g == nil {
		sess.Send(protocol.TypeChatGuild, seq, protocol.ChatGuild{
			SenderCharID: senderCharID,
			SenderName:   senderName,
			Message:      msg,
			Error:        "Você não pertence a uma guilda.",
		})
		return
	}

	out := protocol.ChatGuild{
		GuildID:      int64(g.ID),
		SenderCharID: senderCharID,
		SenderName:   senderName,
		Message:      msg,
	}
	rawZero, _ := protocol.MarshalEnvelope(protocol.TypeChatGuild, 0, out)
	// Iterate Go slice (int index — fixes legacy byte i infinite loop in Guild.cs:147).
	for _, m := range g.Members {
		ms := w.findSessionByCharID(m.CharID)
		if ms == nil || ms.State() != StateInGame {
			continue
		}
		if ms == sess && seq != 0 {
			ms.Send(protocol.TypeChatGuild, seq, out)
		} else if len(rawZero) > 0 {
			ms.SendRaw(rawZero)
		} else {
			ms.Send(protocol.TypeChatGuild, 0, out)
		}
	}
}
