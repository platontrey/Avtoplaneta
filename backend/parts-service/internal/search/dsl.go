package search

type esClause = map[string]any

func esBool(must, filter, should, mustNot []esClause, minShould int) esClause {
	body := make(esClause, 5)
	if len(must) > 0 {
		body["must"] = must
	}
	if len(filter) > 0 {
		body["filter"] = filter
	}
	if len(should) > 0 {
		body["should"] = should
	}
	if len(mustNot) > 0 {
		body["must_not"] = mustNot
	}
	if minShould > 0 {
		body["minimum_should_match"] = minShould
	}
	return esClause{"bool": body}
}

func esShouldMin(clauses []esClause, min int) esClause {
	return esBool(nil, nil, clauses, nil, min)
}

func esMatch(field, query string) esClause {
	return esClause{"match": esClause{field: query}}
}

func esMatchBoost(field, query string, boost float64) esClause {
	return esClause{
		"match": esClause{
			field: esClause{"query": query, "boost": boost},
		},
	}
}

func esMatchOperator(field, query, operator string) esClause {
	return esClause{
		"match": esClause{
			field: esClause{"query": query, "operator": operator},
		},
	}
}

func esMatchPhrasePrefix(field, query string, boost float64) esClause {
	return esClause{
		"match_phrase_prefix": esClause{
			field: esClause{"query": query, "boost": boost},
		},
	}
}

func esMultiMatch(query string, fields []string, matchType string) esClause {
	return esClause{
		"multi_match": esClause{
			"query":  query,
			"fields": fields,
			"type":   matchType,
		},
	}
}

func esMultiMatchBoost(query string, fields []string, matchType string, boost float64) esClause {
	return esClause{
		"multi_match": esClause{
			"query":  query,
			"fields": fields,
			"type":   matchType,
			"boost":  boost,
		},
	}
}

func esFuzzyMultiMatch(query string, fields []string, boost float64) esClause {
	return esClause{
		"multi_match": esClause{
			"query":                query,
			"fields":               fields,
			"type":                 "best_fields",
			"fuzziness":            "AUTO:4,7",
			"prefix_length":        2,
			"minimum_should_match": "75%",
			"boost":                boost,
		},
	}
}

func esTerm(field string, value any) esClause {
	return esClause{"term": esClause{field: value}}
}

func esTermBoost(field string, value any, boost float64) esClause {
	return esClause{
		"term": esClause{
			field: esClause{"value": value, "boost": boost},
		},
	}
}

func esTermCI(field, value string) esClause {
	return esClause{
		"term": esClause{
			field: esClause{
				"value":            value,
				"case_insensitive": true,
			},
		},
	}
}

func esTerms(field string, values []string) esClause {
	raw := make([]any, len(values))
	for i, v := range values {
		raw[i] = v
	}
	return esClause{"terms": esClause{field: raw}}
}

func esPrefixCI(field, value string, boost float64) esClause {
	return esClause{
		"prefix": esClause{
			field: esClause{
				"value":            value,
				"case_insensitive": true,
				"boost":            boost,
			},
		},
	}
}

func esWildcardCI(field, pattern string) esClause {
	return esClause{
		"wildcard": esClause{
			field: esClause{
				"value":            pattern,
				"case_insensitive": true,
			},
		},
	}
}

func esWildcardCIBoost(field, pattern string, boost float64) esClause {
	return esClause{
		"wildcard": esClause{
			field: esClause{
				"value":            pattern,
				"case_insensitive": true,
				"boost":            boost,
			},
		},
	}
}

func esExists(field string) esClause {
	return esClause{"exists": esClause{"field": field}}
}

func esRange(field string, bounds esClause) esClause {
	return esClause{"range": esClause{field: bounds}}
}
