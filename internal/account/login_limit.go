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
	// 記憶體中最多保留的紀錄數
	loginMaxRecords = 10000
)

// LoginLimitError 表示失敗次數過多，RetryAfter 之後才能再試
type LoginLimitError struct{ RetryAfter time.Duration }

func (e *LoginLimitError) Error() string {
	return fmt.Sprintf("too many login attempts; retry in %s", e.RetryAfter)
}

type loginKey struct{ source, userID string } // userID 為空字串時代表整個來源

type loginRecord struct {
	count int
	reset time.Time
}

// loginLimiter 在記憶體中計算登入失敗次數，重新啟動後歸零
type loginLimiter struct {
	mu      sync.Mutex
	records map[loginKey]loginRecord
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{records: make(map[loginKey]loginRecord)}
}

func loginKeys(userID, ip string) (pair, source loginKey) {
	if address, err := netip.ParseAddr(ip); err == nil {
		address = address.Unmap().WithZone("")
		ip = address.String()
		if address.Is6() {
			// 一位使用者通常擁有整個 /64 網段
			prefix, _ := address.Prefix(64)
			ip = prefix.String()
		}
	}
	// 資料庫比對帳號時不分大小寫，也可能忽略結尾空白
	name := strings.ToLower(strings.TrimSpace(userID))
	return loginKey{ip, "account:" + name}, loginKey{source: ip}
}

// reserve 在比對密碼之前先計入一次，避免同時送出的請求超過上限
func (l *loginLimiter) reserve(userID, ip string, now time.Time) error {
	pair, source := loginKeys(userID, ip)
	l.mu.Lock()
	defer l.mu.Unlock()

	var wait time.Duration
	for key, limit := range map[loginKey]int{pair: loginAccountLimit, source: loginSourceLimit} {
		if record := l.records[key]; now.Before(record.reset) && record.count >= limit {
			wait = max(wait, record.reset.Sub(now))
		}
	}
	if wait > 0 {
		return &LoginLimitError{RetryAfter: wait}
	}
	for _, key := range []loginKey{pair, source} {
		record, exists := l.records[key]
		if !exists && len(l.records) >= loginMaxRecords {
			l.makeRoom(now)
		}
		if !now.Before(record.reset) {
			record = loginRecord{reset: now.Add(loginWindow)}
		}
		record.count++
		l.records[key] = record
	}
	return nil
}

// makeRoom 清除過期的紀錄；都沒過期時，捨棄最快到期的一筆
func (l *loginLimiter) makeRoom(now time.Time) {
	var oldest loginKey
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
	if len(l.records) >= loginMaxRecords {
		delete(l.records, oldest)
	}
}

// release 取消這次預先計入的次數。密碼正確時 clear 為 true，這個帳號的失敗次數也歸零。
func (l *loginLimiter) release(userID, ip string, clear bool) {
	pair, source := loginKeys(userID, ip)
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, key := range []loginKey{pair, source} {
		record, exists := l.records[key]
		if !exists {
			continue
		}
		record.count--
		if record.count <= 0 || clear && key == pair {
			delete(l.records, key)
			continue
		}
		l.records[key] = record
	}
}
