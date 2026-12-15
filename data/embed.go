package data

import _ "embed"

//go:embed pantone-numbers.json
var PantoneJSON []byte

//go:embed historic-jobs.json
var HistoricJobsJSON []byte
