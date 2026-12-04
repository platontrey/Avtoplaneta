package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed filter_synonyms.json
var embeddedFilterSynonyms []byte

type filterRule struct {
	UseLookalikes     bool     `json:"use_lookalikes,omitempty"`
	MatchExact        []string `json:"match_exact,omitempty"`
	MatchPrefix       []string `json:"match_prefix,omitempty"`
	MatchContains     []string `json:"match_contains,omitempty"`
	SearchMatchExact  []string `json:"search_match_exact,omitempty"`
	SearchMatchPrefix []string `json:"search_match_prefix,omitempty"`
	Values            []string `json:"values"`
	Prefixes          []string `json:"prefixes,omitempty"`
}

type filterSynonymsConfig struct {
	Transmission []filterRule `json:"transmission"`
	Drive        []filterRule `json:"drive"`
	FrontRear    []filterRule `json:"front_rear"`
	LeftRight    []filterRule `json:"left_right"`
	TopBottom    []filterRule `json:"top_bottom"`
	Condition    []filterRule `json:"condition"`
	Category     []filterRule `json:"category"`
}

// PositionFieldMatch описывает совпадение поискового терма со справочным полем расположения/стороны.
type PositionFieldMatch struct {
	Field  string
	Values []string
}

var (
	latinToCyrillicLookalikes = strings.NewReplacer(
		"a", "а",
		"c", "с",
		"e", "е",
		"k", "к",
		"m", "м",
		"o", "о",
		"p", "р",
		"t", "т",
		"x", "х",
	)

	filterSynonyms = mustLoadFilterSynonyms()
)

func mustLoadFilterSynonyms() filterSynonymsConfig {
	var cfg filterSynonymsConfig
	if err := json.Unmarshal(embeddedFilterSynonyms, &cfg); err != nil {
		panic(fmt.Sprintf("catalog: parse embedded filter_synonyms.json: %v", err))
	}
	return cfg
}

func normalizeQuery(val string, useLookalikes bool) (trimmed, lower, norm string) {
	trimmed = strings.TrimSpace(val)
	if trimmed == "" {
		return "", "", ""
	}
	lower = strings.ToLower(trimmed)
	norm = lower
	if useLookalikes {
		norm = latinToCyrillicLookalikes.Replace(lower)
	}
	return trimmed, lower, norm
}

func matchRule(lower, norm string, exacts, prefixes, contains []string) bool {
	for _, ex := range exacts {
		if lower == ex || norm == ex {
			return true
		}
	}
	for _, p := range prefixes {
		if strings.HasPrefix(lower, p) || strings.HasPrefix(norm, p) {
			return true
		}
	}
	for _, c := range contains {
		if strings.Contains(lower, c) || strings.Contains(norm, c) {
			return true
		}
	}
	return false
}

// expandAcronymHomoglyphs добавляет латинские омоглифы (AКПП/AKПП, MКПП/MKПП)
// к кириллическим значениям и пробельным префиксам без дублирования в JSON.
func expandAcronymHomoglyphs(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	out := make([]string, 0, len(items)+4)
	seen := make(map[string]struct{}, len(items)+4)
	add := func(s string) {
		if s == "" {
			return
		}
		if _, ok := seen[s]; ok {
			return
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}

	for _, item := range items {
		add(item)
		switch {
		case strings.HasPrefix(item, "АКПП"):
			rest := strings.TrimPrefix(item, "АКПП")
			add("AКПП" + rest)
			add("AKПП" + rest)
		case strings.HasPrefix(item, "акпп"):
			rest := strings.TrimPrefix(item, "акпп")
			add("aкпп" + rest)
			add("akпп" + rest)
		case strings.HasPrefix(item, "МКПП"):
			rest := strings.TrimPrefix(item, "МКПП")
			add("MКПП" + rest)
			add("MKПП" + rest)
		case strings.HasPrefix(item, "мкпп"):
			rest := strings.TrimPrefix(item, "мкпп")
			add("mкпп" + rest)
			add("mkпп" + rest)
		}
	}
	return out
}

func expandByRules(rules []filterRule, val string, defaultSelf bool) []string {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return nil
	}
	for _, rule := range rules {
		_, lower, norm := normalizeQuery(trimmed, rule.UseLookalikes)
		if matchRule(lower, norm, rule.MatchExact, rule.MatchPrefix, rule.MatchContains) {
			if rule.UseLookalikes {
				return expandAcronymHomoglyphs(rule.Values)
			}
			return append([]string(nil), rule.Values...)
		}
	}
	if defaultSelf {
		return []string{trimmed}
	}
	return nil
}

