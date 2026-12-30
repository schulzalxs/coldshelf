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

// SerialTags records a Linux single-disk identifier when available. VM shares,
// storage pools and containers without tools require manual identification.
func SerialTags(ctx context.Context, root string, tags []string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	current := diskSerial(ctx, root)
	var saved string
	for _, t := range tags {
		if strings.HasPrefix(t, "serial:") {
			value := strings.TrimSpace(strings.TrimPrefix(t, "serial:"))
			if value == "" || saved != "" {
				return nil, fmt.Errorf("specify one disk serial")
			}
			saved = value
		}
	}
	if current != "" && saved != "" && !strings.EqualFold(current, saved) {
		return nil, fmt.Errorf("different disk serial detected")
	}
	if current != "" && saved == "" {
		tags = append(tags, "serial:"+current)
	}
	return tags, nil
}
