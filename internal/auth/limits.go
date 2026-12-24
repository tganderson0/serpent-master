package auth

import (
	"net"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

type clientLimit struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

type authLimits struct {
	mu        sync.Mutex
	clients   map[string]clientLimit
	nextSweep time.Time
	work      chan struct{}
}

func (l *authLimits) allowClient(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	if now.After(l.nextSweep) {
		for key, client := range l.clients {
			if now.Sub(client.lastSeen) > 15*time.Minute {
				delete(l.clients, key)
			}
		}
		l.nextSweep = now.Add(time.Minute)
	}

	client, exists := l.clients[host]
	if !exists {
		if len(l.clients) >= 4096 {
			return false
		}
		client.limiter = rate.NewLimiter(rate.Every(10*time.Second), 10)
	}
	client.lastSeen = now
	l.clients[host] = client
	return client.limiter.AllowN(now, 1)
}
