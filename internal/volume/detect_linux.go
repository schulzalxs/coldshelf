package volume

import (
	"context"
	"os/exec"
)

func volumeUUID(ctx context.Context, root string) string {
	data, err := exec.CommandContext(ctx, "/usr/bin/findmnt", "--noheadings", "--raw", "--output", "UUID", "--target", root).Output()
	if err != nil {
		return ""
	}
	return string(data)
}
