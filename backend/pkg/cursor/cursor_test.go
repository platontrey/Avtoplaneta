package cursor

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEncodeDecodeTimeID(t *testing.T) {
	ts := time.Date(2026, 11, 30, 5, 10, 15, 123456000, time.FixedZone("MSK", 3*3600))
	token := EncodeTimeID(ts, 42)
	require.NotEmpty(t, token)

	gotTime, gotID, err := DecodeTimeID(token)
	require.NoError(t, err)
	assert.Equal(t, int64(42), gotID)
	assert.True(t, ts.UTC().Equal(gotTime))
}

func TestDecodeTimeID_Invalid(t *testing.T) {
	for _, bad := range []string{"", "!!!not-base64", "e30=", "eyJ0IjoiYmFkIiwiaWQiOjF9"} {
		_, _, err := DecodeTimeID(bad)
		assert.ErrorIs(t, err, ErrInvalidCursor)
	}
}

func TestEncodeDecodeJSON_PreservesLargeInt(t *testing.T) {
	type customCursor struct {
		ID   int64 `json:"id"`
		Sort []any `json:"sort,omitempty"`
	}
	token, err := EncodeJSON(customCursor{
		ID:   9007199254740993,
		Sort: []any{12.5, int64(9007199254740993)},
	})
	require.NoError(t, err)

	var decoded customCursor
	require.NoError(t, DecodeJSON(token, &decoded))
	assert.Equal(t, int64(9007199254740993), decoded.ID)
	assert.Len(t, decoded.Sort, 2)
}
