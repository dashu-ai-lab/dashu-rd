package contract

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"sort"
	"strings"

	"github.com/dashu-ai-lab/dashu-rd/internal/platform/specconst"
)

// 公共上限与格式常量，取自项目空间附件 §1 与领域公共约定。
const (
	MaxJSONBytes = 64 * 1024
	MaxIDChars   = 128
	MaxShort     = 256
	MaxText      = 4096
	MaxKeyChars  = 128
	DefaultLimit = 50
	MaxLimit     = 100
	DigestPrefix = "sha256:"
	DigestLength = 71
)

var (
	idPattern     = regexp.MustCompile(`^[A-Za-z0-9_.:-]+$`)
	keyPattern    = regexp.MustCompile(`^[A-Za-z0-9_.:\-]{1,128}$`)
	digestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	commitPattern = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
	etagPattern   = regexp.MustCompile(`^"[A-Za-z0-9_.:-]{1,128}"$`)
	uuidPattern   = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
)

// Scope 由可信服务上下文给出，不接受报文自报身份。
type Scope struct {
	Tenant      string
	Environment string
	Actor       string
}

// Key 返回作用域组合键，用于两库各表的作用域唯一约束。
func (s Scope) Key() string { return s.Environment + "/" + s.Tenant + "/" + s.Actor }

// validID 判定不透明 id：1–128 ASCII 且不含路径分隔符或空白。
func validID(value string) bool {
	return len(value) > 0 && len(value) <= MaxIDChars && idPattern.MatchString(value)
}

// ValidateID 校验 id；失败返回带已登记码与描述的异常。
func ValidateID(value string) error {
	if !validID(value) {
		return specconst.New(specconst.Invalid)
	}
	return nil
}

// ValidateShort 校验 short 字符串分档。
func ValidateShort(value string) error {
	if len(value) == 0 || len(value) > MaxShort {
		return specconst.New(specconst.Invalid)
	}
	return nil
}

// ValidateText 校验 text 分档，去除首尾空白后必须非空。
func ValidateText(value string) error {
	value = strings.TrimSpace(value)
	if len(value) == 0 || len(value) > MaxText {
		return specconst.New(specconst.Invalid)
	}
	return nil
}

// ValidateKey 校验 Idempotency-Key：1–128 ASCII，缺头由传输层单独判定。
func ValidateKey(value string) error {
	if value == "" {
		return specconst.New(specconst.Missing)
	}
	if !keyPattern.MatchString(value) {
		return specconst.New(specconst.Invalid)
	}
	return nil
}

// ValidateDigest 校验 sha256: 加 64 位小写十六进制的 71 字符摘要。
func ValidateDigest(value string) error {
	if len(value) != DigestLength || !digestPattern.MatchString(value) {
		return specconst.New(specconst.Invalid)
	}
	return nil
}

// ValidateCommit 校验 Git 权威确认的完整对象 ID，不接受分支名替代。
func ValidateCommit(value string) error {
	if !commitPattern.MatchString(value) {
		return specconst.New(specconst.Invalid)
	}
	return nil
}

// ValidateUUIDv4 校验调用方预先生成的 assignment_id／submission_id。
func ValidateUUIDv4(value string) error {
	if !uuidPattern.MatchString(value) {
		return specconst.New(specconst.Invalid)
	}
	return nil
}

// ValidateLimit 校验分页 limit：缺省 50、范围 1–100。
func ValidateLimit(value int) (int, error) {
	if value == 0 {
		return DefaultLimit, nil
	}
	if value < 1 || value > MaxLimit {
		return 0, specconst.New(specconst.Invalid)
	}
	return value, nil
}

// ValidateIfMatch 只接受单个强标签，不接受 *、弱标签或列表。
func ValidateIfMatch(value string) (string, error) {
	if value == "" {
		return "", specconst.New(specconst.Missing)
	}
	if strings.Contains(value, ",") || strings.HasPrefix(value, "W/") || value == "*" ||
		!etagPattern.MatchString(value) {
		return "", specconst.New(specconst.Invalid)
	}
	return value, nil
}

// Digest 计算规范化字段的权威摘要，用于幂等键域与绑定摘要。
func Digest(fields ...string) string {
	h := sha256.New()
	for _, field := range fields {
		h.Write([]byte(field))
		h.Write([]byte{0})
	}
	return DigestPrefix + hex.EncodeToString(h.Sum(nil))
}

// NormalizePaths 对拟修改路径排序去重，摘要计算与存储共用同一规范。
func NormalizePaths(paths []string) []string {
	unique := make(map[string]bool, len(paths))
	result := make([]string, 0, len(paths))
	for _, path := range paths {
		if path == "" || unique[path] {
			continue
		}
		unique[path] = true
		result = append(result, path)
	}
	sort.Strings(result)
	return result
}

// StrictDecode 严格解码 JSON：拒绝未知字段、重复键、超长报文与非规范内容。
// 调用方定义目标结构，未知字段一律不宽松接纳。
func StrictDecode(reader io.Reader, target any) error {
	body, err := io.ReadAll(io.LimitReader(reader, MaxJSONBytes+1))
	if err != nil {
		return specconst.Fail(specconst.InvalidFormat, err)
	}
	if len(body) > MaxJSONBytes {
		return specconst.New(specconst.InvalidFormat)
	}
	if err := rejectDuplicateKeys(body); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return specconst.Fail(specconst.InvalidFormat, err)
	}
	var trailing any
	if !errors.Is(decoder.Decode(&trailing), io.EOF) {
		return specconst.New(specconst.InvalidFormat)
	}
	return nil
}

// DecodeBytes 供应用层测试复用同一严格解码语义。
func DecodeBytes(body []byte, target any) error {
	return StrictDecode(bytes.NewReader(body), target)
}
