package scan

import "strings"

// Names of files and folders that hold secrets or the private data of a user. The Protected check uses the
// list for the names in a path, and the scanner counts the names in the tree of a candidate. A name that
// ends with "*" is a prefix. A name that starts with "*" is a suffix. All other names must be equal. The case
// of letters is not important.
var secretExact = []string{
	".ssh", ".gnupg", ".aws", ".azure", ".kube",
	// password stores
	"wallet.dat", "wallets", "bitcoin", "ethereum",
	// keychains, key rings and password stores of macOS and Linux
	"keychains", "keyrings", "kwalletd", ".password-store", ".pki", ".netrc",
	// browser profile data that is not a cache
	"local storage", "indexeddb",
}

var secretPrefix = []string{
	// password stores
	"keepass", "bitwarden", "1password", "lastpass", "dashlane",
	// crypto wallets
	"exodus", "electrum", "monero",
	// browser profile data that is not a cache
	"login data", "cookies", "bookmarks", "web data",
	// keys
	"id_rsa", "id_ed25519",
}

var secretSuffix = []string{
	".kdbx", ".kdb", ".wallet", ".pem", ".pfx", ".p12",
}

// IsSecretName tells if a file or folder name is on the list of secret names.
func IsSecretName(name string) bool {
	n := strings.ToLower(name)
	for _, s := range secretExact {
		if n == s {
			return true
		}
	}
	for _, s := range secretPrefix {
		if strings.HasPrefix(n, s) {
			return true
		}
	}
	for _, s := range secretSuffix {
		if strings.HasSuffix(n, s) {
			return true
		}
	}
	return false
}
