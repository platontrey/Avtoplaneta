package search

import (
	"strings"

	"parts-service/internal/catalog"
)

// ExpandTransmissionSynonyms разворачивает тип КПП (включая омоглифы и синонимы).
func ExpandTransmissionSynonyms(val string) []string {
	return catalog.ExpandTransmissionSynonyms(val)
}

// ExpandTransmissionPrefixes возвращает префиксы для составных значений КПП.
func ExpandTransmissionPrefixes(val string) []string {
	return catalog.ExpandTransmissionPrefixes(val)
}

// ExpandDriveSynonyms разворачивает тип привода ("Передний", "Задний", "Полный") в синонимы.
func ExpandDriveSynonyms(val string) []string {
	return catalog.ExpandDriveSynonyms(val)
}

// ExpandDrivePrefixes возвращает префиксы для составных значений привода.
func ExpandDrivePrefixes(val string) []string {
	return catalog.ExpandDrivePrefixes(val)
}

// ExpandFrontRearSynonyms разворачивает любое обозначение положения перед/зад (русское, английское, F/R).
func ExpandFrontRearSynonyms(val string) []string {
	return catalog.ExpandFrontRearSynonyms(val)
}

// ExpandLeftRightSynonyms разворачивает любое обозначение стороны право/лево (русское, английское, L/R).
func ExpandLeftRightSynonyms(val string) []string {
	return catalog.ExpandLeftRightSynonyms(val)
}

// ExpandTopBottomSynonyms разворачивает любое обозначение вертикального положения верх/низ/середина.
func ExpandTopBottomSynonyms(val string) []string {
	return catalog.ExpandTopBottomSynonyms(val)
}

// ExpandConditionSynonyms разворачивает состояние детали ("Б/У", "Новое") в синонимы.
func ExpandConditionSynonyms(val string) []string {
	return catalog.ExpandConditionSynonyms(val)
}

// ExpandCategorySynonyms разворачивает категорию в синонимы и подкатегории.
func ExpandCategorySynonyms(val string) []string {
	return catalog.ExpandCategorySynonyms(val)
}

type positionRule struct {
	field    string
	prefixes []string
	exacts   []string
	values   []string
}

var positionRules = []positionRule{
	{
		field:    "front_rear",
		prefixes: []string{"перед"},
		exacts:   []string{"front"},
		values:   []string{"F", "f", "Front", "front", "перед", "передний", "передняя", "переднее", "перед / зад"},
	},
	{
		field:    "front_rear",
		prefixes: []string{"зад"},
		exacts:   []string{"rear"},
		values:   []string{"R", "r", "Rear", "rear", "зад", "задний", "задняя", "заднее", "перед / зад"},
	},
	{
		field:    "left_right",
		prefixes: []string{"прав"},
		exacts:   []string{"right"},
		values:   []string{"R", "r", "Right", "right", "право", "правый", "правая", "правое", "лево / право"},
	},
	{
		field:    "left_right",
		prefixes: []string{"лев"},
		exacts:   []string{"left"},
		values:   []string{"L", "l", "Left", "left", "лево", "левый", "левая", "левое", "лево / право"},
	},
	{
		field:    "top_bottom",
		prefixes: []string{"верх"},
		exacts:   []string{"top", "upper"},
		values:   []string{"T", "t", "U", "u", "Top", "top", "Upper", "upper", "верх", "верхний", "верхняя", "верх / низ"},
	},
	{
		field:    "top_bottom",
		prefixes: []string{"низ"},
		exacts:   []string{"bottom", "lower"},
		values:   []string{"B", "b", "L", "l", "Bottom", "bottom", "Lower", "lower", "низ", "нижний", "нижняя", "верх / низ"},
	},
	{
		field:    "top_bottom",
		prefixes: []string{"серед", "средн"},
		exacts:   []string{"mid", "middle"},
		values:   []string{"Середина", "середина", "Средний", "средний", "Средняя", "средняя", "M", "m", "Mid", "mid", "Middle", "middle", "Center", "center", "Центр", "центр"},
	},
}

func (r positionRule) matches(clean string) bool {
	for _, prefix := range r.prefixes {
		if strings.HasPrefix(clean, prefix) {
			return true
		}
	}
	for _, exact := range r.exacts {
		if clean == exact {
			return true
		}
	}
	return false
}

// GetPositionTermQueries проверяет, является ли терм маркером расположения/стороны,
// и возвращает запросы к колонкам front_rear, left_right, top_bottom.
func GetPositionTermQueries(term string) []esClause {
	clean := strings.ToLower(strings.TrimSpace(term))
	if clean == "" {
		return nil
	}

	var queries []esClause
	for _, rule := range positionRules {
		if rule.matches(clean) {
			queries = append(queries, esTerms(rule.field, rule.values))
		}
	}
	return queries
}
