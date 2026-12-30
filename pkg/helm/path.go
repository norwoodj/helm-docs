package helm

import (
	"fmt"
	"strings"
)

// FormatNextListKeyPrefix appends a list index to a Values table path.
func FormatNextListKeyPrefix(prefix string, index int) string {
	return fmt.Sprintf("%s[%d]", prefix, index)
}

// FormatNextObjectKeyPrefix appends a key to a Values table path, quoting keys
// that contain dots or spaces.
func FormatNextObjectKeyPrefix(prefix string, key string) string {
	if strings.ContainsAny(key, ". ") {
		key = fmt.Sprintf(`"%s"`, key)
	}
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}
