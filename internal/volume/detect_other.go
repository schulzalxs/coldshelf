//go:build !linux && !darwin

package volume

import "context"

func volumeUUID(context.Context, string) string { return "" }
