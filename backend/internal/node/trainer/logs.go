package trainer

import (
	"encoding/binary"
	"strings"
)

const rawStream = "application/vnd.docker.raw-stream"

// demuxLogs turns a logs response into text. Without a TTY Docker sends
// frames of an 8-byte header (stream byte, three zero bytes, big-endian
// payload size) followed by the payload; stdout and stderr are interleaved.
// Anything that does not look like that stream is returned as is.
func demuxLogs(raw []byte, contentType string) string {
	if strings.HasPrefix(contentType, rawStream) || !multiplexed(raw) {
		return strings.TrimRight(string(raw), "\n")
	}
	var b strings.Builder
	for len(raw) >= 8 {
		size := int(binary.BigEndian.Uint32(raw[4:8]))
		raw = raw[8:]
		if size > len(raw) {
			size = len(raw) // truncated by the read cap
		}
		b.Write(raw[:size])
		raw = raw[size:]
	}
	return strings.TrimRight(b.String(), "\n")
}

func multiplexed(raw []byte) bool {
	return len(raw) >= 8 && raw[0] <= 2 && raw[1] == 0 && raw[2] == 0 && raw[3] == 0
}
