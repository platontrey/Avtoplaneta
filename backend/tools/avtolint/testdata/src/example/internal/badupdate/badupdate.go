package badupdate

import "github.com/Masterminds/squirrel"

func UpdateBad(updates map[string]interface{}) {
	b := squirrel.Update("parts")
	for k, v := range updates {
		b = b.Set(k, v) // want "rawmapupdate: squirrel.UpdateBuilder.Set column must be a string literal"
	}
	_ = b.SetMap(updates) // want "rawmapupdate: squirrel.UpdateBuilder.SetMap must use explicit literal map keys"
}

func UpdateGood() {
	b := squirrel.Update("parts").Set("price", 100)
	_ = b.SetMap(map[string]interface{}{"status": true})
}
