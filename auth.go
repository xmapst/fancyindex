package fancyindex

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// AuthConfig defines the credentials available to all mounts.
type AuthConfig struct {
	Users map[string]string `yaml:"users"`
}

// AuthRule lists the accounts allowed to access a URL path.
type AuthRule struct {
	Path  string   `yaml:"path"`
	Users []string `yaml:"users"`
}

type credentials struct {
	username [sha256.Size]byte
	password [sha256.Size]byte
}

type directoryRule struct {
	prefix   string
	accounts []credentials
}

func (f *FileServer) configureAuthorization(mounts []Mount, auth AuthConfig) error {
	accounts := make(map[string]credentials, len(auth.Users))
	for user, password := range auth.Users {
		if user == "" || strings.Contains(user, ":") || password == "" {
			return errors.New("auth.users contains an invalid Basic Auth account")
		}
		accounts[user] = credentials{
			username: sha256.Sum256([]byte(user)),
			password: sha256.Sum256([]byte(password)),
		}
	}
	seen := make(map[string]bool)
	for _, mount := range mounts {
		if err := f.addMountRules(mount.prefix(), mount.Rules, accounts, seen); err != nil {
			return err
		}
	}
	slices.SortFunc(f.authRules, func(a, b directoryRule) int { return len(b.prefix) - len(a.prefix) })
	f.inheritRuleAccounts()
	return nil
}

func (f *FileServer) inheritRuleAccounts() {
	// Rules are sorted by decreasing path length. Resolve ancestors before descendants.
	for i := len(f.authRules) - 1; i >= 0; i-- {
		rule := &f.authRules[i]
		for _, parent := range f.authRules[i+1:] {
			if !f.withinPath(rule.prefix, parent.prefix) {
				continue
			}
			for _, account := range parent.accounts {
				if !slices.Contains(rule.accounts, account) {
					rule.accounts = append(rule.accounts, account)
				}
			}
			break
		}
	}
}

func (f *FileServer) addMountRules(mountPath string, rules []AuthRule, accounts map[string]credentials, seen map[string]bool) error {
	for _, configured := range rules {
		prefix := configured.Path
		if len(prefix) > 2 {
			prefix = strings.TrimSuffix(prefix, "/")
		}
		if !f.validPath(prefix) || f.isApplicationPath(prefix) || strings.ContainsAny(prefix, "\\?#") {
			return fmt.Errorf("invalid rule path %q for mount %q", configured.Path, mountPath)
		}
		if !f.withinPath(prefix, mountPath) {
			return fmt.Errorf("rule path %q is outside mount %q", prefix, mountPath)
		}
		if seen[prefix] {
			return fmt.Errorf("duplicate rule path %q", prefix)
		}
		seen[prefix] = true
		if len(configured.Users) == 0 {
			return fmt.Errorf("rule path %q requires at least one account", prefix)
		}
		rule := directoryRule{prefix: prefix, accounts: make([]credentials, 0, len(configured.Users))}
		for _, user := range configured.Users {
			account, found := accounts[user]
			if !found {
				return fmt.Errorf("rule path %q refers to unknown user %q", prefix, user)
			}
			rule.accounts = append(rule.accounts, account)
		}
		f.authRules = append(f.authRules, rule)
	}
	return nil
}

func (f *FileServer) ruleFor(name string) *directoryRule {
	for i := range f.authRules {
		rule := &f.authRules[i]
		if f.withinPath(name, rule.prefix) {
			return rule
		}
	}
	return nil
}

func (f *FileServer) authorize(w http.ResponseWriter, r *http.Request, name string) bool {
	rule := f.ruleFor(name)
	if rule == nil {
		return true
	}
	w.Header().Set("Vary", "Authorization")
	if rule.accepts(r) {
		return true
	}
	f.challenge(w, rule)
	return false
}

func (f *FileServer) challenge(w http.ResponseWriter, rule *directoryRule) {
	w.Header().Set("Vary", "Authorization")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Basic realm="FancyIndex %s", charset="UTF-8"`, f.pathURL(rule.prefix)))
	http.Error(w, "Unauthorized", http.StatusUnauthorized)
}

func (rule directoryRule) accepts(r *http.Request) bool {
	user, pass, ok := r.BasicAuth()
	if !ok {
		return false
	}
	username := sha256.Sum256([]byte(user))
	password := sha256.Sum256([]byte(pass))
	var valid int
	for _, account := range rule.accounts {
		valid |= subtle.ConstantTimeCompare(username[:], account.username[:]) &
			subtle.ConstantTimeCompare(password[:], account.password[:])
	}
	return valid == 1
}
