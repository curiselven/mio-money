package domain

import (
	"context"
	"strings"
)

// UnownedScope is the reserved scope value for accounts without an owner.
const UnownedScope = "__unowned__"

// MemberScope filters account-based reads by effective owner. The zero value
// selects the whole family; Unowned selects accounts with no owner.
type MemberScope struct {
	Member  string
	Unowned bool
}

func (s MemberScope) restricted() bool {
	return s.Unowned || strings.TrimSpace(s.Member) != ""
}

// Matches reports whether an effective owner belongs to this scope.
func (s MemberScope) Matches(owner string) bool {
	owner = strings.TrimSpace(owner)
	if s.Unowned {
		return owner == ""
	}
	if strings.TrimSpace(s.Member) == "" {
		return true
	}
	return strings.EqualFold(owner, strings.TrimSpace(s.Member))
}

// effectiveOwner follows the parent for portfolios, matching ListAccounts.
func effectiveOwner(account Account, byID map[string]Account) string {
	if account.ParentID != "" {
		if parent, ok := byID[account.ParentID]; ok {
			return parent.Owner
		}
	}
	return account.Owner
}

func accountMatchesScope(account Account, byID map[string]Account, scope MemberScope) bool {
	return scope.Matches(effectiveOwner(account, byID))
}

func (s *Service) FamilyMembers(ctx context.Context) ([]FamilyMember, error) {
	return s.repo.ListFamilyMembers(ctx)
}
