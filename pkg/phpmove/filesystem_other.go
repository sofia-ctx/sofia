//go:build !linux

package phpmove

import "os"

func validateFilesystem(_ *os.Root, _ *Plan, _ string) error { return nil }

func lockProject(_ *os.Root) (func(), error) { return func() {}, nil }
