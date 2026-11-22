package auth

import (
	"context"
	"crypto/tls"
	"fmt"

	"github.com/go-ldap/ldap/v3"

	"codeberg.org/emersion/soju/database"
)

type ldapAuth struct {
	url           string
	startTLS      bool
	baseDN        string
	readDN        string
	readPassword  string
	filter        string
	userAttribute string
}

var (
	_ PlainAuthenticator = (*ldapAuth)(nil)
)

func newLDAP(ldapOptions *LDAPOptions) (*Authenticator, error) {
	return &Authenticator{
		Plain: &ldapAuth{
			url:           ldapOptions.URL,
			startTLS:      ldapOptions.StartTLS,
			baseDN:        ldapOptions.BaseDN,
			readDN:        ldapOptions.ReadDN,
			readPassword:  ldapOptions.ReadPassword,
			userAttribute: ldapOptions.UserAttribute,
			filter:        ldapOptions.Filter,
		},
	}, nil
}

func (auth *ldapAuth) AuthPlain(_ context.Context, _ database.Database, username, password string) error {
	conn, err := ldap.DialURL(auth.url)
	if err != nil {
		return fmt.Errorf("failed to dial LDAP server: %v", err)
	}
	defer conn.Close()

	if auth.startTLS {
		if err := conn.StartTLS(&tls.Config{}); err != nil {
			return fmt.Errorf("failed to upgrade an unencrypted connection: %v", err)
		}
	}

	if auth.readPassword != "" {
		if err := conn.Bind(auth.readDN, auth.readPassword); err != nil {
			return fmt.Errorf("failed to bind read user: %v", err)
		}
	} else {
		if err := conn.UnauthenticatedBind(auth.readDN); err != nil {
			return fmt.Errorf("failed to bind read user: %v", err)
		}
	}

	filter := fmt.Sprintf("(&(%s=%s)%s)", auth.userAttribute, username, auth.filter)
	req := ldap.NewSearchRequest(
		auth.baseDN,
		ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 0, 0,
		false, filter, nil, nil,
	)

	res, err := conn.Search(req)
	if err != nil {
		return fmt.Errorf("failed to search: %v", err)
	}

	if len(res.Entries) != 1 {
		return fmt.Errorf("user does not exist or too many entries returned")
	}

	if err := conn.Bind(res.Entries[0].DN, password); err != nil {
		return fmt.Errorf("failed to bind authenticating user: %v", err)
	}

	return nil
}
