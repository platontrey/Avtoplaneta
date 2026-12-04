package catalog

import (
	"strings"
)

var latinToCyrillicLookalikes = strings.NewReplacer(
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

// ExpandTransmissionSynonyms разворачивает тип КПП (включая латинские/кириллические омоглифы
// AКПП/MКПП и синонимы Роботизированная <-> РОБОТ/DSG, АКПП <-> ТИПТРОНИК/АКПП DP0) во все формы.
func ExpandTransmissionSynonyms(val string) []string {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return nil
	}
	lower := strings.ToLower(trimmed)
	cyr := latinToCyrillicLookalikes.Replace(lower)
	switch {
	case cyr == "акпп" || cyr == "акрр" || cyr == "автомат" || cyr == "ат" || lower == "at":
		return []string{
			"АКПП", "акпп", "AКПП", "aкпп", "AKПП", "akпп",
			"АКПП DP0", "акпп dp0",
			"ТИПТРОНИК", "Типтроник", "типтроник",
			"Автомат", "автомат", "AT", "at",
		}
	case cyr == "типтроник":
		return []string{
			"ТИПТРОНИК", "Типтроник", "типтроник", "Tiptronic", "tiptronic",
		}
	case cyr == "мкпп" || cyr == "мкрр" || cyr == "механика" || cyr == "мт" || lower == "mt":
		return []string{
			"МКПП", "мкпп", "MКПП", "mкпп", "MKПП", "mkпп",
			"Механика", "механика", "MT", "mt",
		}
	case cyr == "вариатор" || cyr == "свт" || lower == "cvt":
		return []string{
			"Вариатор", "вариатор", "ВАРИАТОР", "CVT", "cvt",
		}
	case cyr == "роботизированная" || cyr == "робот" || cyr == "ркпп" || cyr == "ркрр" ||
		cyr == "амт" || lower == "amt":
		return []string{
			"Роботизированная", "роботизированная",
			"Робот", "робот", "РОБОТ",
			"РКПП", "ркпп",
			"DSG", "dsg",
			"AMT", "amt",
		}
	case lower == "dsg" || cyr == "дсг":
		return []string{
			"DSG", "dsg",
		}
	default:
		return []string{trimmed}
	}
}

// ExpandTransmissionPrefixes возвращает префиксы (с пробелом или корнем) для составных значений КПП
// вроде "АКПП DP0" или "Роботизированная" -> "РОБОТ*", не затрагивая дефисные гибриды вроде "АКПП-Вариатор".
func ExpandTransmissionPrefixes(val string) []string {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return nil
	}
	lower := strings.ToLower(trimmed)
	cyr := latinToCyrillicLookalikes.Replace(lower)
	switch {
	case cyr == "акпп" || cyr == "акрр" || cyr == "автомат" || cyr == "ат" || lower == "at":
		return []string{"акпп ", "aкпп ", "akпп "}
	case cyr == "мкпп" || cyr == "мкрр" || cyr == "механика" || cyr == "мт" || lower == "mt":
		return []string{"мкпп ", "mкпп ", "mkпп "}
	case cyr == "вариатор" || cyr == "свт" || lower == "cvt":
		return []string{"вариатор ", "cvt "}
	case cyr == "роботизированная" || cyr == "робот" || cyr == "ркпп" || cyr == "ркрр" ||
		cyr == "амт" || lower == "amt":
		return []string{"робот", "dsg "}
	case lower == "dsg" || cyr == "дсг":
		return []string{"dsg "}
	default:
		return nil
	}
}

// ExpandDriveSynonyms разворачивает тип привода ("Передний", "Задний", "Полный")
// во все распространённые обозначения в базе ("4WD", "Задний 2WD", "Передний 2WD", "AWD", "FWD", "RWD").
func ExpandDriveSynonyms(val string) []string {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return nil
	}
	lower := strings.ToLower(trimmed)
	cyr := latinToCyrillicLookalikes.Replace(lower)
	switch {
	case strings.HasPrefix(cyr, "перед") || lower == "fwd":
		return []string{
			"Передний", "передний", "Передний 2WD", "передний 2wd", "FWD", "fwd",
		}
	case strings.HasPrefix(cyr, "зад") || lower == "rwd":
		return []string{
			"Задний", "задний", "Задний 2WD", "задний 2wd", "RWD", "rwd",
		}
	case strings.HasPrefix(cyr, "полн") || lower == "4wd" || cyr == "4вд" || lower == "awd" || cyr == "авд":
		return []string{
			"Полный", "полный", "Полный 4WD", "полный 4wd", "4WD", "4wd", "AWD", "awd",
		}
	default:
		return []string{trimmed}
	}
}

