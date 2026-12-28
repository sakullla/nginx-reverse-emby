//go:build !windows

package pkicrypto

import "syscall"

const pluginSocketRefused = syscall.ECONNREFUSED
