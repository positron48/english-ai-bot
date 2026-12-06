package wordlookup

import (
	"slices"
	"strings"
	"tgbot-skeleton/internal/spanishverbs"
)

// Match keeps learner history attached to the lemma. A nil Form denotes an exact headword.
type Match struct {
	Lemma string
	Form  *Form
}
type Form struct {
	Surface     string    `json:"surface"`
	Readings    []Reading `json:"readings,omitempty"`
	Translation string    `json:"translation_ru,omitempty"`
	LemmaGloss  string    `json:"lemma_gloss,omitempty"`
	Example     *Example  `json:"example,omitempty"`
}

var subjects = map[string]string{
	"yo": "1singular", "tú": "2singular", "él": "3singular", "ella": "3singular", "usted": "3singular",
	"nosotros": "1plural", "nosotras": "1plural", "vosotros": "2plural", "vosotras": "2plural",
	"ellos": "3plural", "ellas": "3plural", "ustedes": "3plural",
	"i": "1singular", "he": "3singular", "she": "3singular", "we": "1plural", "they": "3plural", "you": "2",
}

func nominal(e entry) bool {
	return e.Kind == "plural" || strings.HasPrefix(e.Kind, "femenino") || e.Kind == "comparative" || e.Kind == "superlative"
}

func choose(d *lexicon, lang, surface, left, right, hint string) Match {
	entries := d.forms[surface]
	multi := strings.Contains(surface, " ")
	if lang == "es" && multi && len(entries) == 0 {
		entries = d.spanishProgressive(surface)
	}
	subject := subjects[left]
	// With the first-person ending and an immediately following location,
	// sentence-initial "Vivo en ..." is a common subjectless predicate.
	if lang == "es" && left == "" && surface == "vivo" && right == "en" {
		subject = "1singular"
	}
	article := slices.Contains([]string{"el", "la", "los", "las", "un", "una", "unos", "unas", "mi", "mis", "the", "a", "an", "my", "our"}, left)
	// A catalogued reading lemma is stronger evidence than an isolated spelling.
	// Many older passages simply repeat the surface here.
	explicit := hint != "" && hint != surface && !multi
	var candidates []entry
	for _, e := range entries {
		if explicit && e.lemma != hint {
			continue
		}
		switch {
		case subject != "":
			if nominal(e) || e.Kind == "participio" || e.Kind == "gerundio" || e.Kind == "-ing form" || e.Kind == "past participle" || strings.HasPrefix(e.Mood, "imperativo") {
				continue
			}
			if e.Person != "" && subject != e.Person+e.Number {
				continue
			}
		case article && !multi && !explicit:
			if !nominal(e) {
				continue
			}
		}
		candidates = append(candidates, e)
	}
	if !multi && !explicit && d.heads[surface] && (subject == "" || len(candidates) == 0) {
		return Match{Lemma: surface}
	}
	if len(candidates) == 0 && !explicit && !d.heads[surface] && article {
		candidates = entries
	}
	// The preterite of ser and ir is identical. A following destination introduced
	// by "a" also occurs with ser ("fue a las tres"), so only use an authored hint.
	if len(candidates) == 0 {
		return Match{}
	}
	lemma := candidates[0].lemma
	f := &Form{Surface: surface}
	for _, e := range candidates {
		if e.lemma != lemma {
			return Match{}
		}
		f.Readings = append(f.Readings, e.Reading)
	}
	// With no explicit subject, several people/tenses may share a spelling.
	// Sort independently of Go map iteration and the order of the input files.
	slices.SortFunc(f.Readings, func(a, b Reading) int {
		return strings.Compare(a.Mood+a.Tense+a.Number+a.Person+a.Kind, b.Mood+b.Tense+b.Number+b.Person+b.Kind)
	})
	if lang == "es" {
		if r := f.Readings[0]; r.Mood != "" || r.Kind == "gerundio" || r.Kind == "participio" {
			f.LemmaGloss = spanishverbs.DefaultRuGloss(lemma)
		}
		if lemma == "haber" {
			f.LemmaGloss = "вспомогательный глагол"
		}
		for _, r := range f.Readings {
			if ex, ok := d.examples[entry{lemma, r}]; ok {
				ex.Text = strings.Replace(ex.Text, "_", surface, 1)
				f.Example = &ex
				break
			}
		}
		// A shared spelling may still have the same translation in every slot.
		for i, r := range f.Readings {
			translation := spanishTranslation(lemma, r, left)
			if i > 0 && f.Translation != translation {
				f.Translation = ""
				break
			}
			f.Translation = translation
		}
	}
	return Match{lemma, f}
}

