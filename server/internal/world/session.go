package world

import (
	"log"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = 25 * time.Second
	maxMessageSize = 64 * 1024
)

// SessionState represents the explicit lifecycle state of a client session.
type SessionState int

const (
	StateUnauth SessionState = iota
	StateLobby
	StateInGame
)

func (st SessionState) String() string {
	switch st {
	case StateUnauth:
		return "unauth"
	case StateLobby:
		return "lobby"
	case StateInGame:
		return "in_game"
	default:
		return "unknown"
	}
}

// Session represents a single connected WebSocket client.
type Session struct {
	id     int64
	conn   *websocket.Conn
	sendCh chan []byte
	done   chan struct{}
	once   sync.Once

	mu               sync.RWMutex
	remoteIP         string
	state            SessionState
	account          *store.Account
	worldID          int
	channelID        int
	selectedCharName string
	pendingTicket    string
	charID           int
	charName         string
	inGameID         int
	currentMapID     int
	instanceKey      string
	options          protocol.PlayerOptions
}

func newSession(id int64, conn *websocket.Conn) *Session {
	return &Session{
		id:      id,
		conn:    conn,
		sendCh:  make(chan []byte, 256),
		done:    make(chan struct{}),
		state:   StateUnauth,
		options: protocol.PlayerOptions{BgmLevel: 5, SfxLevel: 5},
	}
}

// Send marshals and enqueues an envelope for delivery to this client.
func (s *Session) Send(msgType string, seq int, payload any) {
	raw, err := protocol.MarshalEnvelope(msgType, seq, payload)
	if err != nil {
		log.Printf("[session %d] marshal %s error: %v", s.id, msgType, err)
		return
	}
	s.SendRaw(raw)
}

// SendRaw enqueues an already-marshaled immutable JSON frame for delivery to this client.
// Used by broadcast fan-out to serialize once (O(1)) instead of per recipient (O(N)).
func (s *Session) SendRaw(raw []byte) {
	if s == nil || len(raw) == 0 {
		return
	}
	select {
	case <-s.done:
		return
	default:
	}
	select {
	case s.sendCh <- raw:
	case <-s.done:
	default:
		log.Printf("[session %d] outbound queue full, dropping frame (%d bytes)", s.id, len(raw))
	}
}

func (s *Session) Close() {
	s.once.Do(func() {
		close(s.done)
		if s.conn != nil {
			_ = s.conn.Close()
		}
	})
}

func (s *Session) writeLoop() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		s.Close()
	}()

	for {
		select {
		case msg := <-s.sendCh:
			_ = s.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := s.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = s.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := s.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		case <-s.done:
			return
		}
	}
}

func (s *Session) RemoteIP() string {
	if s == nil {
		return ""
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.remoteIP
}

func (s *Session) SetRemoteIP(ip string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.remoteIP = ip
}

func (s *Session) State() SessionState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state
}

func (s *Session) SetState(st SessionState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state = st
}

func (s *Session) Account() *store.Account {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.account == nil {
		return nil
	}
	cp := *s.account
	return &cp
}

func (s *Session) SetAccount(acc *store.Account) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if acc == nil {
		s.account = nil
		return
	}
	cp := *acc
	s.account = &cp
}

func (s *Session) Channel() (int, int) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.worldID, s.channelID
}

func (s *Session) SetChannel(worldID, channelID int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.worldID = worldID
	s.channelID = channelID
}

// TakeChannel atomically returns and clears the session's selected (worldID, channelID).
func (s *Session) TakeChannel() (int, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	wID, chID := s.worldID, s.channelID
	s.worldID = 0
	s.channelID = 0
	return wID, chID
}

func (s *Session) SelectedChar() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.selectedCharName
}

func (s *Session) SetSelectedChar(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.selectedCharName = name
}

func (s *Session) SetPendingTicket(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pendingTicket = token
}

// TakePendingTicket atomically retrieves and clears the session's pending one-time ticket.
func (s *Session) TakePendingTicket() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	tok := s.pendingTicket
	s.pendingTicket = ""
	return tok
}

func (s *Session) CharID() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.charID
}

func (s *Session) InGameID() int {
	if s == nil {
		return 0
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.inGameID
}

func (s *Session) CharName() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.charName
}

func (s *Session) SetCharIdentity(charID int, charName string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.charID = charID
	s.charName = charName
}

func (s *Session) InstanceKey() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.instanceKey
}

func (s *Session) SetInstanceKey(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.instanceKey = key
}

func (s *Session) InGameState() (inGameID, mapID int) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.inGameID, s.currentMapID
}

func (s *Session) InGameLocation() (inGameID, mapID int, instanceKey string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.inGameID, s.currentMapID, s.instanceKey
}

func (s *Session) Options() protocol.PlayerOptions {
	if s == nil {
		return protocol.PlayerOptions{BgmLevel: 5, SfxLevel: 5}
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.options
}

func (s *Session) SetOptions(opts protocol.PlayerOptions) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.options = opts
	s.mu.Unlock()
}

// InGameDispatchInfo reads session state and in-game room routing keys under a single RLock.
func (s *Session) InGameDispatchInfo() (st SessionState, inGameID, mapID int, instanceKey string) {
	s.mu.RLock()
	st = s.state
	inGameID = s.inGameID
	mapID = s.currentMapID
	instanceKey = s.instanceKey
	s.mu.RUnlock()
	return st, inGameID, mapID, instanceKey
}

func (s *Session) SetInGameState(inGameID, mapID int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inGameID = inGameID
	s.currentMapID = mapID
	s.instanceKey = ""
}

func (s *Session) SetInGameLocation(inGameID, mapID int, instanceKey string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inGameID = inGameID
	s.currentMapID = mapID
	s.instanceKey = instanceKey
}

// TakeInGameState atomically returns and clears (inGameID, currentMapID, instanceKey), preventing
// concurrent detach races between disconnect cleanup and World.Close().
func (s *Session) TakeInGameState() (inGameID, mapID int) {
	inGameID, mapID, _ = s.TakeInGameLocation()
	return inGameID, mapID
}

// TakeInGameLocation atomically returns and clears (inGameID, currentMapID, instanceKey).
func (s *Session) TakeInGameLocation() (inGameID, mapID int, instanceKey string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	inGameID = s.inGameID
	mapID = s.currentMapID
	instanceKey = s.instanceKey
	s.inGameID = 0
	s.currentMapID = 0
	s.instanceKey = ""
	return inGameID, mapID, instanceKey
}
