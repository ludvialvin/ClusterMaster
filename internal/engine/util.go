package engine

import "encoding/base64"

// base64Encode mengenkode string ke base64 untuk dikirim aman ke skrip remote.
func base64Encode(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
