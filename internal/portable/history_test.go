package portable

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRejectDuplicatePortableFields(t *testing.T) {
	event := `{"kind":"event","origin":"00000000000000000000000000000001","id":"1","track":"1","listened_at_unix_second":1,%s}`
	for _, test := range []struct {
		name, record string
		catalog      bool
	}{
		{"precision shadowed by null", fmt.Sprintf(event, `"listened_at_nanos":1000000000,"listened_at_nanos":null`), false},
		{"timestamp case alias", fmt.Sprintf(event, `"LISTENED_AT_UNIX_SECOND":2`), false},
		{"escaped replay key", fmt.Sprintf(event, `"external_key":"","\u0065xternal_key":"changed"`), false},
		{"nested catalog member", `{"kind":"artist","ref":"1","aliases":[{"name":"a","name":"b"}]}`, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := HeaderV3 + "\n" + test.record + "\n"
			count := 1
			if test.catalog {
				count = 0
			}
			body += fmt.Sprintf(`{"kind":"end","events":%d,"sha256":"%x"}`+"\n", count, sha256.Sum256([]byte(body)))
			err := Read(strings.NewReader(body),
				func(Catalog, []byte) error { t.Fatal("ambiguous catalog reached staging"); return nil },
				func(Event, []byte) error { t.Fatal("ambiguous event reached staging"); return nil })
			require.ErrorIs(t, err, ErrInvalid)
		})
	}
}

func TestCatalogDurationRepresentation(t *testing.T) {
	for _, field := range []string{"", `,"duration_seconds":0`, `,"duration_seconds":null`} {
		var item Catalog
		require.NoError(t, decode([]byte(`{"kind":"track","ref":"1"`+field+`}`), &item))
		require.Zero(t, item.Duration)
	}
	for _, value := range []string{"1.5", `"123"`} {
		var item Catalog
		require.Error(t, decode([]byte(`{"duration_seconds":`+value+`}`), &item))
	}
}
