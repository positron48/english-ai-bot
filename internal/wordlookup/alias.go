package wordlookup

import (
	"encoding/json"
	"strings"

	"tgbot-skeleton/internal/models"
)

// AllowAlias rejects conflicts with known vocabulary while retaining genuine
// homographs. Previously unseen words can still acquire a mapping on generation.
func AllowAlias(course, surface, lemma string) bool {
	d := dictionary(course)
	s, l := key(surface), key(lemma)
	if s == l || d == nil {
		return true
	}
	for _, e := range d.forms[s] {
		if e.lemma == l {
			return true
		}
	}
	return !d.heads[s] && len(d.forms[s]) == 0
}

// DescribeAlias consults the stored word card as well as the bundled lexicon.
// An old typo or translation mapping alone is insufficient to label an inflection.
func DescribeAlias(course, surface, lemma string, pos, verbJSON *string) *Form {
	if strings.EqualFold(surface, lemma) || surface == "" {
		return nil
	}
	if d := dictionary(course); d != nil {
		for _, candidate := range d.forms[key(surface)] {
			if candidate.lemma != key(lemma) {
				return nil
			}
		}
	}
	if m := Resolve(course, surface, "", "", lemma); m.Lemma == key(lemma) && m.Form != nil {
		return m.Form
	}
	s, l := key(surface), key(lemma)
	f := &Form{Surface: s}
	lang := strings.SplitN(course, "_", 2)[0]
	if lang == "en" && verbJSON != nil {
		var v models.WordInfoVerbForms
		if json.Unmarshal([]byte(*verbJSON), &v) == nil && (v.V1 == "" || key(v.V1) == l) {
			for _, slot := range []struct{ word, kind string }{{v.V2, "past simple"}, {v.V3, "past participle"}, {v.Gerund, "-ing form"}, {v.ThirdPerson, "present simple · 3rd person singular"}} {
				if key(slot.word) == s {
					f.Readings = append(f.Readings, Reading{Kind: slot.kind})
				}
			}
		}
	}
	if pos != nil && models.IsNounPOS(*pos) && (lang == "es" && s == spanishPlural(l) || lang == "en" && (s == l+"s" || s == l+"es")) {
		f.Readings = append(f.Readings, Reading{Kind: "plural"})
	}
	if len(f.Readings) == 0 {
		return nil
	}
	return f
}
