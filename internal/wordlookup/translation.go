package wordlookup

import (
	_ "embed"
	"strings"

	"tgbot-skeleton/internal/spanishverbs"
)

// One common Russian sense for a completed action. Irregular feminine stems are
// explicit. The parallel sentence supplies context, including other senses of
// the same verb and subordinate/conditional uses with no standalone equivalent.
//
//go:embed past_ru.tsv
var pastRU string

var pastGlosses = func() map[string]string {
	out := map[string]string{}
	for row := range strings.Lines(pastRU) {
		lemma, forms, _ := strings.Cut(strings.TrimSpace(row), "\t")
		out[lemma] = forms
	}
	return out
}()

func russianPast(forms, number, subject string) string {
	m, f, explicit := strings.Cut(forms, "/")
	reflexive := strings.HasSuffix(m, "лся")
	if !explicit {
		f = m + "а"
		if reflexive {
			f = strings.TrimSuffix(m, "ся") + "ась"
		}
	}
	stem := strings.TrimSuffix(f, "а")
	n, p := stem+"о", stem+"и"
	if reflexive {
		stem = strings.TrimSuffix(f, "ась")
		n, p = stem+"ось", stem+"ись"
	}
	if number == "plural" {
		return p
	}
	switch subject {
	case "ella":
		return f
	case "él":
		return m
	case "yo", "tú", "usted":
		return m + " / " + f
	}
	return m + " / " + f + " / " + n
}

func spanishTranslation(lemma string, r Reading, subject string) string {
	if r.Kind != "" || r.Mood != "indicativo" || lemma == "haber" {
		return ""
	}
	switch r.Tense {
	case "pretérito perfecto", "pretérito", "pluscuamperfecto", "pretérito anterior":
		if v := pastGlosses[lemma]; v != "" {
			return russianPast(v, r.Number, subject)
		}
	case "presente", "futuro", "imperfecto":
		if lemma == "ser" || lemma == "estar" {
			switch r.Tense {
			case "imperfecto":
				return russianPast("был", r.Number, subject)
			case "futuro":
				return map[string]string{"1singular": "буду", "2singular": "будешь", "3singular": "будет", "1plural": "будем", "2plural": "будете", "3plural": "будут"}[r.Person+r.Number]
			}
			return ""
		}
		g := strings.Split(spanishverbs.DefaultRuGloss(lemma), ",")[0]
		if g == "" {
			return ""
		}
		w, ok := spanishverbs.RussianVerbFormForSpanishIndicativo(g, r.Tense, r.Person, r.Number)
		if !ok {
			return ""
		}
		if r.Tense == "imperfecto" && r.Number == "singular" {
			// A dictionary masculine past may change its stem (шёл/шла).
			// Only extrapolate the productive -л and -лся paradigms.
			if !strings.HasSuffix(w, "л") && !strings.HasSuffix(w, "лся") || strings.HasSuffix(w, "шёл") || strings.HasSuffix(w, "шел") {
				return ""
			}
			return russianPast(w, r.Number, subject)
		}
		return w
	}
	return ""
}
