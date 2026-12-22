package world

import (
	"encoding/json"
	"fmt"
	"strings"

	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

func storedQuickslotsToProtocol(list []store.StoredQuickslot) []protocol.QuickslotEntry {
	if len(list) == 0 {
		return nil
	}
	out := make([]protocol.QuickslotEntry, 0, len(list))
	for _, qs := range list {
		out = append(out, protocol.QuickslotEntry{
			Slot: qs.Slot,
			Kind: qs.Kind,
			ID:   qs.TargetID,
		})
	}
	return out
}

func (w *World) loadQuickslotsForChar(charID int) []protocol.QuickslotEntry {
	if w == nil || w.store == nil || charID <= 0 {
		return nil
	}
	stored, err := w.store.ListQuickslots(charID)
	if err != nil || len(stored) == 0 {
		return nil
	}
	return storedQuickslotsToProtocol(stored)
}

func sendQuickslotsError(s *Session, seq int, msg string) {
	if s == nil {
		return
	}
	s.Send(protocol.TypePlayerQuickslotsUpdate, seq, protocol.PlayerQuickslotsUpdateResp{
		OK:         false,
		Quickslots: []protocol.QuickslotEntry{},
		Error:      msg,
	})
}

// handlePlayerSetQuickslot handles `player.set_quickslot` (v1.2.1):
// validates slot (0..3), kind (""|"item"|"skill"), enforces anti-P2W item/Job4 exclusions,
// persists ACID in SQLite character_quickslots, updates MapRoom PlayerEntity.Quickslots,
// and replies unicast with `player.quickslots_update`.
func (w *World) handlePlayerSetQuickslot(s *Session, seq int, raw json.RawMessage) {
	if s == nil {
		return
	}
	var req protocol.PlayerSetQuickslotReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sendQuickslotsError(s, seq, "Pedido de atalho inválido.")
		return
	}

	charID := s.CharID()
	if charID <= 0 {
		sendQuickslotsError(s, seq, "Personagem não está no mundo.")
		return
	}
	if req.Slot < 0 || req.Slot >= protocol.QuickslotMaxSlots {
		sendQuickslotsError(s, seq, store.ErrInvalidQuickslot.Error())
		return
	}

	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if kind != protocol.QuickslotKindEmpty && kind != protocol.QuickslotKindItem && kind != protocol.QuickslotKindSkill {
		sendQuickslotsError(s, seq, store.ErrInvalidQuickslotKind.Error())
		return
	}

	targetID := req.ID
	if kind == protocol.QuickslotKindEmpty || targetID <= 0 {
		kind = protocol.QuickslotKindEmpty
		targetID = 0
	} else {
		switch kind {
		case protocol.QuickslotKindItem:
			if w.gameData != nil && w.gameData.IsExcludedItem(targetID) {
				sendQuickslotsError(s, seq, ErrExcludedP2WItem.Error())
				return
			}
		case protocol.QuickslotKindSkill:
			if w.gameData != nil {
				if sk, ok := w.gameData.GetSkill(targetID); ok && sk != nil {
					if sk.ReqJob > 20 || (sk.ReqJob > 0 && w.gameData.IsExcludedJob(sk.ReqJob)) {
						sendQuickslotsError(s, seq, "skill bloqueada pela política anti-P2W (Job4)")
						return
					}
				}
			}
		}
	}

	if w.store == nil {
		sendQuickslotsError(s, seq, "Armazenamento indisponível.")
		return
	}
	if err := w.store.SetQuickslot(charID, req.Slot, kind, targetID); err != nil {
		sendQuickslotsError(s, seq, fmt.Sprintf("Falha ao salvar atalho: %v", err))
		return
	}

	stored, err := w.store.ListQuickslots(charID)
	if err != nil {
		sendQuickslotsError(s, seq, fmt.Sprintf("Falha ao consultar atalhos: %v", err))
		return
	}
	entries := storedQuickslotsToProtocol(stored)
	if entries == nil {
		entries = []protocol.QuickslotEntry{}
	}

	if room := w.sessionRoom(s); room != nil {
		room.runLocked(func(r *MapRoom) {
			if pe, ok := r.getPlayerBySession(s); ok && pe != nil {
				if len(entries) == 0 {
					pe.Quickslots = nil
				} else {
					cp := make([]protocol.QuickslotEntry, len(entries))
					copy(cp, entries)
					pe.Quickslots = cp
				}
			}
		})
	}

	s.Send(protocol.TypePlayerQuickslotsUpdate, seq, protocol.PlayerQuickslotsUpdateResp{
		OK:         true,
		Quickslots: entries,
	})
}
