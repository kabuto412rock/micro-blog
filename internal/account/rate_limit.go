package account

import (
	"fmt"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const (
	loginWindow = 15 * time.Minute
	// 同一來源對同一帳號的失敗次數。只計算同一來源，避免他人故意輸錯密碼來鎖住帳號。
	loginAccountLimit = 5
	// 同一來源對所有帳號的失敗次數，防止用同一組密碼嘗試許多帳號
	loginSourceLimit = 30

	// 每次註冊都會寄信並計算密碼雜湊，所以不論成功或失敗都計入
	registrationWindow = time.Hour
	registrationLimit  = 5

	// 記憶體中最多保留的紀錄數
	limiterMaxRecords = 10000
)

// RateLimitError 表示次數過多，RetryAfter 之後才能再試
type RateLimitError struct{ RetryAfter time.Duration }

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("too many attempts; retry in %s", e.RetryAfter)
}

// limitKey 的 subject 區分用途，例如整個來源的登入、對單一帳號的登入，或註冊
type limitKey struct{ source, subject string }

type limitRule struct {
	key    limitKey
	max    int
	window time.Duration
}

type limitRecord struct {
	count int
	reset time.Time
}

// rateLimiter 在記憶體中計算次數，重新啟動後歸零
type rateLimiter struct {
	mu      sync.Mutex
	records map[limitKey]limitRecord
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{records: make(map[limitKey]limitRecord)}
}

// limitSource 將來源 IP 轉成計算次數的單位
func limitSource(ip string) string {
	address, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	address = address.Unmap().WithZone("")
	if address.Is6() {
		// 一位使用者通常擁有整個 /64 網段
		prefix, _ := address.Prefix(64)
		return prefix.String()
	}
	return address.String()
}

func loginRules(userID, ip string) (account, source limitRule) {
	from := limitSource(ip)
	// 資料庫比對帳號時不分大小寫，也可能忽略結尾空白
	name := strings.ToLower(strings.TrimSpace(userID))
	return limitRule{limitKey{from, "login:" + name}, loginAccountLimit, loginWindow},
		limitRule{limitKey{from, "login"}, loginSourceLimit, loginWindow}
}

func registrationRule(ip string) limitRule {
	return limitRule{limitKey{limitSource(ip), "register"}, registrationLimit, registrationWindow}
}

// reserve 在執行動作之前先計入一次，避免同時送出的請求超過上限。任何一項超過時都不計入。
func (l *rateLimiter) reserve(now time.Time, rules ...limitRule) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	var wait time.Duration
	for _, rule := range rules {
		if record := l.records[rule.key]; now.Before(record.reset) && record.count >= rule.max {
			wait = max(wait, record.reset.Sub(now))
		}
	}
	if wait > 0 {
		return &RateLimitError{RetryAfter: wait}
	}
	for _, rule := range rules {
		record, exists := l.records[rule.key]
		if !exists && len(l.records) >= limiterMaxRecords {
			l.makeRoom(now)
		}
		if !now.Before(record.reset) {
			record = limitRecord{reset: now.Add(rule.window)}
		}
		record.count++
		l.records[rule.key] = record
	}
	return nil
}

// makeRoom 清除過期的紀錄；都沒過期時，捨棄最快到期的一筆
func (l *rateLimiter) makeRoom(now time.Time) {
	var oldest limitKey
	var oldestReset time.Time
	for key, record := range l.records {
		if !now.Before(record.reset) {
			delete(l.records, key)
			continue
		}
		if oldestReset.IsZero() || record.reset.Before(oldestReset) {
			oldest, oldestReset = key, record.reset
		}
	}
	if len(l.records) >= limiterMaxRecords {
		delete(l.records, oldest)
	}
}

// release 取消預先計入的一次
func (l *rateLimiter) release(rules ...limitRule) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, rule := range rules {
		record, exists := l.records[rule.key]
		if !exists {
			continue
		}
		record.count--
		if record.count <= 0 {
			delete(l.records, rule.key)
			continue
		}
		l.records[rule.key] = record
	}
}

// clear 將次數歸零
func (l *rateLimiter) clear(rule limitRule) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.records, rule.key)
}