func expandPrefixesByRules(rules []filterRule, val string) []string {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return nil
	}
	for _, rule := range rules {
		_, lower, norm := normalizeQuery(trimmed, rule.UseLookalikes)
		if matchRule(lower, norm, rule.MatchExact, rule.MatchPrefix, rule.MatchContains) {
			if len(rule.Prefixes) == 0 {
				return nil
			}
			if rule.UseLookalikes {
				return expandAcronymHomoglyphs(rule.Prefixes)
			}
			return append([]string(nil), rule.Prefixes...)
		}
	}
	return nil
}

// ExpandTransmissionSynonyms разворачивает тип КПП (включая латинские/кириллические омоглифы
// AКПП/MКПП и синонимы Роботизированная <-> РОБОТ/DSG, АКПП <-> ТИПТРОНИК/АКПП DP0) во все формы.
func ExpandTransmissionSynonyms(val string) []string {
	return expandByRules(filterSynonyms.Transmission, val, true)
}

// ExpandTransmissionPrefixes возвращает префиксы (с пробелом или корнем) для составных значений КПП
// вроде "АКПП DP0" или "Роботизированная" -> "РОБОТ*", не затрагивая дефисные гибриды вроде "АКПП-Вариатор".
func ExpandTransmissionPrefixes(val string) []string {
	return expandPrefixesByRules(filterSynonyms.Transmission, val)
}

// ExpandDriveSynonyms разворачивает тип привода ("Передний", "Задний", "Полный")
// во все распространённые обозначения в базе ("4WD", "Задний 2WD", "Передний 2WD", "AWD", "FWD", "RWD").
func ExpandDriveSynonyms(val string) []string {
	return expandByRules(filterSynonyms.Drive, val, true)
}

// ExpandDrivePrefixes возвращает пробельные префиксы для составных значений привода
// (например, "Задний 2WD", "Передний 2WD", "Полный 4WD").
func ExpandDrivePrefixes(val string) []string {
	return expandPrefixesByRules(filterSynonyms.Drive, val)
}

// ExpandFrontRearSynonyms разворачивает любое обозначение положения перед/зад (русское, английское, F/R)
// во все возможные синонимы для поиска в БД и Elasticsearch.
func ExpandFrontRearSynonyms(val string) []string {
	return expandByRules(filterSynonyms.FrontRear, val, true)
}

// ExpandLeftRightSynonyms разворачивает любое обозначение стороны право/лево (русское, английское, L/R)
// во все возможные синонимы для поиска в БД и Elasticsearch.
func ExpandLeftRightSynonyms(val string) []string {
	return expandByRules(filterSynonyms.LeftRight, val, true)
}

// ExpandTopBottomSynonyms разворачивает любое обозначение вертикального положения верх/низ/середина
// во все возможные синонимы для поиска в БД и Elasticsearch.
func ExpandTopBottomSynonyms(val string) []string {
	return expandByRules(filterSynonyms.TopBottom, val, true)
}

// ExpandConditionSynonyms разворачивает состояние детали ("Б/У", "Новое") во все распространённые формы записи.
func ExpandConditionSynonyms(val string) []string {
	return expandByRules(filterSynonyms.Condition, val, true)
}

// ExpandCategorySynonyms разворачивает категорию в синонимы и подкатегории.
func ExpandCategorySynonyms(val string) []string {
	clean := strings.TrimSpace(val)
	if clean == "" {
		return nil
	}

	seen := map[string]struct{}{clean: {}}
	variants := []string{clean}
	matched := expandByRules(filterSynonyms.Category, clean, false)
	for _, v := range matched {
		if _, exists := seen[v]; !exists {
			seen[v] = struct{}{}
			variants = append(variants, v)
		}
	}
	return variants
}

// PositionMatchesForSearch проверяет, является ли терм текстового поиска маркером расположения/стороны,
// и возвращает пары (поле ES, допустимые значения) из единого словаря filter_synonyms.json.
func PositionMatchesForSearch(term string) []PositionFieldMatch {
	clean := strings.ToLower(strings.TrimSpace(term))
	if clean == "" {
		return nil
	}

	type fieldRules struct {
		field string
		rules []filterRule
	}

	var matches []PositionFieldMatch
	for _, group := range []fieldRules{
		{field: "front_rear", rules: filterSynonyms.FrontRear},
		{field: "left_right", rules: filterSynonyms.LeftRight},
		{field: "top_bottom", rules: filterSynonyms.TopBottom},
	} {
		for _, rule := range group.rules {
			if len(rule.SearchMatchExact) == 0 && len(rule.SearchMatchPrefix) == 0 {
				continue
			}
			if matchRule(clean, clean, rule.SearchMatchExact, rule.SearchMatchPrefix, nil) {
				matches = append(matches, PositionFieldMatch{
					Field:  group.field,
					Values: append([]string(nil), rule.Values...),
				})
			}
		}
	}
	return matches
}
