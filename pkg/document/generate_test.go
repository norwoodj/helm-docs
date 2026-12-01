package document

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestApplyMarkDownFormat_SingleTrailingNewline(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"hello", "hello\n"},
		{"hello\n", "hello\n"},
		{"hello\n\n", "hello\n"},
		{"hello\n\n\n", "hello\n"},
		{"", ""},
		{"\n\n", ""},
		{"hello\r\n", "hello\r\n"},
		{"first\r\nsecond\r\n\r\n", "first\r\nsecond\r\n"},
	} {
		buf := bytes.NewBufferString(tc.input)
		result := applyMarkDownFormat(*buf)
		assert.Equalf(t, tc.want, result.String(), "input %q", tc.input)
	}
}
