package wordsets

import _ "embed"

//go:embed spanish_word_freq_pos_ud_top6000.csv
var SpanishFrequencyCSV string

//go:embed english_word_freq_pos_ud_top6000.filtered.csv
var EnglishFrequencyCSV string
