//go:build !linux

package volume

import "context"

func diskSerial(context.Context, string) string { return "" }
