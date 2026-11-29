package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

type DemoFile struct {
	Source  string  `json:"source"`
	Release Docket  `json:"release"`
	Record  *Record `json:"record"`
}

type Docket struct {
	Release  string   `json:"release"`
	State    string   `json:"state"`
	ExitCode int      `json:"exit_code"`
	Cases    []Case   `json:"cases"`
	Reasons  []string `json:"reasons"`
}

type Case struct {
	ID      int      `json:"id"`
	Label   string   `json:"label"`
	State   string   `json:"state"`
	Blocked bool     `json:"blocked"`
	Verdict *Verdict `json:"verdict"`
	Checks  []Check  `json:"checks"`
}

type Verdict struct {
	State       string               `json:"state"`
	ExitCode    int                  `json:"exit_code"`
	Reasons     []string             `json:"reasons"`
	Arms        map[string]Arm       `json:"arms"`
	Inference   map[string]Inference `json:"inference"`
	SRMP        *float64             `json:"srm_p"`
	AsOf        string               `json:"as_of"`
	Winner      string               `json:"winner"`
	MoreTraffic *int                 `json:"more_traffic_needed"`
}

type Arm struct {
	N     int     `json:"n"`
	Total float64 `json:"total"`
	Mean  float64 `json:"mean"`
}

type Inference struct {
	Lift        *float64 `json:"lift"`
	CILow       *float64 `json:"ci_low"`
	CIHigh      *float64 `json:"ci_high"`
	ChanceToWin *float64 `json:"chance_to_win"`
}

type Check struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
	Fix    string `json:"fix"`
}

// Record is a signed decision record. The signature covers every field except `signature`, so a
// record must travel through this program byte for byte: the typed fields below exist only to be
// displayed, and `raw` is what verify, write and the ledger use. Re-encoding the struct would drop
// every field it does not name (actor, tool, environment, each experiment's mutation, anything the
// server adds later) and turn a genuine record into one that fails verification.
type Record struct {
	Release     string             `json:"release"`
	GeneratedAt string             `json:"generated_at"`
	Aggregate   RecordAggregate    `json:"aggregate"`
	Experiments []RecordExperiment `json:"experiments"`
	Signature   RecordSignature    `json:"signature"`

	raw json.RawMessage
}

func (r *Record) UnmarshalJSON(data []byte) error {
	type display Record
	var view display
	if err := json.Unmarshal(data, &view); err != nil {
		return err
	}
	*r = Record(view)
	r.raw = append(json.RawMessage(nil), data...)
	return nil
}

func (r Record) MarshalJSON() ([]byte, error) {
	if len(r.raw) > 0 {
		return r.raw, nil
	}
	type display Record
	return json.Marshal(display(r))
}

type RecordAggregate struct {
	State    string `json:"state"`
	ExitCode int    `json:"exit_code"`
}

type RecordExperiment struct {
	ID      int      `json:"id"`
	Label   string   `json:"label"`
	Verdict *Verdict `json:"verdict"`
}

type RecordSignature struct {
	Alg   string `json:"alg"`
	KeyID string `json:"key_id"`
	Value string `json:"value"`
}

func (d Docket) caseAt(i int) *Case {
	if len(d.Cases) == 0 {
		return nil
	}
	if i < 0 {
		i = 0
	}
	if i >= len(d.Cases) {
		i = len(d.Cases) - 1
	}
	return &d.Cases[i]
}

func (c *Case) leader() (string, Inference, bool) {
	if c == nil || c.Verdict == nil {
		return "", Inference{}, false
	}
	winner := c.Verdict.Winner
	inference, ok := c.Verdict.Inference[winner]
	if !ok && len(c.Verdict.Inference) > 0 {
		for key, value := range c.Verdict.Inference {
			winner = key
			inference = value
			ok = true
			break
		}
	}
	return winner, inference, ok
}

func (c *Case) checksBy(status string) int {
	count := 0
	for _, check := range c.Checks {
		if check.Status == status {
			count++
		}
	}
	return count
}

func (c *Case) shoppers() int {
	total := 0
	if c == nil || c.Verdict == nil {
		return 0
	}
	for _, arm := range c.Verdict.Arms {
		total += arm.N
	}
	return total
}

func pct(v *float64) string {
	if v == nil {
		return "n/a"
	}
	n := *v * 100
	sign := ""
	if n >= 0 {
		sign = "+"
	}
	return fmt.Sprintf("%s%.1f%%", sign, n)
}

func num(n int) string {
	if n == 0 {
		return "0"
	}
	parts := []string{}
	text := fmt.Sprintf("%d", n)
	for len(text) > 3 {
		parts = append([]string{text[len(text)-3:]}, parts...)
		text = text[:len(text)-3]
	}
	parts = append([]string{text}, parts...)
	return strings.Join(parts, ",")
}

func stateLabel(state string) string {
	if strings.TrimSpace(state) == "" {
		return "UNKNOWN"
	}
	return strings.ToUpper(strings.ReplaceAll(state, "_", " "))
}
