package ratelimit

import (
	"sync"
	"time"
)

const loginWindow = 5 * time.Minute
const maxLoginFailures = 5

type loginAttempts struct {
	mu       sync.Mutex
	failures []time.Time
	users    int
	expires  time.Time
}

// Login limits credential checks by IP, serializing checks for the same IP.
type Login struct {
	mu        sync.Mutex
	attempts  map[string]*loginAttempts
	nextSweep time.Time
}

// Check reports whether verify ran. A verification error does not count as a failure.
func (l *Login) Check(ip string, verify func() (bool, error)) (bool, error) {
	l.mu.Lock()
	now := time.Now()
	if l.attempts == nil {
		l.attempts = make(map[string]*loginAttempts)
	}
	if !now.Before(l.nextSweep) {
		for key, entry := range l.attempts {
			if entry.users == 0 && !now.Before(entry.expires) {
				delete(l.attempts, key)
			}
		}
		l.nextSweep = now.Add(loginWindow)
	}
	entry := l.attempts[ip]
	if entry == nil {
		entry = new(loginAttempts)
		l.attempts[ip] = entry
	}
	entry.users++
	l.mu.Unlock()

	entry.mu.Lock()
	defer func() {
		entry.mu.Unlock()
		l.mu.Lock()
		entry.users--
		entry.expires = time.Now().Add(loginWindow)
		l.mu.Unlock()
	}()

	cutoff := time.Now().Add(-loginWindow)
	for len(entry.failures) > 0 && !entry.failures[0].After(cutoff) {
		entry.failures = entry.failures[1:]
	}
	if len(entry.failures) >= maxLoginFailures {
		return false, nil
	}
	success, err := verify()
	if err == nil {
		if success {
			entry.failures = nil
		} else {
			entry.failures = append(entry.failures, time.Now())
		}
	}
	return true, err
}
