package service

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"math/big"
	"sync"
	"time"
)

const (
	BrowserLoginTTL    = 5 * time.Minute
	BrowserLoginPrefix = "login_"
	BrowserLinkPrefix  = "link_"
	maxBrowserLogins   = 4096
)

// BrowserLogins is shared by the HTTP server and the single Telegram long poller.
// A restart invalidates outstanding challenges. No bearer credentials are stored.
type BrowserLogins struct {
	mu       sync.Mutex
	requests map[string]*browserLogin
	now      func() time.Time
}

type browserLogin struct {
	// Zero identifies a sign-in. A link belongs exclusively to this authenticated
	// Linglow user, who must also confirm the Telegram identity in their browser.
	linkUserID int64
	expires    time.Time
	code       string
	telegramID int64
	username   string
	status     string
}

func NewBrowserLogins() *BrowserLogins {
	return &BrowserLogins{requests: make(map[string]*browserLogin), now: time.Now}
}

// Only the public identifier travels to Telegram. Knowledge of the deep link,
// the callback data or the short comparison number cannot redeem the login.
func browserLoginID(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (s *BrowserLogins) Start() (id, secret, code string, ok bool) {
	return s.start(0)
}

func (s *BrowserLogins) StartLink(userID int64) (id, secret, code string, ok bool) {
	if userID <= 0 {
		return "", "", "", false
	}
	return s.start(userID)
}

func (s *BrowserLogins) start(linkUserID int64) (id, secret, code string, ok bool) {
	var token [32]byte
	if _, err := rand.Read(token[:]); err != nil {
		return "", "", "", false
	}
	number, err := rand.Int(rand.Reader, big.NewInt(10000))
	if err != nil {
		return "", "", "", false
	}
	secret = base64.RawURLEncoding.EncodeToString(token[:])
	id = browserLoginID(secret)
	code = fmt.Sprintf("%04d", number.Int64())

	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for key, request := range s.requests {
		if !now.Before(request.expires) {
			delete(s.requests, key)
		}
	}
	if len(s.requests) >= maxBrowserLogins {
		return "", "", "", false
	}
	s.requests[id] = &browserLogin{linkUserID: linkUserID, code: code, expires: now.Add(BrowserLoginTTL), status: "pending"}
	return id, secret, code, true
}

// active must be called under the lock.
func (s *BrowserLogins) active(id string) *browserLogin {
	request := s.requests[id]
	if request != nil && !s.now().Before(request.expires) {
		delete(s.requests, id)
		return nil
	}
	return request
}

// Check the Telegram link or callback prefix against the server's own purpose.
func (s *BrowserLogins) pending(id string, link bool) *browserLogin {
	request := s.active(id)
	if request == nil || request.status != "pending" || link != (request.linkUserID > 0) {
		return nil
	}
	return request
}

// Open binds the request to the first private chat. A second /start from
// that same account can safely show the prompt again after a delivery error.
func (s *BrowserLogins) Open(id string, telegramID int64) (string, bool) {
	return s.open(id, telegramID, false)
}

func (s *BrowserLogins) OpenLink(id string, telegramID int64) (string, bool) {
	return s.open(id, telegramID, true)
}

func (s *BrowserLogins) open(id string, telegramID int64, link bool) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	request := s.pending(id, link)
	if telegramID <= 0 || request == nil || (request.telegramID != 0 && request.telegramID != telegramID) {
		return "", false
	}
	request.telegramID = telegramID
	return request.code, true
}

func (s *BrowserLogins) Decide(id string, telegramID int64, username string, approve bool) bool {
	return s.decide(id, telegramID, username, approve, false)
}

func (s *BrowserLogins) DecideLink(id string, telegramID int64, username string, approve bool) bool {
	return s.decide(id, telegramID, username, approve, true)
}

func (s *BrowserLogins) decide(id string, telegramID int64, username string, approve, link bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	request := s.pending(id, link)
	if telegramID <= 0 || request == nil || request.telegramID != telegramID {
		return false
	}
	if approve {
		request.status = "approved"
		request.username = username
	} else {
		request.status = "cancelled"
	}
	return true
}

// Poll atomically consumes a terminal result before the browser obtains tokens.
// An abandoned browser can revoke even an approved but unclaimed request.
func (s *BrowserLogins) Poll(secret string, cancel bool) (status string, telegramID int64, username string) {
	return s.poll(secret, 0, 0, cancel)
}

// PollLink requires a separate round trip to preview the approved identity
// before a matching confirmation can consume it. Never trust a client-supplied
// Telegram ID as the identity being linked.
func (s *BrowserLogins) PollLink(secret string, userID, confirmID int64, cancel bool) (status string, telegramID int64, username string) {
	if userID <= 0 {
		return "expired", 0, ""
	}
	return s.poll(secret, userID, confirmID, cancel)
}

func (s *BrowserLogins) poll(secret string, linkUserID, confirmID int64, cancel bool) (status string, telegramID int64, username string) {
	id := browserLoginID(secret)
	s.mu.Lock()
	defer s.mu.Unlock()
	request := s.active(id)
	if request == nil || request.linkUserID != linkUserID {
		return "expired", 0, ""
	}
	if cancel || request.status == "cancelled" {
		delete(s.requests, id)
		return "cancelled", 0, ""
	}
	switch request.status {
	case "pending":
		return "pending", 0, ""
	case "approved":
		if linkUserID > 0 {
			request.status = "confirm"
			return "confirm", request.telegramID, request.username
		}
	case "confirm":
		if confirmID != request.telegramID {
			return "confirm", request.telegramID, request.username
		}
	default:
		return "expired", 0, ""
	}
	delete(s.requests, id)
	return "approved", request.telegramID, request.username
}
