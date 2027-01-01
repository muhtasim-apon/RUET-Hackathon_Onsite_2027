package llm

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	anyID  = regexp.MustCompile(`\b[A-Z]{1,3}-[A-Z]?\d{2,}\b`)
	number = regexp.MustCompile(`\d[\d,]*`)
	digits = strings.NewReplacer("০", "0", "১", "1", "২", "2", "৩", "3", "৪", "4", "৫", "5", "৬", "6", "৭", "7", "৮", "8", "৯", "9")
)

// onlyKnown rejects a text that names an id or an amount that the facts do not hold.
func onlyKnown(answer, facts string) error {
	answer, facts = digits.Replace(answer), digits.Replace(facts)
	for _, id := range anyID.FindAllString(answer, -1) {
		if !strings.Contains(facts, id) {
			return fmt.Errorf("the text names %s, which is not in the facts", id)
		}
	}
	known := map[int64]bool{}
	for _, n := range number.FindAllString(facts, -1) {
		known[value(n)] = true
	}
	for _, n := range number.FindAllString(answer, -1) {
		if v := value(n); v >= 1000 && !known[v] {
			return fmt.Errorf("the text names the number %d, which is not in the facts", v)
		}
	}
	return nil
}

func value(s string) int64 {
	v, _ := strconv.ParseInt(strings.ReplaceAll(s, ",", ""), 10, 64)
	return v
}
