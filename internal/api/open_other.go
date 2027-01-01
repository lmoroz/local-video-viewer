//go:build !windows

package api

import "os"

func openShared(path string) (*os.File, error) { return os.Open(path) }
