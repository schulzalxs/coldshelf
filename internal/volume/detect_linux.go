package volume

import (
	"context"
	"os/exec"
	"strings"
)

func volumeUUID(ctx context.Context, root string) string {
	data, err := exec.CommandContext(ctx, "/usr/bin/findmnt", "--noheadings", "--raw", "--output", "UUID", "--target", root).Output()
	if err != nil {
		return ""
	}
	return string(data)
}

func diskSerial(ctx context.Context, root string) string {
	device, err := exec.CommandContext(ctx, "/usr/bin/findmnt", "-nro", "SOURCE", "-T", root).Output()
	if err != nil {
		return ""
	}
	source, _, _ := strings.Cut(strings.TrimSpace(string(device)), "[")
	if !strings.HasPrefix(source, "/dev/") {
		return ""
	}
	data, err := exec.CommandContext(ctx, "/usr/bin/lsblk", "-snro", "TYPE,SERIAL", "--", source).Output()
	if err != nil {
		return ""
	}
	var serial string
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		kind, value, _ := strings.Cut(line, " ")
		switch kind {
		case "part":
		case "disk":
			if serial != "" {
				return ""
			}
			serial = strings.TrimSpace(value)
		default:
			return ""
		}
	}
	return serial
}
