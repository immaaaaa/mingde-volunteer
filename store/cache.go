package store

import (
	"context"
	"fmt"
)

// InvalidateCaches discards account, settings and storage clients after a database restore.
// Callers must keep application requests quiescent until the restore is complete.
func (s *Store) InvalidateCaches(ctx context.Context) {
	s.userCache.Clear(ctx)
	s.userSettingCache.Clear(ctx)
	s.instanceSettingCache.Clear(ctx)
	s.storageDriverMu.Lock()
	s.storageDriverGeneration++
	s.storageDriverCache = nil
	s.storageDriverMu.Unlock()
}

func getUserSettingCacheKey(userID int32, key string) string {
	return fmt.Sprintf("%d-%s", userID, key)
}
