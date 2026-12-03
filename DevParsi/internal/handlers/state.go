package handlers

import "sync"

const (
	StateContact      = "contact"
	StateMessage      = "message"
	StateReply        = "reply"
	StateDisplayName  = "display_name"
	StateAdContent    = "ad_content"
	StateAnon         = "anon"
	StateAdminRules   = "admin_rules"
	StateAdminChannel = "admin_channel"
	StateAdminName    = "admin_name"
	StateAdminKey     = "admin_key"
	StateAdminSecret  = "admin_secret"
	StateAdminSearch  = "admin_search"
)

type State struct {
	Kind   string
	PeerID int64
	RefID  int64
}

type States struct {
	mu   sync.RWMutex
	data map[int64]State
}

func NewStates() *States {
	return &States{data: make(map[int64]State)}
}

func (s *States) Set(userID int64, state State) {
	s.mu.Lock()
	s.data[userID] = state
	s.mu.Unlock()
}

func (s *States) Get(userID int64) (State, bool) {
	s.mu.RLock()
	state, ok := s.data[userID]
	s.mu.RUnlock()
	return state, ok
}

func (s *States) Delete(userID int64) {
	s.mu.Lock()
	delete(s.data, userID)
	s.mu.Unlock()
}
