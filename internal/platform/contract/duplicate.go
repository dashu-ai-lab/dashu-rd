package contract

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
)

// rejectDuplicateKeys 逐层扫描 JSON 对象，拒绝重复键而不宽松接纳最后一个取值。
func rejectDuplicateKeys(body []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(body))
	stack := make([]map[string]bool, 0, 4)
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return specconst.Fail(specconst.InvalidFormat, err)
		}
		delim, ok := token.(json.Delim)
		if !ok {
			continue
		}
		switch delim {
		case '{':
			stack = append(stack, make(map[string]bool))
		case '[':
			stack = append(stack, nil)
		default:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
		if delim != '{' {
			continue
		}
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return specconst.Fail(specconst.InvalidFormat, err)
			}
			key, ok := keyToken.(string)
			if !ok {
				return specconst.New(specconst.InvalidFormat)
			}
			seen := stack[len(stack)-1]
			if seen[key] {
				return specconst.New(specconst.InvalidFormat)
			}
			seen[key] = true
			if err := skipValue(decoder, &stack); err != nil {
				return err
			}
		}
	}
}

// skipValue 跳过一个 JSON 值并维护对象栈，用于重复键扫描。
func skipValue(decoder *json.Decoder, stack *[]map[string]bool) error {
	var raw json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		return specconst.Fail(specconst.InvalidFormat, err)
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
		return rejectDuplicateKeys(trimmed)
	}
	return nil
}
