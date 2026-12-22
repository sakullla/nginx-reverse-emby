package http

import (
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/testutil"
)

func newWritableTestDataDir(t *testing.T) string {
	t.Helper()
	return testutil.WritableDataDir(t)
}
