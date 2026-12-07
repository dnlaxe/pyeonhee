package relay

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	netmail "net/mail"
	"strings"
)

const (
	maxRawMailBytes = 1 << 20 // 1 MiB cap on raw MIME input
	maxReplyRunes   = 4000
	maxMimeDepth    = 8
)

func ExtractPlainText(raw io.Reader) (string, error) {
	msg, err := netmail.ReadMessage(io.LimitReader(raw, maxRawMailBytes))
	if err != nil {
		return "", fmt.Errorf("read email message: %w", err)
	}
	text, err := extractPart(
		msg.Body,
		msg.Header.Get("Content-Type"),
		msg.Header.Get("Content-Disposition"),
		msg.Header.Get("Content-Transfer-Encoding"),
		0,
	)
	if err != nil {
		return "", err
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.TrimSpace(text)
	return truncateRunes(text, maxReplyRunes), nil
}

func extractPart(body io.Reader, contentType, disposition, transferEncoding string, depth int) (string, error) {
	if depth > maxMimeDepth {
		return "", nil
	}
	if disp, _, err := mime.ParseMediaType(disposition); err == nil && strings.EqualFold(disp, "attachment") {
		return "", nil
	}

	mediaType := "text/plain"
	var params map[string]string
	if strings.TrimSpace(contentType) != "" {
		mt, p, err := mime.ParseMediaType(contentType)
		if err != nil {
			return "", nil
		}
		mediaType = strings.ToLower(mt)
		params = p
	}

	if mediaType == "text/plain" {
		data, err := io.ReadAll(io.LimitReader(decodeTransfer(body, transferEncoding), maxRawMailBytes))
		if err != nil {
			return "", fmt.Errorf("read text/plain body: %w", err)
		}
		return string(data), nil
	}

	if strings.HasPrefix(mediaType, "multipart/") {
		boundary := params["boundary"]
		if boundary == "" {
			return "", nil
		}
		mr := multipart.NewReader(body, boundary)
		for {
			part, err := mr.NextPart()
			if errors.Is(err, io.EOF) {
				return "", nil
			}
			if err != nil {
				return "", nil
			}
			text, err := extractPart(
				part,
				part.Header.Get("Content-Type"),
				part.Header.Get("Content-Disposition"),
				part.Header.Get("Content-Transfer-Encoding"),
				depth+1,
			)
			_ = part.Close()
			if err != nil {
				return "", err
			}
			if strings.TrimSpace(text) != "" {
				return text, nil
			}
		}
	}

	return "", nil
}

func decodeTransfer(r io.Reader, encoding string) io.Reader {
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "quoted-printable":
		return quotedprintable.NewReader(r)
	case "base64":
		return base64.NewDecoder(base64.StdEncoding, r)
	default:
		return r
	}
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
