package api

import (
	"encoding/base64"
	"strings"
)

// MetadataPATPrefix is disjoint from legacy sbxh_ + base64url credentials:
// '.' is a valid bearer character but never part of the legacy encoding.
const MetadataPATPrefix = "sbxh_m1."

// IsMetadataPAT checks syntax only. Authorization requires a verified PAT.
func IsMetadataPAT(raw string) bool {
	encoded, ok := strings.CutPrefix(raw, MetadataPATPrefix)
	if !ok || len(encoded) != base64.RawURLEncoding.EncodedLen(32) {
		return false
	}
	b, err := base64.RawURLEncoding.Strict().DecodeString(encoded)
	return err == nil && len(b) == 32
}
