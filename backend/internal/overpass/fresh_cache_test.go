package overpass

import (
	"context"
	"testing"
)

func TestFreshOSMContextDisablesConfiguredQueryCache(t *testing.T) {
	t.Setenv("OSM_CACHE_DIR", t.TempDir())
	ctx := context.WithValue(context.Background(), freshOSMDataKey{}, true)
	if path := queryCacheFile(ctx, "query"); path != "" {
		t.Fatalf("fresh query cache path=%q, want disabled", path)
	}
}