// Resolve takes contiguous neighbours only. Callers split at punctuation, markup
// and sentence boundaries. A direct dictionary/Telegram query can itself be a phrase.
func Resolve(course, surface, before, after, hint string) Match {
	lang := strings.SplitN(course, "_", 2)[0]
	d := dictionary(lang)
	if d == nil {
		return Match{}
	}
	surface = key(strings.Join(strings.Fields(surface), " "))
	if surface == "" {
		return Match{}
	}
	left := strings.Fields(key(before))
	right := strings.Fields(key(after))
	if len(left) > 3 {
		left = left[len(left)-3:]
	}
	if len(right) > 3 {
		right = right[:3]
	}
	words := append(append(slices.Clone(left), surface), right...)
	click := len(left)
	for size := min(4, len(words)); size >= 1; size-- {
		for start := max(0, click-size+1); start <= min(click, len(words)-size); start++ {
			candidate := strings.Join(words[start:start+size], " ")
			prev := ""
			if start > 0 {
				prev = words[start-1]
			}
			next := ""
			if end := start + size; end < len(words) {
				next = words[end]
			}
			if result := choose(d, lang, candidate, prev, next, key(hint)); result.Lemma != "" {
				return result
			}
		}
	}
	return Match{}
}

func IsCompound(course, text string) bool {
	if count := len(strings.Fields(text)); count < 2 || count > 4 {
		return false
	}
	return Resolve(course, text, "", "", "").Form != nil
}

// ProtectedForms includes ambiguous forms. A hint must stay hidden even when
// the displayed spelling could also belong to a different word.
func ProtectedForms(course, lemma string) []string {
	lemma = strings.TrimPrefix(key(lemma), "to ")
	forms := []string{lemma}
	d := dictionary(course)
	if d == nil {
		return forms
	}
	if first, rest, ok := strings.Cut(lemma, " "); ok && len(d.byLemma[lemma]) == 0 {
		// Inflect the head of a lexical expression but keep its particles:
		// "gave up" is protected without disabling every occurrence of "up".
		for _, surface := range d.byLemma[first] {
			forms = append(forms, surface+" "+rest)
		}
	}
	lemmas := []string{lemma}
	if !d.heads[lemma] {
		for _, e := range d.forms[lemma] {
			if !slices.Contains(lemmas, e.lemma) {
				lemmas = append(lemmas, e.lemma)
			}
		}
	}
	for _, base := range lemmas {
		for _, surface := range d.byLemma[base] {
			forms = append(forms, surface)
			for _, e := range d.forms[surface] {
				if e.lemma == base && e.Kind == "gerundio" {
					for _, aux := range d.byLemma["estar"] {
						forms = append(forms, aux+" "+surface)
					}
				}
			}
		}
	}
	return forms
}

func (d *lexicon) spanishProgressive(surface string) []entry {
	split := strings.LastIndexByte(surface, ' ')
	aux, gerund := surface[:split], surface[split+1:]
	var forms []entry
	for _, main := range d.forms[gerund] {
		if main.Kind != "gerundio" {
			continue
		}
		for _, a := range d.forms[aux] {
			if a.lemma == "estar" && a.Mood != "" {
				r := a.Reading
				r.Kind = "estar + gerundio"
				forms = append(forms, entry{main.lemma, r})
			}
		}
	}
	return forms
}

func (f *Form) Markdown(lemma string) string {
	if f == nil {
		return ""
	}
	head := "**" + f.Surface + "** · " + lemma
	if f.LemmaGloss != "" {
		head += " (" + f.LemmaGloss + ")"
	}
	lines := []string{head}
	if f.Translation != "" {
		lines = append(lines, f.Translation)
	}
	for _, r := range f.Readings {
		parts := []string{}
		for _, s := range []string{r.Kind, r.Mood, r.Tense} {
			if s != "" {
				parts = append(parts, s)
			}
		}
		if r.Person != "" {
			number := "ед. ч."
			if r.Number == "plural" {
				number = "мн. ч."
			}
			parts = append(parts, r.Person+"-е лицо, "+number)
		}
		if len(parts) > 0 {
			lines = append(lines, strings.Join(parts, " · "))
		}
	}
	if f.Example != nil {
		lines = append(lines, f.Example.Text, f.Example.Russian)
	}
	return strings.Join(lines, "\n") + "\n\n"
}
