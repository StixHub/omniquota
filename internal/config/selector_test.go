package config

import "testing"

func TestInvalidSelector(t *testing.T) {
	for _, raw := range []string{
		`{}`, `null`, `[]`, `{"account_snapshot":"a"}`,
		`{"auth_account_id_snapshot":"a"}`, `{"auth_account_id_snapshot":"a","account_snapshot":"malformed"}`,
		`{"auth_account_id_snapshot":"a","auth_account_id_snapshot":"b"}`,
		`{"auth_account_id_snapshot":"a","typo":"b"}`,
		`{"auth_account_id_snapshot":"a"} {}`,
		`{"auth_account_id_snapshot":"  "}`,
	} {
		if parseSelector(raw) != nil {
			t.Errorf("accepted %q", raw)
		}
	}
}
