package deriv

import (
	"encoding/json"
	"testing"
)

// The new public gateway sends pip_size as 3.0; older responses sent 3.
// Prices may come as numbers or numeric strings.
func TestHistoryResponseDecodes(t *testing.T) {
	body := `{"msg_type":"candles","req_id":1,"pip_size":3.0,
	  "candles":[{"epoch":1797167700,"open":98000.12,"high":"98100.5","low":97900,"close":98050.25}]}`
	var r historyResponse
	if err := json.Unmarshal([]byte(body), &r); err != nil {
		t.Fatal(err)
	}
	c := r.Candles[0]
	if r.PipSize != 3 || c.Epoch != 1797167700 || c.High != 98100.5 || c.Close != 98050.25 {
		t.Fatalf("decoded wrong: %+v pip=%v", c, r.PipSize)
	}
}
