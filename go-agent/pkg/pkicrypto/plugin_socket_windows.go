package pkicrypto

import "golang.org/x/sys/windows"

// ConnectEx returns a Winsock code, distinct from Go's syscall.ECONNREFUSED.
const pluginSocketRefused = windows.WSAECONNREFUSED
