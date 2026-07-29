package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"sync"

	"github.com/awnumar/memcall"

	"codeberg.org/emersion/soju/database"
)

type internal struct {
	key []byte

	l     sync.Mutex
	cache map[string]internalCacheEntry
}

type internalCacheEntry struct {
	passwordHash string
	digest       []byte
}

func NewInternal() *Authenticator {
	auth := &internal{}
	if key, err := memcall.Alloc(32); err == nil {
		if err := memcall.Lock(key); err == nil {
			rand.Read(key)
			auth.key = key
			auth.cache = make(map[string]internalCacheEntry)
		} else {
			memcall.Free(key)
		}
	}
	return &Authenticator{
		Plain: auth,
	}
}

func (auth *internal) AuthPlain(ctx context.Context, db database.Database, username, password string) error {
	u, err := db.GetUser(ctx, username)
	if err != nil {
		return newInvalidCredentialsError(fmt.Errorf("user not found: %w", err))
	}

	var digest []byte
	if auth.key != nil {
		h := sha256.New()
		h.Write(auth.key)
		h.Write([]byte(password))
		digest = h.Sum(nil)

		auth.l.Lock()
		entry, ok := auth.cache[username]
		auth.l.Unlock()
		if ok && entry.passwordHash == u.Password && subtle.ConstantTimeCompare(entry.digest, digest) == 1 {
			return nil
		}
	}

	upgraded, err := u.CheckPassword(password)
	if err != nil {
		return newInvalidCredentialsError(err)
	}

	if upgraded {
		if err := db.StoreUser(ctx, u); err != nil {
			return err
		}
	}

	if digest != nil {
		auth.l.Lock()
		auth.cache[username] = internalCacheEntry{
			passwordHash: u.Password,
			digest:       digest,
		}
		auth.l.Unlock()
	}

	return nil
}
