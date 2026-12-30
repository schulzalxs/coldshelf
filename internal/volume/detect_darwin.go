package volume

import (
	"bytes"
	"context"
	"os/exec"
	"syscall"
)

func volumeUUID(ctx context.Context, root string) string {
	var fs syscall.Statfs_t
	if syscall.Statfs(root, &fs) != nil {
		return ""
	}
	// A scan can start many directories below the volume mount.
	var mount []byte
	for _, c := range fs.Mntonname {
		if c == 0 {
			break
		}
		mount = append(mount, byte(c))
	}
	if len(mount) == 0 || mount[0] != '/' {
		return ""
	}
	info, err := exec.CommandContext(ctx, "/usr/sbin/diskutil", "info", "-plist", string(mount)).Output()
	if err != nil {
		return ""
	}
	extract := exec.CommandContext(ctx, "/usr/bin/plutil", "-extract", "VolumeUUID", "raw", "-")
	extract.Stdin = bytes.NewReader(info)
	data, err := extract.Output()
	if err != nil {
		return ""
	}
	return string(data)
}
