package taskweb

import (
	"errors"
	"io/fs"
	"net"
	"os"
	"strings"
)

// Listen は addr で待ち受ける。"unix:PATH" は unix socket、それ以外は
// TCP の HOST:PORT。
func Listen(addr string) (net.Listener, error) {
	path, ok := strings.CutPrefix(addr, "unix:")
	if !ok {
		return net.Listen("tcp", addr)
	}
	// 前回の起動が残した socket があると bind できない
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return net.Listen("unix", path)
}
