//go:build !linux

package dockerproxy

import (
	"context"
	"errors"
)

func (*handler) archiveBind(context.Context, string, string, string) (Response, error) {
	return Response{}, errors.New("bind archives require a Linux agent")
}
