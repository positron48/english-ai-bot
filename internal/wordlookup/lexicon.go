// Package wordlookup resolves dictionary clicks against bundled language data.
// It has no database, network or learner-state dependencies.
package wordlookup

import (
	_ "embed"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"tgbot-skeleton/internal/grammartrainingpack"
	"tgbot-skeleton/internal/spanishverbs"
	"tgbot-skeleton/internal/verbtraining"
	"tgbot-skeleton/resources/verbs"
	"tgbot-skeleton/resources/wordsets"
)

//go:embed english_forms.tsv
var englishTSV string

type Reading struct {
	Kind   string `json:"kind,omitempty"`
	Mood   string `json:"mood,omitempty"`
	Tense  string `json:"tense,omitempty"`
	Person string `json:"person,omitempty"`
	Number string `json:"number,omitempty"`
}

type Example struct {
	Text    string `json:"text"`
	Russian string `json:"ru"`
}

type entry struct {
	lemma string
	Reading
}

type lexicon struct {
	forms    map[string][]entry
	byLemma  map[string][]string
	heads    map[string]bool
	examples map[entry]Example
}

// The keys are immutable after the first lookup.
var spanish = sync.OnceValue(func() *lexicon { return build("es") })
var english = sync.OnceValue(func() *lexicon { return build("en") })

func dictionary(lang string) *lexicon {
	switch strings.SplitN(lang, "_", 2)[0] {
	case "es":
		return spanish()
	case "en":
		return english()
	}
	return nil
}

func key(s string) string { return wordsets.NormalizeLemmaImport(s) }

func (d *lexicon) add(s, lemma string, r Reading) {
	s = key(s)
	if s == "" || strings.ContainsAny(s, "/(),;") {
		return
	}
	e := entry{lemma, r}
	if slices.Contains(d.forms[s], e) {
		return
	}
	d.forms[s] = append(d.forms[s], e)
	if !slices.Contains(d.byLemma[lemma], s) {
		d.byLemma[lemma] = append(d.byLemma[lemma], s)
	}
}

func build(lang string) *lexicon {
	d := &lexicon{
		forms: make(map[string][]entry), byLemma: make(map[string][]string),
		heads: make(map[string]bool), examples: make(map[entry]Example),
	}
	raw := wordsets.EnglishFrequencyCSV
	if lang == "es" {
		raw = wordsets.SpanishFrequencyCSV
	}
	rows, err := csv.NewReader(strings.NewReader(raw)).ReadAll()
	if err != nil {
		panic(err)
	}
	for _, row := range rows[1:] {
		lemma, pos := row[0], row[1]
		if lang == "es" {
			lemma, pos = row[1], row[2]
		}
		d.heads[lemma] = true
		if lang == "es" && (pos == "NOUN" || pos == "ADJ") {
			d.addSpanishNominal(lemma, pos)
		}
	}
	if lang == "es" {
		d.loadSpanish()
	} else {
		d.loadEnglish()
	}
	return d
}

func spanishPlural(s string) string {
	switch s {
	case "joven":
		return "jóvenes"
	case "imagen":
		return "imágenes"
	case "origen":
		return "orígenes"
	case "examen":
		return "exámenes"
	case "régimen":
		return "regímenes"
	case "carácter":
		return "caracteres"
	}
	last, _ := utf8.DecodeLastRuneInString(s)
	if last == 'n' || last == 's' {
		for _, v := range []struct{ accented, plain string }{{"á", "a"}, {"é", "e"}, {"í", "i"}, {"ó", "o"}, {"ú", "u"}} {
			if base, ok := strings.CutSuffix(s, v.accented+string(last)); ok {
				return base + v.plain + string(last) + "es"
			}
		}
	}
	switch {
	case strings.HasSuffix(s, "z"):
		return strings.TrimSuffix(s, "z") + "ces"
	case strings.ContainsRune("aeiouáéó", last):
		return s + "s"
	case strings.HasSuffix(s, "s"), strings.HasSuffix(s, "x"):
		return ""
	default:
		return s + "es"
	}
}

