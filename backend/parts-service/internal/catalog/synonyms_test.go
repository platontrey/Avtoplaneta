package catalog

import (
	"slices"
	"testing"
)

func TestFilterSynonymsLoadedAndValid(t *testing.T) {
	if len(filterSynonyms.Transmission) == 0 ||
		len(filterSynonyms.Drive) == 0 ||
		len(filterSynonyms.FrontRear) == 0 ||
		len(filterSynonyms.LeftRight) == 0 ||
		len(filterSynonyms.TopBottom) == 0 ||
		len(filterSynonyms.Condition) == 0 ||
		len(filterSynonyms.Category) == 0 {
		t.Fatal("filter_synonyms.json must populate all rule groups")
	}

	// Проверяем корректность автогенерации омоглифов для АКПП/МКПП
	akpp := ExpandTransmissionSynonyms("АКПП")
	for _, want := range []string{"АКПП", "AКПП", "AKПП", "ТИПТРОНИК", "АКПП DP0", "AT"} {
		if !slices.Contains(akpp, want) {
			t.Errorf("ExpandTransmissionSynonyms(АКПП) missing %q in %v", want, akpp)
		}
	}

	// Запрос с латинской омоглифом AКПП тоже должен разворачиваться полностью
	akppHomoglyph := ExpandTransmissionSynonyms("AКПП")
	if !slices.Contains(akppHomoglyph, "ТИПТРОНИК") {
		t.Errorf("ExpandTransmissionSynonyms(latin AКПП) missing ТИПТРОНИК: %v", akppHomoglyph)
	}

	akppPrefixes := ExpandTransmissionPrefixes("АКПП")
	for _, want := range []string{"акпп ", "aкпп ", "akпп "} {
		if !slices.Contains(akppPrefixes, want) {
			t.Errorf("ExpandTransmissionPrefixes(АКПП) missing %q in %v", want, akppPrefixes)
		}
	}

	// Нестандартный гибрид остаётся точным значением без префиксов
	if got := ExpandTransmissionSynonyms(" АКПП-Вариатор "); !slices.Equal(got, []string{"АКПП-Вариатор"}) {
		t.Errorf("ExpandTransmissionSynonyms(АКПП-Вариатор) = %v, want [АКПП-Вариатор]", got)
	}
	if got := ExpandTransmissionPrefixes("АКПП-Вариатор"); len(got) != 0 {
		t.Errorf("ExpandTransmissionPrefixes(АКПП-Вариатор) = %v, want empty", got)
	}

	// Проверяем привод
	driveFull := ExpandDriveSynonyms("Полный")
	for _, want := range []string{"Полный", "Полный 4WD", "4WD", "AWD"} {
		if !slices.Contains(driveFull, want) {
			t.Errorf("ExpandDriveSynonyms(Полный) missing %q in %v", want, driveFull)
		}
	}

	// Проверяем маркеры позиций для текстового поиска (короткая буква "f" не должна срабатывать в поиске,
	// но обязана срабатывать в фильтре ExpandFrontRearSynonyms)
	if matches := PositionMatchesForSearch("f"); len(matches) != 0 {
		t.Errorf("PositionMatchesForSearch(\"f\") must not match single letter, got %v", matches)
	}
	if fr := ExpandFrontRearSynonyms("f"); !slices.Contains(fr, "передний") {
		t.Errorf("ExpandFrontRearSynonyms(\"f\") missing передний: %v", fr)
	}
	if matches := PositionMatchesForSearch("задний"); len(matches) != 1 || matches[0].Field != "front_rear" {
		t.Errorf("PositionMatchesForSearch(\"задний\") = %v, want front_rear match", matches)
	}

	// Проверяем категории
	kuzov := ExpandCategorySynonyms("Кузов")
	for _, want := range []string{"Кузов", "Кузов внутри", "Кузов снаружи"} {
		if !slices.Contains(kuzov, want) {
			t.Errorf("ExpandCategorySynonyms(Кузов) missing %q in %v", want, kuzov)
		}
	}
}
