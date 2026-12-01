package extractor

import "strings"

// credentialWords are what a fact key's last segment holds when its value is a
// credential, after the case and the separators (`_`, `-`) are dropped.
var credentialWords = []string{"password", "passwd", "secret", "token", "apikey", "credential", "privatekey"}

// CredentialKey reports whether the last segment of a fact's key looks like a
// credential: `labels.password`, `env.DB_PASSWORD`, `clientSecret`, `api-key`.
func CredentialKey(key string) bool {
	if i := strings.LastIndexAny(key, "./"); i >= 0 {
		key = key[i+1:]
	}
	key = strings.NewReplacer("_", "", "-", "", " ", "").Replace(strings.ToLower(key))
	for _, w := range credentialWords {
		if strings.Contains(key, w) {
			return true
		}
	}
	return false
}
