package badid

import "strconv"

func ParseID32(partIDStr string, pageStr string) {
	_, _ = strconv.ParseUint(partIDStr, 10, 32) // want "bigintparse: strconv.ParseUint"
	_, _ = strconv.ParseInt(partIDStr, 10, 32)  // want "bigintparse: strconv.ParseInt"
	_, _ = strconv.ParseInt(partIDStr, 10, 64)
	_, _ = strconv.ParseInt(pageStr, 10, 32)
}