// ExpandDrivePrefixes возвращает пробельные префиксы для составных значений привода
// (например, "Задний 2WD", "Передний 2WD", "Полный 4WD").
func ExpandDrivePrefixes(val string) []string {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return nil
	}
	lower := strings.ToLower(trimmed)
	cyr := latinToCyrillicLookalikes.Replace(lower)
	switch {
	case strings.HasPrefix(cyr, "перед") || lower == "fwd":
		return []string{"передний ", "перед "}
	case strings.HasPrefix(cyr, "зад") || lower == "rwd":
		return []string{"задний ", "зад "}
	case strings.HasPrefix(cyr, "полн") || lower == "4wd" || cyr == "4вд" || lower == "awd" || cyr == "авд":
		return []string{"полный ", "4wd ", "awd "}
	default:
		return nil
	}
}

// ExpandFrontRearSynonyms разворачивает любое обозначение положения перед/зад (русское, английское, F/R)
// во все возможные синонимы для поиска в БД и Elasticsearch.
func ExpandFrontRearSynonyms(val string) []string {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return nil
	}
	clean := strings.ToLower(trimmed)
	switch {
	case clean == "f" || clean == "front" || strings.HasPrefix(clean, "перед"):
		return []string{"F", "f", "Front", "front", "перед", "передний", "передняя", "переднее", "передние", "перед / зад", "перед/зад", "F/R", "F / R"}
	case clean == "r" || clean == "rear" || strings.HasPrefix(clean, "зад"):
		return []string{"R", "r", "Rear", "rear", "зад", "задний", "задняя", "заднее", "задние", "перед / зад", "перед/зад", "F/R", "F / R"}
	case clean == "перед / зад" || clean == "перед/зад" || clean == "f/r" || clean == "f / r":
		return []string{"перед / зад", "перед/зад", "F/R", "F / R", "F", "R"}
	default:
		return []string{trimmed}
	}
}

// ExpandLeftRightSynonyms разворачивает любое обозначение стороны право/лево (русское, английское, L/R)
// во все возможные синонимы для поиска в БД и Elasticsearch.
func ExpandLeftRightSynonyms(val string) []string {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return nil
	}
	clean := strings.ToLower(trimmed)
	switch {
	case clean == "r" || clean == "right" || strings.HasPrefix(clean, "прав"):
		return []string{"R", "r", "Right", "right", "право", "правый", "правая", "правое", "правые", "прав", "лево / право", "лево/право", "L/R", "L / R"}
	case clean == "l" || clean == "left" || strings.HasPrefix(clean, "лев"):
		return []string{"L", "l", "Left", "left", "лево", "левый", "левая", "левое", "левые", "лев", "лево / право", "лево/право", "L/R", "L / R"}
	case clean == "лево / право" || clean == "лево/право" || clean == "l/r" || clean == "l / r":
		return []string{"лево / право", "лево/право", "L/R", "L / R", "L", "R"}
	default:
		return []string{trimmed}
	}
}

// ExpandTopBottomSynonyms разворачивает любое обозначение вертикального положения верх/низ/середина
// во все возможные синонимы для поиска в БД и Elasticsearch.
func ExpandTopBottomSynonyms(val string) []string {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return nil
	}
	clean := strings.ToLower(trimmed)
	switch {
	case clean == "t" || clean == "u" || clean == "top" || clean == "upper" || strings.HasPrefix(clean, "верх"):
		return []string{"T", "t", "U", "u", "Top", "top", "Upper", "upper", "верх", "верхний", "верхняя", "верхнее", "верхние", "верх / низ", "верх/низ"}
	case clean == "b" || clean == "bottom" || clean == "lower" || strings.HasPrefix(clean, "низ"):
		return []string{"B", "b", "L", "l", "Bottom", "bottom", "Lower", "lower", "низ", "нижний", "нижняя", "нижнее", "нижние", "верх / низ", "верх/низ"}
	case clean == "m" || clean == "mid" || clean == "middle" || clean == "center" || clean == "центр" || strings.HasPrefix(clean, "серед") || strings.HasPrefix(clean, "средн"):
		return []string{"Середина", "середина", "Средний", "средний", "Средняя", "средняя", "Среднее", "среднее", "Средние", "средние", "M", "m", "Mid", "mid", "Middle", "middle", "Center", "center", "Центр", "центр"}
	case clean == "верх / низ" || clean == "верх/низ" || clean == "t/b" || clean == "u/l":
		return []string{"верх / низ", "верх/низ", "T/B", "U/L", "T", "B"}
	default:
		return []string{trimmed}
	}
}

