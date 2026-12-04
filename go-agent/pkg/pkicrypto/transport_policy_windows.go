package pkicrypto

import "golang.org/x/sys/windows"

func commitTransportFile(source, target string) error {
	from, err := windows.UTF16PtrFromString(source)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	// Without MOVEFILE_REPLACE_EXISTING this keeps the same create-only
	// semantics as the Unix link. WRITE_THROUGH makes publication durable.
	return windows.MoveFileEx(from, to, windows.MOVEFILE_WRITE_THROUGH)
}

// The write-through commit supplies the directory durability on Windows.
func syncTransportDirectory(string) error { return nil }
