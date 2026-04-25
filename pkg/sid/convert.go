package sid

const (
	base62 = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
)

// IntToBase62 encodes a non-negative integer into base62. It accepts uint64
// so 64-bit identifiers (e.g. Sonyflake IDs) round-trip correctly on 32-bit
// platforms where int would otherwise truncate.
func IntToBase62(n uint64) string {
	if n == 0 {
		return string(base62[0])
	}

	var result []byte
	for n > 0 {
		result = append(result, base62[n%62])
		n /= 62
	}

	// reverse in place
	for i, j := 0, len(result)-1; i < j; i, j = i+1, j-1 {
		result[i], result[j] = result[j], result[i]
	}

	return string(result)
}