// ExpandConditionSynonyms разворачивает состояние детали ("Б/У", "Новое") во все распространённые формы записи.
func ExpandConditionSynonyms(val string) []string {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return nil
	}
	clean := strings.ToLower(trimmed)
	switch {
	case clean == "б/у" || clean == "б.у." || clean == "б.у" || clean == "бу" || clean == "б у" ||
		strings.Contains(clean, "б/у") || strings.Contains(clean, "б.у"):
		return []string{"Б/У", "Б/у", "б/у", "б.у.", "б.у", "БУ", "бу", "б у"}
	case strings.HasPrefix(clean, "нов") || clean == "new":
		return []string{"Новое", "новое", "Новый", "новый", "Новая", "новая", "Новые", "новые", "New", "new"}
	default:
		return []string{trimmed}
	}
}

// ExpandCategorySynonyms разворачивает категорию в синонимы и подкатегории.
func ExpandCategorySynonyms(val string) []string {
	clean := strings.TrimSpace(val)
	if clean == "" {
		return nil
	}

	variantsMap := make(map[string]bool)
	variantsMap[clean] = true
	lower := strings.ToLower(clean)

	switch {
	case strings.Contains(lower, "кузов"):
		variantsMap["Кузов"] = true
		variantsMap["Кузов внутри"] = true
		variantsMap["Кузов снаружи"] = true
	case strings.Contains(lower, "подвеск"):
		variantsMap["Подвеска"] = true
		variantsMap["Подвеска передних колес"] = true
		variantsMap["Подвеска задних колес"] = true
		variantsMap["Подвеска ДВС/КПП"] = true
	case strings.Contains(lower, "тормоз"):
		variantsMap["Тормоза"] = true
		variantsMap["Тормозная система"] = true
	case strings.Contains(lower, "электр"):
		variantsMap["Электрика"] = true
		variantsMap["Электрооснащение"] = true
	case strings.Contains(lower, "шин") || strings.Contains(lower, "диск"):
		variantsMap["Шины и диски"] = true
		variantsMap["Диски и шины"] = true
	case strings.Contains(lower, "выхлоп") || strings.Contains(lower, "глушител"):
		variantsMap["Выхлопная система"] = true
		variantsMap["Система выхлопа (Глушитель)"] = true
		variantsMap["Система выхлопа"] = true
	case strings.Contains(lower, "рулев"):
		variantsMap["Рулевое управление"] = true
		variantsMap["Система рулевого управления"] = true
	case strings.Contains(lower, "фильтр"):
		variantsMap["Система фильтрации (Фильтры)"] = true
		variantsMap["Система фильтрации"] = true
		variantsMap["Фильтры"] = true
	case strings.Contains(lower, "двигател") || strings.Contains(lower, "двс") || strings.Contains(lower, "мотор"):
		variantsMap["Двигатель"] = true
	case strings.Contains(lower, "трансмисс") || strings.Contains(lower, "кпп"):
		variantsMap["Трансмиссия"] = true
	case strings.Contains(lower, "стекл") || strings.Contains(lower, "стекло"):
		variantsMap["Стекла"] = true
	case strings.Contains(lower, "оптик") || strings.Contains(lower, "фар"):
		variantsMap["Оптика"] = true
	case strings.Contains(lower, "пневмо"):
		variantsMap["Пневмосистема"] = true
	case strings.Contains(lower, "кондицион"):
		variantsMap["Система кондиционирования"] = true
	case strings.Contains(lower, "охлажден") || strings.Contains(lower, "отоплен"):
		variantsMap["Система охлаждения и отопления"] = true
	case strings.Contains(lower, "сопутствующ"):
		variantsMap["Сопутствующие товары"] = true
	}

	variants := make([]string, 0, len(variantsMap))
	for v := range variantsMap {
		variants = append(variants, v)
	}
	return variants
}
