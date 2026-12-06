package verbs

import _ "embed"

//go:embed jehle_verb_database.csv
var JehleCSV string

//go:embed jehle_supplement_aux_haber.csv
var HaberCSV string
