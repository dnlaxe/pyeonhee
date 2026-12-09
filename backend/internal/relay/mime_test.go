package relay

import (
	"encoding/base64"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestExtractPlainText(t *testing.T) {
	t.Parallel()
	koreanBase64 := base64.StdEncoding.EncodeToString([]byte("안녕하세요, 아직 판매 중입니다!"))

	tests := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "plain text single part",
			raw:  "From: a@example.com\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nHello there!\r\n",
			want: "Hello there!",
		},
		{
			name: "missing content-type defaults to text/plain",
			raw:  "From: a@example.com\r\n\r\nDefault plain body",
			want: "Default plain body",
		},
		{
			name: "multipart/alternative picks text/plain over html",
			raw: strings.Join([]string{
				"From: a@example.com",
				`Content-Type: multipart/alternative; boundary="alt"`,
				"",
				"--alt",
				"Content-Type: text/plain; charset=utf-8",
				"",
				"Plain version",
				"--alt",
				"Content-Type: text/html; charset=utf-8",
				"",
				"<p>HTML version</p>",
				"--alt--",
			}, "\r\n"),
			want: "Plain version",
		},
		{
			name: "multipart/mixed skips attachment and extracts nested text/plain",
			raw: strings.Join([]string{
				"From: a@example.com",
				`Content-Type: multipart/mixed; boundary="mix"`,
				"",
				"--mix",
				`Content-Type: multipart/alternative; boundary="inner"`,
				"",
				"--inner",
				"Content-Type: text/plain; charset=utf-8",
				"Content-Transfer-Encoding: quoted-printable",
				"",
				"Meet at Gangnam=20Station=3F",
				"--inner--",
				"--mix",
				"Content-Type: text/plain; name=notes.txt",
				"Content-Disposition: attachment; filename=notes.txt",
				"",
				"Attachment text should be ignored",
				"--mix--",
			}, "\r\n"),
			want: "Meet at Gangnam Station?",
		},
		{
			name: "base64 UTF-8 Korean body",
			raw:  "From: a@example.com\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n" + koreanBase64,
			want: "안녕하세요, 아직 판매 중입니다!",
		},
		{
			name: "html-only down-converts to plain text",
			raw:  "From: a@example.com\r\nContent-Type: text/html\r\n\r\n<p>Only HTML</p>",
			want: "Only HTML",
		},
		{
			name: "euc-kr Korean body decodes to UTF-8",
			raw:  "From: a@example.com\r\nContent-Type: text/plain; charset=euc-kr\r\nContent-Transfer-Encoding: base64\r\n\r\n" + base64.StdEncoding.EncodeToString([]byte{0xbe, 0xc8, 0xb3, 0xe7, 0xc7, 0xcf, 0xbc, 0xbc, 0xbf, 0xe4}),
			want: "안녕하세요",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ExtractPlainText(strings.NewReader(tt.raw))
			if err != nil {
				t.Fatalf("ExtractPlainText() unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("ExtractPlainText() = %q, want %q", got, tt.want)
			}
		})
	}

	t.Run("truncates oversized UTF-8 body cleanly", func(t *testing.T) {
		t.Parallel()
		long := strings.Repeat("가", maxReplyRunes+100)
		got, err := ExtractPlainText(strings.NewReader("From: a@example.com\r\n\r\n" + long))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !utf8.ValidString(got) || utf8.RuneCountInString(got) != maxReplyRunes {
			t.Fatalf("valid=%v runes=%d, want %d", utf8.ValidString(got), utf8.RuneCountInString(got), maxReplyRunes)
		}
	})
}

func FuzzExtractPlainText(f *testing.F) {
	f.Add("From: a@example.com\r\n\r\nHello")
	f.Add("Content-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nContent-Type: text/plain\r\n\r\nhi\r\n--b--")
	f.Add("")
	f.Fuzz(func(_ *testing.T, raw string) {
		_, _ = ExtractPlainText(strings.NewReader(raw))
	})
}
