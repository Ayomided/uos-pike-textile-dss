package utils

import "fmt"

func Float(v float64, prec int) string { return fmt.Sprintf("%.*f", prec, v) }
func Percent(bps int64) string         { return fmt.Sprintf("%.2f%%", float64(bps)/100) }
