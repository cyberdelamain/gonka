package filters

import (
	"fmt"
	"strings"
	"testing"
)

const wide = `[^"\\]`

func chain(n int, open, sep, close string) string {
	var b strings.Builder
	b.WriteString("^" + open + wide + "{1,50}" + close)
	for i := 1; i < n; i++ {
		b.WriteString(sep + open + wide + "{0,60}" + close)
	}
	return b.String() + "$"
}

func TestRepeatRunBudget(t *testing.T) {
	accepted := map[string]string{
		"email":      `^[a-zA-Z0-9._%+-]{1,64}@[a-zA-Z0-9.-]{1,255}\.[a-zA-Z]{2,63}$`,
		"uuid":       `^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`,
		"uuidnodash": `^[0-9a-f]{8}[0-9a-f]{4}[0-9a-f]{4}[0-9a-f]{4}[0-9a-f]{12}$`,
		"yyyymmdd":   `^\d{4}\d{2}\d{2}$`,
		"iban":       `^[A-Z]{2}[0-9]{2}[A-Z0-9]{4}[0-9]{7}([A-Z0-9]?){0,16}$`,
		"datetime":   `^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?(Z|[+-]\d{2}:\d{2})$`,
		"phone":      `^\+?[0-9]{1,3}[ -]?\(?[0-9]{1,4}\)?[ -]?[0-9]{1,4}[ -]?[0-9]{1,9}$`,
		"ipv4":       `^((25[0-5]|2[0-4]\d|1?\d{1,2})\.){3}(25[0-5]|2[0-4]\d|1?\d{1,2})$`,
		"name":       `^[A-Za-z]{1,50} [A-Za-z]{1,50}$`,
		"text":       `^[^"]{0,500}$`,
		"fixed24":    "^" + strings.Repeat(wide+"{5}", 24) + "$",
		"single128":  "^" + wide + "{0,128}$",
		"list":       `^\w{1,20}(?:,\w{0,20}){0,8}$`,
		"names":      `^[A-Za-z]{1,50}(?: [A-Za-z]{1,50}){0,2}$`,
		"star8":      "^" + strings.Repeat(wide+"*", 8) + "$",
	}
	for name, p := range accepted {
		if _, err := checkRepeatRun(p); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	rejected := map[string]string{
		"chain3":     chain(3, "", "", ""),
		"chain24":    chain(24, "", "", ""),
		"captures":   chain(24, "(", "", ")"),
		"optional":   chain(24, "", `\\?`, ""),
		"group":      "^(?:" + wide + "{0,10}){8}$",
		"quest40":    "^" + strings.Repeat(wide+"?", 40) + "$",
		"alt":        "^(a|" + strings.Repeat(".{0,10}", 8) + ")$",
		"wideSep":    chain(8, "", wide, ""),
		"fixedSep":   chain(8, "", wide+"{2}", ""),
		"plusSep":    chain(8, "", wide+"+", ""),
		"altEsc":     "^" + strings.Repeat(`(?:[^"\\]|\\.){0,60}`, 3) + "$",
		"altTwo":     "^" + strings.Repeat(`(?:[^"\\]|ab){0,60}`, 3) + "$",
		"letters":    "^" + strings.Repeat("[a-z]{0,10}", 8) + "$",
		"narrow":     "^" + strings.Repeat("[a-o]{0,60}", 24) + "$",
		"literals":   "^" + strings.TrimSuffix(strings.Repeat(wide+"{0,128},", 36), ",") + "$",
		"groupQuest": "^" + strings.Repeat("(?:"+wide+`\\?){0,60}`, 8) + "$",
		"groupComma": "^" + strings.Repeat("(?:"+wide+",?){0,60}", 8) + "$",
		"groupPlus":  "^" + strings.Repeat("(?:"+wide+"+){0,60}", 8) + "$",
		"groupPair":  "^" + strings.Repeat("(?:"+wide+wide+"){0,30}", 8) + "$",
		"pairs":      "^" + strings.Repeat("(?:"+wide+wide+"){0,30}", 3) + "$",
		"fixed128":   "^" + strings.Repeat(wide+"{128}", 12) + "$",
		"commaRuns":  "^(?:," + wide + "{0,60}){0,128}$",
		"starChain":  "^(?:" + strings.Repeat(wide+"{0,15}", 5) + ")*$",
		"plusChain":  "^(?:" + strings.Repeat(wide+"{0,30}", 3) + ")+$",
		"openChain0": "^(?:" + strings.Repeat(wide+"{0,15}", 5) + "){0,}$",
		"openChain1": "^(?:" + strings.Repeat(wide+"{0,30}", 3) + "){1,}$",
		"openChain2": "^(?:" + strings.Repeat(wide+"{0,30}", 3) + "){2,}$",
		"nearFixed":  "^" + strings.Repeat(wide+"{120,128}", 6) + "$",
		"escapes":    `^(?:[^"\\]|\\.){0,128}(?:[^"\\]|\\.){0,64}$`,
	}
	for name, p := range rejected {
		if _, err := checkRepeatRun(p); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestSchemaPatternRepeatRunRejected(t *testing.T) {
	bounds := SchemaBounds{MaxDepth: 16, MaxSizeBytes: 16 * 1024, MaxNodes: 128, MaxBranch: 16, MaxEnum: 256, MaxPatternLen: 512}
	err := bounds.Check(map[string]any{"type": "string", "pattern": chain(24, "(", "", ")")})
	if err == nil || !strings.Contains(err.Error(), "too costly to compile") {
		t.Fatalf("got %v", err)
	}
	if err := bounds.Check(map[string]any{"type": "string", "pattern": `^[A-Za-z]{1,50} [A-Za-z]{1,50}$`}); err != nil {
		t.Fatal(err)
	}
}

func TestRepeatedPatternChargedPerField(t *testing.T) {
	bounds := SchemaBounds{MaxDepth: 16, MaxSizeBytes: 64 * 1024, MaxNodes: 256, MaxBranch: 16, MaxEnum: 256, MaxPatternLen: 512}
	check := func(pattern string, fields int) error {
		props := map[string]any{}
		for i := range fields {
			props[fmt.Sprintf("f%d", i)] = map[string]any{"type": "string", "pattern": pattern}
		}
		return bounds.checkWithin(map[string]any{"type": "object", "properties": props}, &patternBudget{limit: defaultPatternBudgetBytes})
	}
	chain8 := "^" + strings.Repeat(wide+"{0,4}", 8) + "$" // score 256
	single := "^" + wide + "{0,128}$"                     // score 256
	for _, p := range []string{chain8, single} {
		if err := check(p, 16); err != nil {
			t.Fatalf("16 fields: %v", err)
		}
		if err := check(p, 17); err == nil || !strings.Contains(err.Error(), "pattern compile budget exceeded") {
			t.Fatalf("17 fields: got %v", err)
		}
	}
	if err := check("^"+strings.Repeat(".", 510)+"$", 16); err == nil {
		t.Fatal("plain dots: accepted")
	}
	if err := check(`^[A-Za-z ]{1,100}$`, 20); err != nil {
		t.Fatalf("form fields: %v", err)
	}
}

func TestLoopOverEmptyRejected(t *testing.T) {
	for _, p := range []string{`^([^"\\]*)*$`, `^([^"\\]?)*$`, `^([^"\\]{0,3})*$`, `^([^"\\]*)+$`, `^(a|)*$`, `^([^"\\]*[^"\\]*){2,}$`} {
		if _, err := checkRepeatRun(p); err == nil {
			t.Errorf("%s: accepted", p)
		}
	}
	for _, p := range []string{`^([^"\\]+)+$`, `^([^"\\]+|[^"\\])*$`, `^(ab?)*$`, `^\d{3}-\d{4}$`, `^([a-z]+(-[a-z]+)*)?$`} {
		if _, err := checkRepeatRun(p); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
}

func TestStructuredOutputsRegexRepeatRunRejected(t *testing.T) {
	err := validStructuredOutputsPattern(`^[^"\\]{0,60}[^"\\]{0,61}[^"\\]{0,62}[^"\\]{0,63}[^"\\]{0,64}[^"\\]{0,65}[^"\\]{0,66}[^"\\]{300}$`, 512, "regex", &patternBudget{limit: 4096})
	if err == nil || !strings.Contains(err.Error(), "too costly to compile") {
		t.Fatalf("got %v", err)
	}
	if err := validStructuredOutputsPattern(`^[A-Za-z]{1,50} [A-Za-z]{1,50}$`, 512, "regex", &patternBudget{limit: 4096}); err != nil {
		t.Fatal(err)
	}
}
