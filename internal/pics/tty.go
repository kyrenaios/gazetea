package pics

import (
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// readReply reads from the terminal until the answer to ESC [ c is there or
// the time is up.
func readReply(fd int, wait time.Duration) string {
	var got strings.Builder
	end := time.Now().Add(wait)
	buf := make([]byte, 256)
	for {
		left := time.Until(end)
		if left <= 0 {
			return got.String()
		}
		n, err := unix.Poll([]unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}, int(left.Milliseconds())+1)
		if err == unix.EINTR {
			continue
		}
		if err != nil || n == 0 {
			return got.String()
		}
		n, err = unix.Read(fd, buf)
		if err != nil || n == 0 {
			return got.String()
		}
		got.Write(buf[:n])
		if i := strings.LastIndex(got.String(), "\x1b[?"); i >= 0 && strings.HasSuffix(got.String()[i:], "c") {
			return got.String()
		}
	}
}
