package relay

import (
	"fmt"
	"io"
	"strings"

	"github.com/jhillyerd/enmime"
)

const (
	maxRawMailBytes = 1 << 20 // 1 MiB cap on raw MIME input
	maxReplyRunes   = 4000
)

func ExtractPlainText(raw io.Reader) (string, error) {
	env, err := enmime.ReadEnvelope(io.LimitReader(raw, maxRawMailBytes))
	if err != nil {
		return "", fmt.Errorf("read email envelope: %w", err)
	}
	text := strings.ReplaceAll(env.Text, "\r\n", "\n")
	text = strings.TrimSpace(text)
	return truncateRunes(text, maxReplyRunes), nil
}

func truncateRunes(s string, maxRunes int) string {
	count := 0
	for i := range s {
		if count == maxRunes {
			return strings.TrimSpace(s[:i])
		}
		count++
	}
	return s
}
