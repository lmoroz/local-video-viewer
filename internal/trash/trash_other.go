//go:build !windows

package trash

func recycle(string) error { return ErrNotRecyclable }