func (d *lexicon) addSpanishNominal(lemma, pos string) {
	d.add(spanishPlural(lemma), lemma, Reading{Kind: "plural"})
	if pos == "ADJ" && strings.HasSuffix(lemma, "o") {
		f := strings.TrimSuffix(lemma, "o") + "a"
		d.add(f, lemma, Reading{Kind: "femenino singular"})
		d.add(spanishPlural(f), lemma, Reading{Kind: "femenino plural"})
	}
}

// Spanish imperfect subjunctives have equivalent -ra and -se paradigms.
func (d *lexicon) addSpanishVerb(surface, lemma string, r Reading) {
	d.add(surface, lemma, r)
	if r.Mood != "subjuntivo" || (r.Tense != "imperfecto" && r.Tense != "pluscuamperfecto") {
		return
	}
	words := strings.Fields(surface)
	for i, word := range words {
		if r.Tense == "pluscuamperfecto" && !strings.HasPrefix(word, "hubie") && !strings.HasPrefix(word, "hubié") {
			continue
		}
		for _, ending := range []struct{ ra, se string }{{"ramos", "semos"}, {"rais", "seis"}, {"ras", "ses"}, {"ran", "sen"}, {"ra", "se"}} {
			if stem, ok := strings.CutSuffix(word, ending.ra); ok {
				words[i] = stem + ending.se
				d.add(strings.Join(words, " "), lemma, r)
				return
			}
		}
	}
}

func (d *lexicon) loadSpanish() {
	// Function words filtered out of the vocabulary frequency list can also be verbs.
	for _, w := range strings.Fields("a al ante antes esta estas este estos bajo cabe como con contra de del desde durante e el ella ellas ello ellos en entre hacia hasta la las le les lo los mas me mi mis ni no nos o os para pero por que se según sin so sobre su sus te ti tras tu tus u un una unas unos y ya yo cuando donde como que si") {
		d.heads[w] = true
	}
	for _, raw := range []string{verbs.JehleCSV, verbs.HaberCSV} {
		lemmas, err := spanishverbs.ParseJehleVerbDatabaseCSV(strings.NewReader(raw))
		if err != nil {
			panic(err)
		}
		for _, v := range lemmas {
			d.heads[v.Lemma] = true
			for _, f := range v.Forms {
				// "no hables" also occurs in the subjunctive. Negation alone
				// cannot establish a command or turn "no" into a verb.
				if strings.HasPrefix(f.SurfaceForm, "no ") {
					continue
				}
				d.addSpanishVerb(f.SurfaceForm, v.Lemma, Reading{Mood: f.Mood, Tense: f.Tense, Person: f.Person, Number: f.Number})
			}
			// A bare participle does not carry a reflexive pronoun.
			if !strings.HasSuffix(v.Lemma, "se") {
				d.add(v.Participle, v.Lemma, Reading{Kind: "participio"})
				d.add(v.Gerund, v.Lemma, Reading{Kind: "gerundio"})
			}
		}
	}
	pack, err := grammartrainingpack.PackFS("es")
	if err != nil {
		panic(err)
	}
	files, err := fs.ReadDir(pack, "verb_forms/lemmas")
	if err != nil {
		panic(err)
	}
	for _, file := range files {
		raw, err := fs.ReadFile(pack, "verb_forms/lemmas/"+file.Name())
		if err != nil {
			panic(err)
		}
		var a verbtraining.LemmaArtifact
		if err = json.Unmarshal(raw, &a); err != nil {
			panic(err)
		}
		d.heads[a.Lemma] = true
		for _, c := range a.Cards {
			r := Reading{Mood: c.Mood, Tense: verbtraining.CanonicalTense(c.Tense), Person: c.Person, Number: c.Number}
			d.addSpanishVerb(c.SurfaceForm, a.Lemma, r)
			if spanishverbs.IsFreq100VerbLemma(a.Lemma) {
				s := strings.TrimSpace(strings.TrimSuffix(c.Question, "("+a.Lemma+")"))
				if strings.Contains(s, "_") && c.TranslationRU != "" {
					d.examples[entry{a.Lemma, r}] = Example{s, c.TranslationRU}
				}
			}
			// These forms also supply participles missing from the Jehle file.
			if strings.HasPrefix(c.SurfaceForm, "ha ") && strings.Count(c.SurfaceForm, " ") == 1 && !strings.HasSuffix(a.Lemma, "se") {
				d.add(strings.TrimPrefix(c.SurfaceForm, "ha "), a.Lemma, Reading{Kind: "participio"})
			}
		}
	}
	d.add("hay", "haber", Reading{Kind: "impersonal", Mood: "indicativo", Tense: "presente", Person: "3", Number: "singular"})
	for surface, entries := range d.forms {
		for _, e := range entries {
			if e.Kind == "participio" {
				d.add("haber "+surface, e.lemma, Reading{Kind: "infinitivo compuesto"})
				d.add("habiendo "+surface, e.lemma, Reading{Kind: "gerundio compuesto"})
			}
		}
	}
}

