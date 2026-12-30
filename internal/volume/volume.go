// Package volume recognises a mounted filesystem without writing markers to it.
package volume

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
)

const prefix = "volume:"

var uuid = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

// Detect returns an empty fingerprint for unsupported volumes. Device names,
// paths, labels and short FAT serial numbers are not reliable identifiers.
func Detect(ctx context.Context, root string) string {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	return fingerprint(volumeUUID(ctx, root))
}

func fingerprint(value string) string {
	v := strings.ToLower(strings.TrimSpace(value))
	if !uuid.MatchString(v) || v == "00000000-0000-0000-0000-000000000000" {
		return ""
	}
	return prefix + v
}

// Check protects previously identified drives. Leave legacy and imported
// catalogs with an unknown fingerprint format usable without auto-binding.
func Check(saved, current string) error {
	if !strings.HasPrefix(saved, prefix) {
		return nil
	}
	if current == "" {
		return fmt.Errorf("cannot confirm the filesystem UUID for this rescan (%s)", saved)
	}
	if saved != current {
		return fmt.Errorf("different volume mounted (expected %s, found %s). Check the path or create a separate catalog entry", saved, current)
	}
	return nil
}
