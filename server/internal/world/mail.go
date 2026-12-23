package world

import (
	"encoding/json"
	"fmt"
	"strings"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

func mailMessageToProto(m store.MailMessage) protocol.MailMessageState {
	var itemState *protocol.ItemInstanceState
	if m.Item != nil {
		st := storeItemToProto(*m.Item)
		itemState = &st
	}
	var createdUnix int64
	if !m.CreatedAt.IsZero() {
		createdUnix = m.CreatedAt.Unix()
	}
	return protocol.MailMessageState{
		MailID:          m.ID,
		SenderCharID:    m.SenderCharID,
		SenderName:      m.SenderName,
		RecipientCharID: m.RecipientCharID,
		Subject:         m.Subject,
		Body:            m.Body,
		ZedAmount:       m.ZedAmount,
		Item:            itemState,
		IsRead:          m.IsRead,
		IsClaimed:       m.IsClaimed,
		CreatedAt:       createdUnix,
	}
}

func mailPageToProtoMessages(page *store.MailListPage) ([]protocol.MailMessageState, int) {
	if page == nil {
		return []protocol.MailMessageState{}, 0
	}
	msgs := make([]protocol.MailMessageState, 0, len(page.Messages))
	for _, m := range page.Messages {
		msgs = append(msgs, mailMessageToProto(m))
	}
	return msgs, page.Unread
}

func sendMailError(s *Session, seq int, msg string) {
	s.Send(protocol.TypeMailState, seq, protocol.MailStateResp{
		OK:          false,
		Event:       "error",
		Messages:    []protocol.MailMessageState{},
		UnreadCount: 0,
		Error:       msg,
	})
}

func (w *World) pushMailNotification(targetCharID int, event string) {
	if targetCharID <= 0 {
		return
	}
	targetSess := w.findSessionByCharID(targetCharID)
	if targetSess == nil {
		return
	}
	page, err := w.store.MailList(targetCharID, 1, store.MailDefaultPageSize)
	if err != nil {
		return
	}
	msgs, unread := mailPageToProtoMessages(page)
	targetSess.Send(protocol.TypeMailState, 0, protocol.MailStateResp{
		OK:          true,
		Event:       event,
		Messages:    msgs,
		UnreadCount: unread,
	})
}

// handleMailList handles `mail.list`: returns paginated inbox messages and unread count.
func (w *World) handleMailList(s *Session, seq int, payload json.RawMessage) {
	var req protocol.MailListReq
	if len(payload) > 0 {
		_ = json.Unmarshal(payload, &req)
	}
	charID := s.CharID()
	if charID <= 0 {
		sendMailError(s, seq, ErrPlayerNotInRoom.Error())
		return
	}

	page, err := w.store.MailList(charID, req.Page, req.PageSize)
	if err != nil {
		sendMailError(s, seq, err.Error())
		return
	}
	msgs, unread := mailPageToProtoMessages(page)
	s.Send(protocol.TypeMailState, seq, protocol.MailStateResp{
		OK:          true,
		Event:       "list",
		Messages:    msgs,
		UnreadCount: unread,
	})
}

// handleMailSend handles `mail.send`: supports offline delivery by global name, validates anti-P2W
// and trade escrow on attachments, debits Zed/removes item ACID, and notifies online recipients.
func (w *World) handleMailSend(s *Session, seq int, payload json.RawMessage) {
	var req protocol.MailSendReq
	if err := json.Unmarshal(payload, &req); err != nil {
		sendMailError(s, seq, "Pedido de envio de correio inválido.")
		return
	}
	charID := s.CharID()
	if charID <= 0 {
		sendMailError(s, seq, ErrPlayerNotInRoom.Error())
		return
	}
	toName := strings.TrimSpace(req.ToName)
	if toName == "" {
		sendMailError(s, seq, store.ErrCharNotFound.Error())
		return
	}
	if req.ZedAmount < 0 || req.ZedAmount > store.MaxZed || req.ItemCount < 0 {
		sendMailError(s, seq, store.ErrInvalidAmount.Error())
		return
	}
	if targetSess := w.findSessionByCharName(toName); targetSess != nil && targetSess != s && targetSess.Options().RefuseMail {
		sendMailError(s, seq, fmt.Sprintf("O jogador %s está recusando mensagens.", targetSess.CharName()))
		return
	}

	hasAttachment := req.ZedAmount > 0 || req.ItemUID > 0
	if hasAttachment {
		tm := w.tradeManager()
		if tm.IsCharTrading(charID) || (req.ItemUID > 0 && tm.IsItemLocked(charID, req.ItemUID)) {
			sendMailError(s, seq, errItemInTradeEscrow.Error())
			return
		}
		w.flushSessionCharToStore(s)
	}

	attachCount := req.ItemCount
	if req.ItemUID > 0 {
		ch, ok := w.store.GetCharacter(charID)
		if !ok {
			sendMailError(s, seq, store.ErrCharNotFound.Error())
			return
		}
		idx, found := findCharItemIndex(ch, req.ItemUID, 0, 0)
		if !found {
			sendMailError(s, seq, store.ErrItemNotFound.Error())
			return
		}
		item := ch.Items[idx]
		if item.Container == data.ContainerCashForbidden {
			sendMailError(s, seq, errContainerForbidden.Error())
			return
		}
		if item.Container == store.ContainerEquipped {
			sendMailError(s, seq, "desequipe o item antes de enviá-lo por correio")
			return
		}
		if w.gameData != nil && w.gameData.IsExcludedItem(item.ItemID) {
			sendMailError(s, seq, ErrExcludedP2WItem.Error())
			return
		}
		if attachCount <= 0 {
			attachCount = item.Count
		}
		if attachCount > item.Count {
			sendMailError(s, seq, store.ErrInvalidAmount.Error())
			return
		}
	}

	sent, err := w.store.MailSend(charID, toName, req.Subject, req.Body, req.ZedAmount, req.ItemUID, attachCount)
	if err != nil {
		sendMailError(s, seq, err.Error())
		return
	}

	var invResp *protocol.InventoryUpdateResp
	if hasAttachment {
		invResp = w.reloadCharIntoRoom(s, "mail_send")
	}

	var unread int
	if senderInbox, err := w.store.MailList(charID, 1, store.MailDefaultPageSize); err == nil {
		unread = senderInbox.Unread
	}
	s.Send(protocol.TypeMailState, seq, protocol.MailStateResp{
		OK:          true,
		Event:       "sent",
		Messages:    []protocol.MailMessageState{mailMessageToProto(*sent)},
		UnreadCount: unread,
	})
	if invResp != nil {
		s.Send(protocol.TypeInventoryUpdate, 0, *invResp)
	}

	// Real-time push if recipient is currently online; offline recipients see it on next mail.list.
	w.pushMailNotification(sent.RecipientCharID, "received")
}

// handleMailRead handles `mail.read`: marks the specified mail as read and returns updated inbox state.
func (w *World) handleMailRead(s *Session, seq int, payload json.RawMessage) {
	var req protocol.MailReadReq
	if err := json.Unmarshal(payload, &req); err != nil {
		sendMailError(s, seq, "Pedido de leitura de correio inválido.")
		return
	}
	charID := s.CharID()
	if charID <= 0 {
		sendMailError(s, seq, ErrPlayerNotInRoom.Error())
		return
	}

	if err := w.store.MailMarkRead(charID, req.MailID); err != nil {
		sendMailError(s, seq, err.Error())
		return
	}

	page, err := w.store.MailList(charID, 1, store.MailDefaultPageSize)
	if err != nil {
		sendMailError(s, seq, err.Error())
		return
	}
	msgs, unread := mailPageToProtoMessages(page)
	s.Send(protocol.TypeMailState, seq, protocol.MailStateResp{
		OK:          true,
		Event:       "read",
		Messages:    msgs,
		UnreadCount: unread,
	})
}

// handleMailClaim handles `mail.claim`: delivers Zed and/or item attachment strictly once (anti-dupe ACID),
// reloads recipient inventory, and sends `mail.state` + `inventory.update`.
func (w *World) handleMailClaim(s *Session, seq int, payload json.RawMessage) {
	var req protocol.MailClaimReq
	if err := json.Unmarshal(payload, &req); err != nil {
		sendMailError(s, seq, "Pedido de resgate de correio inválido.")
		return
	}
	charID := s.CharID()
	if charID <= 0 {
		sendMailError(s, seq, ErrPlayerNotInRoom.Error())
		return
	}
	if w.tradeManager().IsCharTrading(charID) {
		sendMailError(s, seq, errItemInTradeEscrow.Error())
		return
	}

	w.flushSessionCharToStore(s)

	if _, err := w.store.MailClaim(charID, req.MailID); err != nil {
		sendMailError(s, seq, err.Error())
		return
	}

	invResp := w.reloadCharIntoRoom(s, "mail_claim")
	page, err := w.store.MailList(charID, 1, store.MailDefaultPageSize)
	if err != nil {
		sendMailError(s, seq, err.Error())
		return
	}
	msgs, unread := mailPageToProtoMessages(page)
	s.Send(protocol.TypeMailState, seq, protocol.MailStateResp{
		OK:          true,
		Event:       "claimed",
		Messages:    msgs,
		UnreadCount: unread,
	})
	if invResp != nil {
		s.Send(protocol.TypeInventoryUpdate, 0, *invResp)
	}
}

// handleMailDelete handles `mail.delete`: removes a mail message, refusing deletion when an
// attachment has not been claimed yet (ErrMailUnclaimedAttachment).
func (w *World) handleMailDelete(s *Session, seq int, payload json.RawMessage) {
	var req protocol.MailDeleteReq
	if err := json.Unmarshal(payload, &req); err != nil {
		sendMailError(s, seq, "Pedido de exclusão de correio inválido.")
		return
	}
	charID := s.CharID()
	if charID <= 0 {
		sendMailError(s, seq, ErrPlayerNotInRoom.Error())
		return
	}

	if err := w.store.MailDelete(charID, req.MailID); err != nil {
		sendMailError(s, seq, err.Error())
		return
	}

	page, err := w.store.MailList(charID, 1, store.MailDefaultPageSize)
	if err != nil {
		sendMailError(s, seq, err.Error())
		return
	}
	msgs, unread := mailPageToProtoMessages(page)
	s.Send(protocol.TypeMailState, seq, protocol.MailStateResp{
		OK:          true,
		Event:       "deleted",
		Messages:    msgs,
		UnreadCount: unread,
	})
}
