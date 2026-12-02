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

func esMatch(field, query string, boost float64) esClause {
	if boost <= 0 {
		return esClause{"match": esClause{field: query}}
	}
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

func esMultiMatch(query string, fields []string, matchType string, boost float64) esClause {
	body := esClause{
		"query":  query,
		"fields": fields,
		"type":   matchType,
	}
	if boost > 0 {
		body["boost"] = boost
	}
	return esClause{"multi_match": body}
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

func esTerm(field string, value any, boost float64) esClause {
	if boost <= 0 {
		return esClause{"term": esClause{field: value}}
	}
	return esClause{
		"term": esClause{
			field: esClause{"value": value, "boost": boost},
		},
	}
}

func esTermCI(field, value string, boost float64) esClause {
	params := esClause{"value": value, "case_insensitive": true}
	if boost > 0 {
		params["boost"] = boost
	}
	return esClause{"term": esClause{field: params}}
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

func esWildcardCI(field, pattern string, boost float64) esClause {
	params := esClause{
		"value":            pattern,
		"case_insensitive": true,
	}
	if boost > 0 {
		params["boost"] = boost
	}
	return esClause{"wildcard": esClause{field: params}}
}

func esExists(field string) esClause {
	return esClause{"exists": esClause{"field": field}}
}

func esRange(field string, bounds esClause) esClause {
	return esClause{"range": esClause{field: bounds}}
}
