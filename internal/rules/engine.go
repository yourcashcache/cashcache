package rules

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"cashcache/internal/domain"
)

const (
	maxRuleCriteria  = 20
	maxRegexLen      = 256
	maxCachedRegexes = 512
)

var (
	regexCacheMu sync.RWMutex
	regexCache   = make(map[string]*regexp.Regexp)
)

// ValidateRuleConditions validates criteria count and regex syntax/length bounds before persisting a rule.
func ValidateRuleConditions(cond domain.RuleConditions) error {
	if len(cond.Criteria) == 0 {
		return errors.New("at least one condition is required")
	}
	if len(cond.Criteria) > maxRuleCriteria {
		return fmt.Errorf("too many conditions (max %d)", maxRuleCriteria)
	}
	for _, c := range cond.Criteria {
		if strings.EqualFold(strings.TrimSpace(c.Op), "regex") {
			if len(c.Value) > maxRegexLen {
				return fmt.Errorf("regex pattern too long (max %d bytes)", maxRegexLen)
			}
			if _, err := getCompiledRegex(c.Value); err != nil {
				return errors.New("invalid regex pattern")
			}
		}
	}
	return nil
}

func getCompiledRegex(pattern string) (*regexp.Regexp, error) {
	if len(pattern) > maxRegexLen {
		return nil, errors.New("regex pattern too long")
	}
	regexCacheMu.RLock()
	if re, ok := regexCache[pattern]; ok {
		regexCacheMu.RUnlock()
		return re, nil
	}
	regexCacheMu.RUnlock()

	re, err := regexp.Compile("(?i)" + pattern)
	if err != nil {
		return nil, err
	}
	regexCacheMu.Lock()
	if len(regexCache) >= maxCachedRegexes {
		clear(regexCache)
	}
	regexCache[pattern] = re
	regexCacheMu.Unlock()
	return re, nil
}

// Matches reports whether a transaction satisfies a single rule's conditions.
func Matches(rule domain.Rule, txn domain.Transaction) bool {
	if !rule.IsEnabled || len(rule.Conditions.Criteria) == 0 {
		return false
	}
	matchAll := strings.ToLower(rule.Conditions.MatchMode) != "any"

	for _, c := range rule.Conditions.Criteria {
		hit := evalCondition(c, txn)
		if matchAll && !hit {
			return false
		}
		if !matchAll && hit {
			return true
		}
	}
	return matchAll
}

// Evaluate applies all enabled rules in priority ASC order and merges their actions.
// Higher-priority rules win for scalar fields; AddTagIDs are accumulated deduplicated.
func Evaluate(rules []domain.Rule, txn domain.Transaction) (*domain.RuleActions, bool) {
	sorted := make([]domain.Rule, len(rules))
	copy(sorted, rules)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Priority != sorted[j].Priority {
			return sorted[i].Priority < sorted[j].Priority
		}
		return sorted[i].CreatedAt < sorted[j].CreatedAt
	})

	var merged domain.RuleActions
	tagSeen := make(map[string]bool)
	matched := false

	for _, r := range sorted {
		if !Matches(r, txn) {
			continue
		}
		matched = true
		if merged.SetDisplayName == nil && r.Actions.SetDisplayName != nil {
			v := *r.Actions.SetDisplayName
			merged.SetDisplayName = &v
		}
		if merged.SetCategoryID == nil && r.Actions.SetCategoryID != nil {
			v := *r.Actions.SetCategoryID
			merged.SetCategoryID = &v
		}
		if merged.SetType == nil && r.Actions.SetType != nil {
			v := *r.Actions.SetType
			merged.SetType = &v
		}
		if merged.SetExcludedFromBudget == nil && r.Actions.SetExcludedFromBudget != nil {
			v := *r.Actions.SetExcludedFromBudget
			merged.SetExcludedFromBudget = &v
		}
		for _, tid := range r.Actions.AddTagIDs {
			if tid != "" && !tagSeen[tid] {
				tagSeen[tid] = true
				merged.AddTagIDs = append(merged.AddTagIDs, tid)
			}
		}
	}
	if !matched {
		return nil, false
	}
	return &merged, true
}

func evalCondition(c domain.RuleCondition, txn domain.Transaction) bool {
	field := strings.ToLower(strings.TrimSpace(c.Field))
	op := strings.ToLower(strings.TrimSpace(c.Op))

	if field == "amount_cents" {
		target, err := strconv.ParseInt(strings.TrimSpace(c.Value), 10, 64)
		if err != nil {
			return false
		}
		switch op {
		case "equals", "eq":
			return txn.AmountCents == target
		case "gt":
			return txn.AmountCents > target
		case "gte":
			return txn.AmountCents >= target
		case "lt":
			return txn.AmountCents < target
		case "lte":
			return txn.AmountCents <= target
		default:
			return false
		}
	}

	var candidates []string
	switch field {
	case "description":
		candidates = []string{txn.OriginalDescription, txn.DisplayName}
		if txn.MerchantName != nil && strings.TrimSpace(*txn.MerchantName) != "" {
			candidates = append(candidates, *txn.MerchantName)
		}
	case "merchant":
		if txn.MerchantName != nil && strings.TrimSpace(*txn.MerchantName) != "" {
			candidates = []string{*txn.MerchantName, txn.DisplayName}
		} else {
			candidates = []string{txn.DisplayName, txn.OriginalDescription}
		}
	case "account_id":
		candidates = []string{txn.AccountID}
	case "type":
		candidates = []string{txn.Type}
	default:
		return false
	}

	needle := strings.ToLower(strings.TrimSpace(c.Value))
	if needle == "" {
		return false
	}

	for _, hay := range candidates {
		h := strings.ToLower(strings.TrimSpace(hay))
		switch op {
		case "contains":
			if strings.Contains(h, needle) {
				return true
			}
		case "equals", "eq":
			if h == needle {
				return true
			}
		case "starts_with":
			if strings.HasPrefix(h, needle) {
				return true
			}
		case "regex":
			re, err := getCompiledRegex(c.Value)
			if err != nil {
				return false
			}
			if re.MatchString(hay) {
				return true
			}
		}
	}
	return false
}
