package wordlookup

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"tgbot-skeleton/internal/models"
)

// As in the web tokenizer, a compound cannot cross punctuation or a line break.
var phraseWords = regexp.MustCompile(`[\p{L}\p{M}]+(?:['’-][\p{L}\p{M}]+)*(?:[\t\p{Zs}]+[\p{L}\p{M}]+(?:['’-][\p{L}\p{M}]+)*)*`)

// ProtectedInText propagates protection to every part of a recognized compound.
// In a haber exercise, clicking "sido" would otherwise still reveal "ha sido".
// Only return expressions present in the example, including repeated occurrences.
func ProtectedInText(course, text string, forms []string) []string {
	d := dictionary(course)
	hidden := make(map[string]bool, len(forms))
	longest := 4
	for _, f := range forms {
		words := strings.Fields(key(f))
		hidden[strings.Join(words, " ")] = true
		longest = max(longest, len(words))
	}
	matched := map[string]bool{}
	for _, run := range phraseWords.FindAllString(key(text), -1) {
		words := strings.Fields(run)
		for start := range words {
			for end := start + 1; end <= min(len(words), start+longest); end++ {
				span := words[start:end]
				phrase := strings.Join(span, " ")
				if hidden[phrase] {
					matched[phrase] = true
					continue
				}
				if d == nil || len(span) < 2 || len(span) > 4 {
					continue
				}
				if len(d.forms[phrase]) == 0 && (!strings.HasPrefix(course, "es") || len(d.spanishProgressive(phrase)) == 0) {
					continue
				}
				for i := range span {
					for j := i + 1; j <= len(span); j++ {
						if hidden[strings.Join(span[i:j], " ")] {
							matched[phrase] = true
						}
					}
				}
			}
		}
	}
	result := make([]string, 0, len(matched))
	for p := range matched {
		result = append(result, p)
	}
	slices.Sort(result)
	return result
}

// Older cards can have a paradigm in the card JSON but no corresponding
// word_forms rows. For an uncatalogued regular Spanish verb, also protect the
// productive endings. These are exclusion candidates only, never lookup parses.
func ProtectedCardForms(course string, card *models.WordCard) []string {
	var forms []string
	if card.VerbFormsJSON != nil {
		var v models.WordInfoVerbForms
		if json.Unmarshal([]byte(*card.VerbFormsJSON), &v) == nil {
			for _, s := range []string{v.V1, v.V2, v.V3, v.Gerund, v.ThirdPerson} {
				if s != "" {
					forms = append(forms, s)
				}
			}
		}
	}
	lemma := key(card.Word)
	if strings.HasPrefix(course, "es") && card.POS != nil && models.IsVerbPOS(*card.POS) && len(lemma) > 2 {
		d := dictionary(course)
		if len(d.byLemma[lemma]) == 0 {
			model := map[string]string{"ar": "hablar", "er": "comer", "ir": "vivir"}[lemma[len(lemma)-2:]]
			if model != "" {
				stem := model[:len(model)-2]
				for _, s := range d.byLemma[model] {
					aux, ending := "", s
					if i := strings.LastIndexByte(s, ' '); i >= 0 {
						aux, ending = s[:i+1], s[i+1:]
					}
					if suffix, ok := strings.CutPrefix(ending, stem); ok {
						forms = append(forms, aux+lemma[:len(lemma)-2]+suffix)
					}
				}
			}
		}
	}
	return forms
}