var englishTags = map[string]string{"V;PST": "past simple", "V;V.PTCP;PST": "past participle", "V;V.PTCP;PRS": "-ing form", "V;PRS;3;SG": "present simple · 3rd person singular", "N;PL": "plural", "ADJ;CMPR": "comparative", "ADJ;SPRL": "superlative"}

func (d *lexicon) loadEnglish() {
	for _, w := range strings.Fields("saw left right a an as at by for he her here him his i in it its me my no of on or our she so that the their them there they this to us we with you your") {
		d.heads[w] = true
	}
	add := func(s, l, k string) { d.add(s, l, Reading{Kind: k}) }
	for line := range strings.Lines(englishTSV) {
		cols := strings.Split(strings.TrimSpace(line), "\t")
		if len(cols) != 3 || englishTags[cols[2]] == "" {
			panic(fmt.Errorf("invalid English form %q", line))
		}
		add(cols[1], cols[0], englishTags[cols[2]])
	}
	for _, forms := range [][]string{
		{"be", "was", "been", "being", "is"}, {"run", "ran", "run", "running", "runs"}, {"find", "found", "found", "finding", "finds"},
		{"rain", "rained", "rained", "raining", "rains"}, {"play", "played", "played", "playing", "plays"},
		{"have", "had", "had", "having", "has"}, {"get", "got", "gotten", "getting", "gets"},
	} {
		d.heads[forms[0]] = true
		for i, k := range []string{"past simple", "past participle", "-ing form", "present simple · 3rd person singular"} {
			add(forms[i+1], forms[0], k)
		}
	}
	add("am", "be", "present simple · 1st person singular")
	add("are", "be", "present simple")
	add("were", "be", "past simple")
	for k, v := range map[string]string{"children": "child", "women": "woman", "people": "person", "teeth": "tooth", "feet": "foot", "mice": "mouse", "geese": "goose"} {
		add(k, v, "plural")
	}

	// Compose only with an attested participle. Additions contain a space and
	// are never used as participle stems in this loop.
	perfect := map[string]string{"have": "present perfect", "has": "present perfect · 3rd person singular", "had": "past perfect", "will have": "future perfect"}
	continuous := map[string]string{"am": "present continuous", "is": "present continuous", "are": "present continuous", "was": "past continuous", "were": "past continuous", "have been": "present perfect continuous", "has been": "present perfect continuous", "had been": "past perfect continuous"}
	for surface, entries := range d.forms {
		if strings.Contains(surface, " ") {
			continue
		}
		for _, e := range entries {
			var auxiliaries map[string]string
			switch e.Kind {
			case "past participle":
				auxiliaries = perfect
			case "-ing form":
				auxiliaries = continuous
			}
			for aux, tense := range auxiliaries {
				add(aux+" "+surface, e.lemma, tense)
			}
		}
	}
}
